package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/riverqueue/river"

	"github.com/staqly/staqly/apps/api/internal/db"
	"github.com/staqly/staqly/apps/api/internal/providers"
)

// Channel is a connected account on a platform. Credentials never leave the
// server: they are sealed in the row and only opened to publish or refresh.
type Channel struct {
	ID         string         `json:"id"`
	Provider   string         `json:"provider"`
	Name       string         `json:"name"`
	Handle     string         `json:"handle"`
	AvatarURL  string         `json:"avatar_url"`
	ProfileURL string         `json:"profile_url"`
	Status     string         `json:"status"`
	Settings   map[string]any `json:"settings"`
	// Links is what this channel does with the links in a post's text: keep, remove or defang (shown as
	// example[.]com). Set it with settings.links; without one the platform's default applies.
	Links string `json:"links"`
	// GroupID is the channel group it belongs to (every channel is in exactly one; Default unless moved).
	GroupID   string `json:"group_id"`
	LastError string `json:"last_error"`
	// Comments: a post's comments go out under it on this channel (its platform comments and this connection
	// may); otherwise they are not sent here.
	Comments  bool   `json:"comments"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	// Activity is read from the channel's targets; only GET /channels and GET /channels/{id} include it.
	Activity *ChannelActivity `json:"activity,omitempty"`
	// RenewBy: the platform ends this sign-in then and staqly can't renew it itself (LinkedIn without refresh
	// tokens): someone signs in again before. Only GET /channels, GET /channels/{id} and channel.expiring have it.
	RenewBy *string `json:"renew_by,omitempty"`
}

// ChannelActivity: when the channel last published (and which post), its next scheduled post and how many
// posts went out on it in the last 30 days.
type ChannelActivity struct {
	LastPublishedAt *string `json:"last_published_at"`
	LastPostID      *string `json:"last_post_id"`
	NextPublishAt   *string `json:"next_publish_at"`
	Published30d    int64   `json:"published_30d"`
}

const activityWindow = 30 * 24 * time.Hour

func toChannelOut(c db.Channel) Channel {
	out := Channel{ID: c.ID, Provider: c.Provider, Name: c.Name, Handle: c.Handle, AvatarURL: c.AvatarUrl, ProfileURL: c.ProfileUrl,
		Status: c.Status, Settings: map[string]any{}, GroupID: c.GroupID, LastError: c.LastError,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
	_ = json.Unmarshal([]byte(c.Settings), &out.Settings)
	out.Links = channelLinks(c)
	out.Comments = channelComments(c)
	return out
}

// channelComments: the platform posts comments and this connection is allowed to.
func channelComments(c db.Channel) bool {
	e, ok := providers.Get(c.Provider)
	if !ok {
		return false
	}
	_, replies := e.Provider.(providers.Replier)
	return replies && c.Comments != 0
}

// channelLinks is the links mode a channel publishes with: its own setting, else its platform's default.
func channelLinks(c db.Channel) string {
	var settings struct {
		Links string `json:"links"`
	}
	_ = json.Unmarshal([]byte(c.Settings), &settings)
	e, ok := providers.Get(c.Provider)
	if !ok {
		return providers.LinksKeep
	}
	if l := e.Limits(); l.AllowsLinks(settings.Links) {
		return settings.Links
	}
	return e.Limits().Links
}

// checkChannelSettings validates a channel's settings: `links`, which staqly reads itself, and defaults for
// the platform's own settings fields. Any other key is refused instead of stored unchecked; a channels field
// names channels of this workspace on the same platform, like a target's (reposts.go). An undefined key
// the channel already stores passes with its value unchanged: older clients wrote any key, a provider merged
// into another (migrations 00016-00019) kept the old one's, and the app saves the settings back whole.
func (s *Service) checkChannelSettings(ctx context.Context, q *db.Queries, workspaceID string, ch db.Channel, e providers.Entry, settings map[string]any) error {
	fields := e.SettingsFields()
	stored := map[string]any{}
	_ = json.Unmarshal([]byte(ch.Settings), &stored)
	channels := map[string]string{}
	for k, v := range settings {
		i := slices.IndexFunc(fields, func(f providers.Field) bool { return f.Key == k })
		if old, has := stored[k]; k != "links" && i < 0 && !(has && reflect.DeepEqual(old, v)) {
			return invalid("settings."+k, "is not a setting of this platform")
		}
		if i >= 0 && fields[i].Kind == "channels" && v != nil {
			ids, ok := v.(string)
			if !ok {
				return invalid("settings."+k, "must be channel ids separated by commas")
			}
			channels[k] = ids
		}
	}
	if err := s.checkTargetChannels(ctx, q, workspaceID, ch, fields, channels, "settings."); err != nil {
		return err
	}
	v, ok := settings["links"]
	if !ok || v == nil {
		return nil
	}
	if m, _ := v.(string); !e.Limits().AllowsLinks(m) {
		return invalid("settings.links", "must be one of "+strings.Join(e.Limits().LinkModes, ", ")+" for this platform")
	}
	return nil
}

// ProviderInfo is one catalog entry as clients see it.
type ProviderInfo struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Auth             string            `json:"auth"`
	Status           string            `json:"status"`
	Limits           providers.Limits  `json:"limits"`
	CredentialFields []providers.Field `json:"credential_fields"`
	SettingsFields   []providers.Field `json:"settings_fields"`
	AppConfigured    bool              `json:"app_configured"`
	DocsURL          string            `json:"docs_url"`
	// NeedsHTTPS: the platform calls back over https only, so connecting needs the dashboard on an https address.
	NeedsHTTPS bool `json:"needs_https"`
	// Bot: the server's own bot (@username) that connects a chat with /connect CODE (Telegram); "" = connect with
	// the credential fields.
	Bot string `json:"bot,omitempty"`
	// BotName: that bot's display name ("Staqly"), when it has one.
	BotName string `json:"bot_name,omitempty"`
	// LiveTrigger: the platform says when a channel's stream starts, so a post can be scheduled for it
	// (publish_on {"event":"live"}).
	LiveTrigger bool `json:"live_trigger"`
	// DeletesPosts: Unpublish deletes a post on the platform through its API; false means the person deletes it there
	// (no delete at all, or Instagram login, which deletes comments only).
	DeletesPosts bool `json:"deletes_posts"`
}

func providerInfo(e providers.Entry, appConfigured bool) ProviderInfo {
	info := ProviderInfo{ID: e.ID(), Name: e.Name(), Auth: string(e.Auth()), Status: e.Status, Limits: e.Limits(),
		CredentialFields: e.CredentialFields(), SettingsFields: e.SettingsFields(), AppConfigured: appConfigured, DocsURL: e.DocsURL()}
	if info.CredentialFields == nil {
		info.CredentialFields = []providers.Field{}
	}
	if info.SettingsFields == nil {
		info.SettingsFields = []providers.Field{}
	}
	if e.Auth() != providers.AuthOAuth2 {
		info.AppConfigured = true // nothing to register
	}
	if n, ok := e.Provider.(providers.Needer); ok {
		info.NeedsHTTPS = n.Needs().HTTPS
	}
	_, info.LiveTrigger = e.Provider.(providers.LiveNotifier)
	_, keeps := e.Provider.(providers.PostKeeper)
	info.DeletesPosts = isRemover(e) && !keeps
	return info
}

// ListProviders is the catalog: every platform, available or soon, with what connecting it needs.
func (s *Service) ListProviders(ctx context.Context, p Principal) ([]ProviderInfo, error) {
	if err := p.require(ScopeChannelsRead); err != nil {
		return nil, err
	}
	return s.providerCatalog(ctx, p.WorkspaceID)
}

// providerCatalog is the catalog as one workspace sees it (shared with connect links' public page).
func (s *Service) providerCatalog(ctx context.Context, workspaceID string) ([]ProviderInfo, error) {
	configured := map[string]bool{}
	ids, err := s.Q.ListProviderApps(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		configured[id] = true
	}
	out := []ProviderInfo{}
	for _, e := range providers.All() {
		if !s.providerEnabled(e.ID()) {
			continue // turned off on this server: no tile, no connecting, no publishing
		}
		// Instagram has two sign-ins. Without the Instagram app's own keys there is one tile, Instagram (Unified
		// login). With them Instagram (Standalone) signs in with Instagram login, and Unified login stays next to it,
		// as Instagram (Professional), only with PROVIDER_INSTAGRAM_UNIFIED_ENABLED=true.
		standalone := s.instagramLogin()
		if (e.ID() == "instagram_standalone" && !standalone) ||
			(e.ID() == "instagram" && standalone && !s.envFlag("PROVIDER_INSTAGRAM_UNIFIED_ENABLED")) {
			continue
		}
		_, serverOK := s.serverApp(e.ID())
		info := providerInfo(e, (configured[e.ID()] && !needsBotToken(e.ID()) && !ownClient(e.ID())) || serverOK)
		if e.ID() == "instagram" && standalone {
			info.Name = "Instagram (Professional)"
		}
		if !info.AppConfigured || s.providerMaintenance(e.ID()) {
			info.Status = providers.StatusSoon // an OAuth platform waits for its app's keys in the environment, or maintenance ends
		}
		if _, bot := providers.TelegramBot(); e.ID() == "telegram" && bot != "" {
			info.Bot, info.BotName = "@"+bot, providers.TelegramBotName()
		}
		out = append(out, info)
	}
	return out, nil
}

// ProvidersOnByDefault makes an unset PROVIDER_<ID>_ENABLED mean on, as PROVIDER_DEFAULT_ENABLED=true does. Unit
// tests set it (their Getenv often stands in for the environment): most are not about the switch.
var ProvidersOnByDefault bool

// providerEnabled reads PROVIDER_<ID>_ENABLED: only true shows the platform on this server; unset means
// PROVIDER_DEFAULT_ENABLED (default false), so a platform is hidden until it is turned on. Existing targets still
// publish; only connecting and new targets are refused. Your own automation (custom) is on unless
// PROVIDER_CUSTOM_ENABLED=false.
func (s *Service) providerEnabled(providerID string) bool {
	def := ProvidersOnByDefault || s.envFlag("PROVIDER_DEFAULT_ENABLED") || providerID == "custom"
	on, _ := strconv.ParseBool(s.Env(providerEnv(providerID)+"ENABLED", strconv.FormatBool(def)))
	return on
}

// providerMaintenance reads PROVIDER_<ID>_MAINTENANCE: true shows the platform as soon, refuses new accounts and
// new posts to it, and holds its scheduled posts until it is false again.
func (s *Service) providerMaintenance(providerID string) bool {
	on, _ := strconv.ParseBool(s.Env(providerEnv(providerID)+"MAINTENANCE", "false"))
	return on
}

// providerEnv is the prefix of a provider's settings: PROVIDER_X_, PROVIDER_LINKEDIN_PAGE_. Whop with an API key is
// turned on and off with Whop (PROVIDER_WHOP_ENABLED), and Instagram login shares Instagram's settings
// (PROVIDER_INSTAGRAM_ENABLED; PROVIDER_INSTAGRAM_CLIENT_ID and _SECRET are the Instagram app's keys).
func providerEnv(providerID string) string {
	switch providerID {
	case "whop_key":
		providerID = "whop"
	case "instagram_standalone":
		providerID = "instagram"
	}
	return "PROVIDER_" + strings.ToUpper(providerID) + "_"
}

// serverApp is the OAuth client the operator configured for a provider (PROVIDER_<ID>_CLIENT_ID/SECRET; Facebook
// and Instagram share the Meta app's PROVIDER_META_CLIENT_ID/SECRET, Facebook unless it has its own). A platform that posts with the server's own
// bot (Needs.BotToken) also needs PROVIDER_<ID>_BOT_TOKEN.
func (s *Service) serverApp(providerID string) (providers.App, bool) {
	if ownClient(providerID) {
		// The server is the client: its client id is its metadata's address (through the dashboard: /api), its key derived from the server's key.
		// The platform fetches that address, so it must be https.
		mac := hmac.New(sha256.New, s.Cfg.SecretKey)
		mac.Write([]byte("oauth-client-key:" + providerID))
		web := s.webURL()
		e, _ := providers.Get(providerID)
		https := !e.Provider.(providers.Needer).Needs().HTTPS || strings.HasPrefix(web, "https://")
		return providers.App{ClientID: web + "/api/v1/oauth/" + providerID + "/client-metadata.json",
			ClientSecret: hex.EncodeToString(mac.Sum(nil))}, https && len(s.Cfg.SecretKey) > 0
	}
	key := providerEnv(providerID) + "CLIENT_"
	// Facebook uses the Meta app's keys unless it has a Meta app of its own (both keys). Instagram (Unified login)
	// always uses the Meta app: PROVIDER_INSTAGRAM_CLIENT_ID and _SECRET are the Instagram app's keys, which only
	// Instagram login (instagram_standalone) signs in with, and only when both are set.
	own := s.Env(key+"ID", "") != "" && s.Env(key+"SECRET", "") != ""
	if providerID == "instagram" || (providerID == "facebook" && !own) {
		key = "PROVIDER_META_CLIENT_"
	}
	app := providers.App{ClientID: s.Env(key+"ID", ""), ClientSecret: s.Env(key+"SECRET", ""),
		ConfigID: s.Env(providerEnv(providerID)+"CONFIG_ID", "")}
	if providerID == "instagram_standalone" {
		app.ConfigID = "" // the configuration is Unified login's
		return app, own
	}
	if needsBotToken(providerID) && s.Env(providerEnv(providerID)+"BOT_TOKEN", "") == "" {
		return app, false
	}
	return app, app.ClientID != ""
}

// instagramLogin: the server has the Instagram app's own keys, so Instagram (Standalone) is offered.
func (s *Service) instagramLogin() bool {
	_, ok := s.serverApp("instagram_standalone")
	return ok
}

// needsBotToken: the platform posts with the server's own bot (Discord), so only the server's app works for it.
func needsBotToken(providerID string) bool {
	e, ok := providers.Get(providerID)
	if !ok {
		return false
	}
	n, ok := e.Provider.(providers.Needer)
	return ok && n.Needs().BotToken
}

// ownClient: the server is its own OAuth client for this platform (Bluesky, Mastodon), so only the server's app works for it.
func ownClient(providerID string) bool {
	e, ok := providers.Get(providerID)
	if !ok {
		return false
	}
	n, ok := e.Provider.(providers.Needer)
	return ok && n.Needs().OwnClient
}

// ClientMetadata is the document behind an own-client platform's client id (public: the platform fetches it).
func (s *Service) ClientMetadata(providerID string) (map[string]any, error) {
	app, ok := s.serverApp(providerID)
	if providerID != "bluesky" || !ok { // Mastodon registers itself on each server instead
		return nil, notFound("client")
	}
	return providers.BlueskyClientMetadata(app, s.webURL(), s.webURL()+"/channels/callback/"+providerID)
}

// authURL asks the provider for its sign-in URL; one that needs the network for it (Bluesky) gets the guarded client.
func (s *Service) authURL(ctx context.Context, e providers.Entry, app providers.App, redirect, state string, extra map[string]string) (string, error) {
	if p, ok := e.Provider.(providers.AuthURLContexter); ok {
		cctx, cancel := context.WithTimeout(s.providerCtx(ctx), connectTimeout)
		defer cancel()
		u, err := p.AuthURLContext(cctx, app, redirect, state, extra)
		if err != nil {
			return "", connectError(err)
		}
		return u, nil
	}
	return e.AuthURL(app, redirect, state, extra)
}

// providerCtx is what a provider call runs with: the SSRF-guarded client, and the server's settings for a platform
// that reads its bot token at use time.
func (s *Service) providerCtx(ctx context.Context) context.Context {
	ctx = providers.WithGetenv(providers.WithHTTPClient(ctx, s.safeClient()), func(k string) string { return s.Env(k, "") })
	if s.Cfg.Mode == ModeCloud {
		// As for webhooks: with a permissive destination policy an endpoint's words would let a workspace read
		// internal services.
		ctx = providers.WithoutResponseText(ctx)
	}
	return ctx
}

// providerApp: the workspace's developer app, else the server's.
func (s *Service) providerApp(ctx context.Context, workspaceID, providerID string) (providers.App, error) {
	if ownClient(providerID) {
		if app, ok := s.serverApp(providerID); ok {
			return app, nil
		}
		return providers.App{}, &Error{Code: "app_not_configured", Status: 409,
			Message: "this platform connects only when staqly runs on an https address; whoever runs this server can set one up"}
	}
	if needsBotToken(providerID) {
		if app, ok := s.serverApp(providerID); ok {
			return app, nil
		}
		return providers.App{}, &Error{Code: "app_not_configured", Status: 409,
			Message: "this server has no app for this platform yet: whoever runs it sets its client id, secret and bot token"}
	}
	row, err := s.Q.GetProviderApp(ctx, db.GetProviderAppParams{WorkspaceID: workspaceID, Provider: providerID})
	if err == nil {
		var app providers.App
		if err := s.unseal(row.Credentials, &app); err != nil {
			return app, &Error{Code: "secrets_unreadable", Status: 422, Message: "the app saved for this platform cannot be read with this " +
				"server's key (restored without secret.key, or the key changed): save its client id and secret again, then reconnect"}
		}
		return app, nil
	}
	if !isNoRows(err) {
		return providers.App{}, err
	}
	if app, ok := s.serverApp(providerID); ok {
		return app, nil
	}
	return providers.App{}, &Error{Code: "app_not_configured", Status: 409,
		Message: "this platform needs an app of your own first: register one with the platform and save its client id and secret for this provider"}
}

func (s *Service) availableProvider(id string) (providers.Entry, error) {
	e, ok := providers.Get(id)
	if !ok {
		return e, invalid("provider", "unknown provider")
	}
	if !s.providerEnabled(id) {
		return e, &Error{Code: "provider_disabled", Status: 409, Message: e.Name() + " is turned off on this server"}
	}
	if e.Status != providers.StatusAvailable {
		return e, &Error{Code: "provider_soon", Status: 409, Message: e.Name() + " is not available in this version yet"}
	}
	if s.providerMaintenance(id) {
		return e, &Error{Code: "provider_maintenance", Status: 409, Message: e.Name() + " is under maintenance on this server; try again later"}
	}
	return e, nil
}

// SetProviderApp stores a workspace's own OAuth client for a provider (local mode: the person registers the app).
func (s *Service) SetProviderApp(ctx context.Context, p Principal, providerID string, app providers.App) error {
	if err := p.require(ScopeChannelsManage); err != nil {
		return err
	}
	e, ok := providers.Get(providerID)
	if !ok {
		return invalid("provider", "unknown provider")
	}
	if e.Auth() != providers.AuthOAuth2 {
		return invalid("provider", "this provider connects with a token, no app is needed")
	}
	if needsBotToken(providerID) {
		return invalid("provider", "this platform posts with the server's own bot: whoever runs the server sets its app keys and bot token")
	}
	if strings.TrimSpace(app.ClientID) == "" || strings.TrimSpace(app.ClientSecret) == "" {
		return invalid("client_id", "client_id and client_secret are required")
	}
	sealed, err := s.seal(app)
	if err != nil {
		return err
	}
	return s.W.UpsertProviderApp(ctx, db.UpsertProviderAppParams{WorkspaceID: p.WorkspaceID, Provider: providerID, Credentials: sealed, UpdatedAt: s.now()})
}

func (s *Service) DeleteProviderApp(ctx context.Context, p Principal, providerID string) error {
	if err := p.require(ScopeChannelsManage); err != nil {
		return err
	}
	n, err := s.W.DeleteProviderApp(ctx, db.DeleteProviderAppParams{WorkspaceID: p.WorkspaceID, Provider: providerID})
	if err == nil && n == 0 {
		return notFound("developer app")
	}
	return err
}

// ChannelInput connects a Token or None provider: the fields its catalog entry asks for.
type ChannelInput struct {
	Provider string            `json:"provider"`
	Name     string            `json:"name"`
	Fields   map[string]string `json:"fields"`
	Settings map[string]any    `json:"settings"`
	// GroupID puts the channel in a channel group (empty: Default).
	GroupID string `json:"group_id"`
}

// ChannelPatch renames, changes defaults, turns a channel off and on, or (Token providers) reconnects it
// with fresh credential fields.
type ChannelPatch struct {
	Name     *string           `json:"name"`
	Settings map[string]any    `json:"settings"`
	Status   *string           `json:"status"`
	Fields   map[string]string `json:"fields"`
	// GroupID moves the channel to another channel group ("" moves it to Default).
	GroupID *string `json:"group_id"`
}

// ChannelFilter narrows GET /channels to one channel group.
type ChannelFilter struct {
	Group string
}

const connectTimeout = 30 * time.Second

func (s *Service) ConnectChannel(ctx context.Context, p Principal, in ChannelInput) (Channel, error) {
	if err := p.require(ScopeChannelsManage); err != nil {
		return Channel{}, err
	}
	e, err := s.availableProvider(in.Provider)
	if err != nil {
		return Channel{}, err
	}
	if e.Auth() == providers.AuthOAuth2 {
		return Channel{}, invalid("provider", "this platform connects through its sign-in page: start with GET /channels/oauth/{provider}/start")
	}
	fields, err := credentialValues(e, in.Fields)
	if err != nil {
		return Channel{}, err
	}
	// The dashboard asks for a name for your own automation; API clients may leave it out (the platform's name is used).
	name := strings.TrimSpace(in.Name)
	cctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	creds, profile, err := e.Connect(s.providerCtx(cctx), fields)
	if err != nil {
		return Channel{}, connectError(err)
	}
	if name == "" {
		name = firstNonEmpty(profile.Name, profile.Handle, e.Name())
	}
	return s.saveChannel(ctx, p, e, name, creds, profile, in.Settings, in.GroupID)
}

// credentialValues trims the submitted credential fields and checks the required ones that apply.
func credentialValues(e providers.Entry, in map[string]string) (map[string]string, error) {
	all := e.CredentialFields()
	fields := map[string]string{}
	for _, f := range all {
		v := strings.TrimSpace(in[f.Key])
		if f.Required && v == "" && f.Applies(in) {
			return nil, invalid("fields."+f.Key, f.Label+" is required")
		}
		if v != "" {
			fields[f.Key] = v
		}
	}
	return fields, nil
}

func connectError(err error) error {
	var ve *providers.ValidationError
	if errors.As(err, &ve) {
		return invalid("fields."+ve.Field, ve.Msg)
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: "connect_failed", Status: 422, Message: "the platform did not accept these details: " + truncateRunes(err.Error(), 500)}
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func (s *Service) saveChannel(ctx context.Context, p Principal, e providers.Entry, name string, creds providers.Credentials,
	profile providers.Profile, settings map[string]any, groupID string) (Channel, error) {
	name, err := trimmed(name, "name", 100, true)
	if err != nil {
		return Channel{}, err
	}
	sealed, err := s.seal(creds)
	if err != nil {
		return Channel{}, err
	}
	if settings == nil {
		settings = map[string]any{}
	}
	if err := s.checkChannelSettings(ctx, s.Q, p.WorkspaceID, db.Channel{Provider: e.ID()}, e, settings); err != nil {
		return Channel{}, err
	}
	fp := s.channelFingerprint(e.ID(), creds, profile)
	if err := s.guardChannel(ctx, p.WorkspaceID, fp); err != nil {
		return Channel{}, err
	}
	profile.AvatarURL = providers.OwnAvatar(s.providerCtx(ctx), profile.AvatarURL) // before the transaction: a download
	now := s.now()
	row := db.Channel{ID: newID("ch"), WorkspaceID: p.WorkspaceID, Provider: e.ID(), Name: name, Handle: profile.Handle,
		AvatarUrl: profile.AvatarURL, ProfileUrl: profile.ProfileURL, Status: "connected", Credentials: sealed,
		Settings: mustJSON(settings), Comments: boolInt(!profile.NoComments), CreatedAt: now, UpdatedAt: now}
	err = s.tx(ctx, func(q *db.Queries) error {
		if err := s.useChannelQuota(ctx, q, p.WorkspaceID); err != nil {
			return err
		}
		if row.GroupID, err = s.channelGroupFor(ctx, q, p.WorkspaceID, groupID); err != nil {
			return err
		}
		if err := q.CreateChannel(ctx, db.CreateChannelParams{ID: row.ID, WorkspaceID: row.WorkspaceID, Provider: row.Provider,
			Name: row.Name, Handle: row.Handle, AvatarUrl: row.AvatarUrl, ProfileUrl: row.ProfileUrl, Status: row.Status,
			Credentials: row.Credentials, Settings: row.Settings, GroupID: row.GroupID, CreatedAt: now, UpdatedAt: now}); err != nil {
			return err
		}
		if err := q.SetChannelComments(ctx, db.SetChannelCommentsParams{Comments: row.Comments, ID: row.ID}); err != nil {
			return err
		}
		if err := s.recordFingerprint(ctx, q, p.WorkspaceID, fp.kind, fp.fp); err != nil {
			return err
		}
		_, err := s.emitRef(ctx, q, p, "channel.connected", Ref{Channel: row.ID}, map[string]any{"channel": toChannelOut(row)})
		return err
	})
	if err != nil {
		return Channel{}, err
	}
	s.scheduleRefresh(ctx, row, creds)
	s.queueEventSync(ctx, row)
	return toChannelOut(row), nil
}

// ---- OAuth ----

// oauthState is self-contained and signed: provider, workspace, nonce and expiry, so the callback needs no
// server-side state and a state from another workspace or an old one is refused.
type oauthState struct {
	Provider  string `json:"p"`
	Workspace string `json:"w"`
	Nonce     string `json:"n"`
	Expires   int64  `json:"e"`
	// Link: the connect link (channel_links.id) a customer started from; "" for the team's own sign-ins. A state
	// carries one or the other, so neither flow can finish the other's sign-in.
	Link string `json:"l,omitempty"`
	// Carry: what a platform's step before the sign-in returned (Mastodon: the app registered on the person's
	// server), sealed; it comes back to the exchange as extras.
	Carry string `json:"c,omitempty"`
}

func (s *Service) signState(st oauthState) (string, error) {
	if len(s.Cfg.SecretKey) == 0 {
		return "", errNoSecretKey
	}
	body := base64.RawURLEncoding.EncodeToString([]byte(mustJSON(st)))
	mac := hmac.New(sha256.New, s.Cfg.SecretKey)
	mac.Write([]byte(body))
	return body + "." + hex.EncodeToString(mac.Sum(nil)), nil
}

func (s *Service) verifyState(raw, provider, workspace string) (oauthState, error) {
	st, err := s.decodeState(raw)
	if err != nil {
		return st, err
	}
	if st.Provider != provider || st.Workspace != workspace {
		return st, invalid("state", "belongs to another connection")
	}
	return st, nil
}

// decodeState checks a state's signature and expiry; the caller checks whose it is.
func (s *Service) decodeState(raw string) (oauthState, error) {
	var st oauthState
	body, sig, ok := strings.Cut(raw, ".")
	if !ok || len(s.Cfg.SecretKey) == 0 {
		return st, invalid("state", "is invalid")
	}
	mac := hmac.New(sha256.New, s.Cfg.SecretKey)
	mac.Write([]byte(body))
	want, err := hex.DecodeString(sig)
	if err != nil || !hmac.Equal(want, mac.Sum(nil)) {
		return st, invalid("state", "is invalid")
	}
	b, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || json.Unmarshal(b, &st) != nil {
		return st, invalid("state", "is invalid")
	}
	if s.Now().Unix() > st.Expires {
		return st, &Error{Code: "state_expired", Status: 410, Message: "the connection took too long; start again"}
	}
	return st, nil
}

// pkceVerifier is the PKCE code_verifier of one sign-in (RFC 7636). It is derived from the state's nonce with
// the server's key, so the callback recomputes it and nothing is stored; without the key nobody can.
func (s *Service) pkceVerifier(st oauthState) string {
	mac := hmac.New(sha256.New, s.Cfg.SecretKey)
	mac.Write([]byte("pkce:" + st.Provider + ":" + st.Workspace + ":" + st.Nonce))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) // 43 characters, as RFC 7636 asks
}

// withVerifier copies the caller's extras and sets the server-side PKCE verifier (a client cannot supply one).
func withVerifier(extra map[string]string, verifier string) map[string]string {
	out := make(map[string]string, len(extra)+1)
	for k, v := range extra {
		out[k] = v
	}
	out["code_verifier"] = verifier
	return out
}

// StartOAuth returns the platform's sign-in URL for a provider. redirect is where the platform sends the
// browser back (the dashboard's callback page), which then calls CompleteOAuth.
func (s *Service) StartOAuth(ctx context.Context, p Principal, providerID, redirect string, extra map[string]string) (string, error) {
	if err := p.require(ScopeChannelsManage); err != nil {
		return "", err
	}
	e, err := s.availableProvider(providerID)
	if err != nil {
		return "", err
	}
	if e.Auth() != providers.AuthOAuth2 {
		return "", invalid("provider", "this platform connects with a token: POST /channels with its fields")
	}
	if u, err := url.Parse(redirect); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", invalid("redirect", "must be an absolute http(s) URL")
	}
	app, err := s.providerApp(ctx, p.WorkspaceID, providerID)
	if err != nil {
		return "", err
	}
	st := oauthState{Provider: providerID, Workspace: p.WorkspaceID, Nonce: randomString(12), Expires: s.Now().Add(10 * time.Minute).Unix()}
	return s.beginOAuth(ctx, e, app, redirect, st, extra)
}

// beginOAuth signs the state and answers the platform's sign-in URL. A platform with a client per server
// (OAuthPreparer: Mastodon) gets the client staqly registered there, sealed in the state for the exchange.
func (s *Service) beginOAuth(ctx context.Context, e providers.Entry, app providers.App, redirect string, st oauthState, extra map[string]string) (string, error) {
	extra = withVerifier(extra, s.pkceVerifier(st))
	if p, ok := e.Provider.(providers.OAuthPreparer); ok {
		cctx, cancel := context.WithTimeout(s.providerCtx(ctx), connectTimeout)
		defer cancel()
		carry, err := s.serverClient(cctx, e.ID(), p, redirect, extra)
		if err != nil {
			return "", connectError(err)
		}
		if st.Carry, err = s.seal(carry); err != nil {
			return "", err
		}
		for k, v := range carry {
			extra[k] = v
		}
	}
	state, err := s.signState(st)
	if err != nil {
		return "", err
	}
	return s.authURL(ctx, e, app, redirect, state, extra)
}

// serverClient is the client staqly keeps on the server a sign-in goes to: the saved one while the server still
// knows it, else a new registration, saved for the next sign-in. It answers the client's values and "instance".
func (s *Service) serverClient(ctx context.Context, providerID string, p providers.OAuthPreparer, redirect string, extra map[string]string) (map[string]string, error) {
	server, err := p.OAuthServer(extra)
	if err != nil {
		return nil, err
	}
	key := db.GetOAuthClientParams{Provider: providerID, Server: server, RedirectUri: redirect}
	var client map[string]string
	if sealed, err := s.Q.GetOAuthClient(ctx, key); err == nil {
		if s.unseal(sealed, &client) != nil || !p.ClientWorks(ctx, server, client) {
			client = nil
		}
	} else if !isNoRows(err) {
		return nil, err
	}
	if client == nil {
		if client, err = p.RegisterClient(ctx, server, redirect); err != nil {
			return nil, err
		}
		sealed, err := s.seal(client)
		if err != nil {
			return nil, err
		}
		if err := s.W.SaveOAuthClient(context.WithoutCancel(ctx), db.SaveOAuthClientParams{Provider: providerID, Server: server,
			RedirectUri: redirect, Credentials: sealed, CreatedAt: s.now()}); err != nil {
			return nil, err
		}
	}
	client["instance"] = server
	return client, nil
}

// CompleteOAuth exchanges the code the platform sent back and saves the account as a channel. An existing
// channel of the same provider and handle is reconnected instead of duplicated. A sign-in that may publish as
// several accounts answers a pending connection to pick them from instead (GetPendingConnection).
func (s *Service) CompleteOAuth(ctx context.Context, p Principal, providerID, code, state, redirect string, extra map[string]string) (OAuthResult, error) {
	if err := p.require(ScopeChannelsManage); err != nil {
		return OAuthResult{}, err
	}
	e, err := s.availableProvider(providerID)
	if err != nil {
		return OAuthResult{}, err
	}
	st, err := s.verifyState(state, providerID, p.WorkspaceID)
	if err != nil {
		return OAuthResult{}, err
	}
	if st.Link != "" {
		return OAuthResult{}, invalid("state", "belongs to another connection")
	}
	return s.completeOAuth(ctx, p, e, st, code, redirect, extra, "")
}

// completeOAuth exchanges the code and saves (or reconnects) the channel, or keeps the sign-in for the person to
// pick its accounts; a new channel joins groupID ("" = Default).
func (s *Service) completeOAuth(ctx context.Context, p Principal, e providers.Entry, st oauthState, code, redirect string,
	extra map[string]string, groupID string) (OAuthResult, error) {
	providerID := e.ID()
	if code == "" {
		return OAuthResult{}, invalid("code", "is required")
	}
	app, err := s.providerApp(ctx, p.WorkspaceID, providerID)
	if err != nil {
		return OAuthResult{}, err
	}
	cctx, cancel := context.WithTimeout(s.providerCtx(ctx), connectTimeout)
	defer cancel()
	extra = withVerifier(extra, s.pkceVerifier(st))
	if st.Carry != "" {
		var carry map[string]string
		if err := s.unseal(st.Carry, &carry); err != nil {
			return OAuthResult{}, invalid("state", "is invalid")
		}
		for k, v := range carry { // the sealed values win over the callback's query
			extra[k] = v
		}
	}
	creds, profile, err := e.Exchange(cctx, app, redirect, code, extra)
	if err != nil {
		return OAuthResult{}, connectError(err)
	}
	return s.connectSignIn(ctx, p, e, creds, profile, st.Link, groupID)
}

func (s *Service) reconnectChannel(ctx context.Context, p Principal, row db.Channel, creds providers.Credentials, profile providers.Profile) (Channel, error) {
	fp := s.channelFingerprint(row.Provider, creds, profile)
	if err := s.guardChannel(ctx, p.WorkspaceID, fp); err != nil {
		return Channel{}, err
	}
	sealed, err := s.seal(creds)
	if err != nil {
		return Channel{}, err
	}
	profile.AvatarURL = providers.OwnAvatar(s.providerCtx(ctx), profile.AvatarURL)
	row.Credentials, row.Status, row.LastError, row.UpdatedAt = sealed, "connected", "", s.now()
	row.AvatarUrl, row.ProfileUrl = firstNonEmpty(profile.AvatarURL, row.AvatarUrl), firstNonEmpty(profile.ProfileURL, row.ProfileUrl)
	row.Comments = boolInt(!profile.NoComments) // a reconnect through an app that may comment turns them on
	err = s.tx(ctx, func(q *db.Queries) error {
		if err := q.SetChannelComments(ctx, db.SetChannelCommentsParams{Comments: row.Comments, ID: row.ID}); err != nil {
			return err
		}
		if err := s.recordFingerprint(ctx, q, p.WorkspaceID, fp.kind, fp.fp); err != nil {
			return err
		}
		if err := q.UpdateChannel(ctx, db.UpdateChannelParams{Name: row.Name, Handle: row.Handle, AvatarUrl: row.AvatarUrl,
			ProfileUrl: row.ProfileUrl, Status: row.Status, Credentials: row.Credentials, Settings: row.Settings, LastError: "",
			UpdatedAt: row.UpdatedAt, WorkspaceID: p.WorkspaceID, ID: row.ID}); err != nil {
			return err
		}
		_, err := s.emitRef(ctx, q, p, "channel.connected", Ref{Channel: row.ID}, map[string]any{"channel": toChannelOut(row), "reconnected": true})
		return err
	})
	if err != nil {
		return Channel{}, err
	}
	s.scheduleRefresh(ctx, row, creds)
	s.queueEventSync(ctx, row)
	return toChannelOut(row), nil
}

// ---- read, update, delete, test ----

// ListChannels lists the workspace's channels with their group and activity; the filter keeps one channel group.
func (s *Service) ListChannels(ctx context.Context, p Principal, f ChannelFilter) ([]Channel, error) {
	if err := p.require(ScopeChannelsRead); err != nil {
		return nil, err
	}
	rows, err := s.Q.ListChannels(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	activity, err := s.channelActivity(ctx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	group, err := s.groupResolver(ctx, s.Q, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	inGroup := strings.TrimSpace(f.Group)
	out := make([]Channel, 0, len(rows))
	for _, r := range rows {
		c := toChannelOut(r)
		c.GroupID = group(r.GroupID)
		if inGroup != "" && c.GroupID != inGroup {
			continue
		}
		c.Activity = activity(c.ID)
		c.RenewBy = s.renewBy(r)
		out = append(out, c)
	}
	return out, nil
}

// channelActivity reads every channel's activity in one query; the result answers per channel id.
func (s *Service) channelActivity(ctx context.Context, workspaceID string) (func(id string) *ChannelActivity, error) {
	rows, err := s.Q.ChannelActivity(ctx, db.ChannelActivityParams{WorkspaceID: workspaceID,
		Since: nullStr(formatTime(s.Now().UTC().Add(-activityWindow)))})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]db.ChannelActivityRow, len(rows))
	for _, r := range rows {
		byID[r.ChannelID] = r
	}
	opt := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	return func(id string) *ChannelActivity {
		r := byID[id]
		return &ChannelActivity{LastPublishedAt: opt(r.LastPublishedAt), LastPostID: opt(r.LastPostID),
			NextPublishAt: opt(r.NextPublishAt), Published30d: r.PublishedSince}
	}, nil
}

func (s *Service) GetChannel(ctx context.Context, p Principal, id string) (Channel, error) {
	if err := p.require(ScopeChannelsRead); err != nil {
		return Channel{}, err
	}
	row, err := s.channelRow(ctx, p, id)
	if err != nil {
		return Channel{}, err
	}
	activity, err := s.channelActivity(ctx, p.WorkspaceID)
	if err != nil {
		return Channel{}, err
	}
	group, err := s.groupResolver(ctx, s.Q, p.WorkspaceID)
	if err != nil {
		return Channel{}, err
	}
	out := toChannelOut(row)
	out.GroupID = group(row.GroupID)
	out.Activity = activity(row.ID)
	out.RenewBy = s.renewBy(row)
	return out, nil
}

// renewNotice is how long before an unrenewable sign-in runs out people are told (channel.expiring).
const renewNotice = 14 * 24 * time.Hour

// runsOut: when the platform ends these credentials unless the person signs in again (providers.Unrenewable).
func runsOut(provider string, creds providers.Credentials) (time.Time, bool) {
	if e, ok := providers.Get(provider); ok {
		if u, ok := e.Provider.(providers.Unrenewable); ok {
			return u.RunsOut(creds)
		}
	}
	return time.Time{}, false
}

// renewBy is a channel's renew_by: nil for a sign-in staqly renews itself, or one already refused.
func (s *Service) renewBy(row db.Channel) *string {
	if e, ok := providers.Get(row.Provider); !ok || row.Status == "needs_reconnect" {
		return nil
	} else if _, ok := e.Provider.(providers.Unrenewable); !ok {
		return nil // nothing to unseal for every other platform
	}
	var creds providers.Credentials
	if s.unseal(row.Credentials, &creds) != nil {
		return nil
	}
	exp, ok := runsOut(row.Provider, creds)
	if !ok {
		return nil
	}
	at := formatTime(exp)
	return &at
}

func (s *Service) channelRow(ctx context.Context, p Principal, id string) (db.Channel, error) {
	row, err := s.Q.GetChannel(ctx, db.GetChannelParams{WorkspaceID: p.WorkspaceID, ID: id})
	if isNoRows(err) {
		return row, notFound("channel")
	}
	return row, err
}

func (s *Service) UpdateChannel(ctx context.Context, p Principal, id string, in ChannelPatch) (Channel, error) {
	if err := p.require(ScopeChannelsManage); err != nil {
		return Channel{}, err
	}
	// Reconnecting with new fields talks to the platform first, outside the transaction.
	var reconnected *struct {
		sealed  string
		profile providers.Profile
		fp      channelPrint
	}
	if in.Fields != nil {
		row, err := s.channelRow(ctx, p, id)
		if err != nil {
			return Channel{}, err
		}
		e, err := s.availableProvider(row.Provider)
		if err != nil {
			return Channel{}, err
		}
		if e.Auth() == providers.AuthOAuth2 {
			return Channel{}, invalid("fields", "this platform reconnects through its sign-in page: start with GET /channels/oauth/{provider}/start")
		}
		fields, err := credentialValues(e, in.Fields)
		if err != nil {
			return Channel{}, err
		}
		cctx, cancel := context.WithTimeout(ctx, connectTimeout)
		defer cancel()
		creds, profile, err := e.Connect(s.providerCtx(cctx), fields)
		if err != nil {
			return Channel{}, connectError(err)
		}
		fp := s.channelFingerprint(row.Provider, creds, profile)
		if err := s.guardChannel(ctx, p.WorkspaceID, fp); err != nil {
			return Channel{}, err
		}
		sealed, err := s.seal(creds)
		if err != nil {
			return Channel{}, err
		}
		profile.AvatarURL = providers.OwnAvatar(s.providerCtx(ctx), profile.AvatarURL)
		reconnected = &struct {
			sealed  string
			profile providers.Profile
			fp      channelPrint
		}{sealed, profile, fp}
	}
	var out db.Channel
	err := s.tx(ctx, func(q *db.Queries) error {
		row, err := q.GetChannel(ctx, db.GetChannelParams{WorkspaceID: p.WorkspaceID, ID: id})
		if isNoRows(err) {
			return notFound("channel")
		}
		if err != nil {
			return err
		}
		if reconnected != nil {
			row.Credentials, row.Status, row.LastError = reconnected.sealed, "connected", ""
			if reconnected.profile.Handle != "" {
				row.Handle = reconnected.profile.Handle
			}
			if reconnected.profile.AvatarURL != "" {
				row.AvatarUrl = reconnected.profile.AvatarURL
			}
			if reconnected.profile.ProfileURL != "" {
				row.ProfileUrl = reconnected.profile.ProfileURL
			}
			if err := s.recordFingerprint(ctx, q, p.WorkspaceID, reconnected.fp.kind, reconnected.fp.fp); err != nil {
				return err
			}
		}
		if in.Name != nil {
			if row.Name, err = trimmed(*in.Name, "name", 100, true); err != nil {
				return err
			}
		}
		if in.Settings != nil {
			e, ok := providers.Get(row.Provider)
			if !ok {
				return invalid("settings", "this channel's provider is not part of this build")
			}
			if err := s.checkChannelSettings(ctx, q, p.WorkspaceID, row, e, in.Settings); err != nil {
				return err
			}
			row.Settings = mustJSON(in.Settings)
		}
		if in.GroupID != nil {
			if row.GroupID, err = s.channelGroupFor(ctx, q, p.WorkspaceID, *in.GroupID); err != nil {
				return err
			}
			if err := q.SetChannelGroup(ctx, db.SetChannelGroupParams{GroupID: row.GroupID, UpdatedAt: s.now(),
				WorkspaceID: p.WorkspaceID, ID: id}); err != nil {
				return err
			}
		}
		if in.Status != nil {
			switch *in.Status {
			case "disabled":
				row.Status = "disabled"
			case "connected":
				if row.Status == "needs_reconnect" && reconnected == nil {
					return conflict("this channel needs reconnecting: send its credential fields again or go through its sign-in page")
				}
				row.Status, row.LastError = "connected", ""
			default:
				return invalid("status", "must be connected or disabled")
			}
		}
		row.UpdatedAt = s.now()
		if err := q.UpdateChannel(ctx, db.UpdateChannelParams{Name: row.Name, Handle: row.Handle, AvatarUrl: row.AvatarUrl,
			ProfileUrl: row.ProfileUrl, Status: row.Status, Credentials: row.Credentials, Settings: row.Settings,
			LastError: row.LastError, UpdatedAt: row.UpdatedAt, WorkspaceID: p.WorkspaceID, ID: id}); err != nil {
			return err
		}
		out = row
		_, err = s.emitRef(ctx, q, p, "channel.updated", Ref{Channel: id}, map[string]any{"channel": toChannelOut(row)})
		return err
	})
	if err != nil {
		return Channel{}, err
	}
	return toChannelOut(out), nil
}

// DeleteChannel removes the account; targets on it go with it (posts keep their other targets).
func (s *Service) DeleteChannel(ctx context.Context, p Principal, id string) error {
	if err := p.require(ScopeChannelsManage); err != nil {
		return err
	}
	return s.tx(ctx, func(q *db.Queries) error {
		row, err := q.GetChannel(ctx, db.GetChannelParams{WorkspaceID: p.WorkspaceID, ID: id})
		if isNoRows(err) {
			return notFound("channel")
		}
		if err != nil {
			return err
		}
		// The channel stays as a row without credentials, so posts it published still show where they went. Its
		// targets that never went out go with it: posts still publishing to it lose that target, and their other
		// targets decide how they end, or they would wait for this one for good. A send that is at the platform
		// right now keeps its target: its job records what the platform answered (the post may be live).
		publishing, err := q.PublishingPostsOfChannel(ctx, id)
		if err != nil {
			return err
		}
		sending := []string{}
		for _, postID := range publishing {
			running, err := s.jobRunning(ctx, q, "publish_target:"+postID+":"+id)
			if err != nil {
				return err
			}
			if running {
				sending = append(sending, postID)
			}
		}
		if _, err := q.DeleteChannel(ctx, db.DeleteChannelParams{DeletedAt: nullStr(s.now()), WorkspaceID: p.WorkspaceID, ID: id}); err != nil {
			return err
		}
		if err := q.DeleteUnpublishedTargetsOfChannel(ctx, db.DeleteUnpublishedTargetsOfChannelParams{ChannelID: id, Sending: mustJSON(sending)}); err != nil {
			return err
		}
		if err := s.cancelJobs(ctx, q, "refresh_channel:"+id); err != nil {
			return err
		}
		if err := s.unwaitChannel(ctx, q, p, id); err != nil {
			return err
		}
		for _, postID := range publishing {
			for _, k := range []string{"publish_target:", "target_timeout:"} {
				if err := s.cancelJobs(ctx, q, k+postID+":"+id); err != nil {
					return err
				}
			}
			if err := s.settlePost(ctx, q, p, p.WorkspaceID, postID); err != nil {
				return err
			}
		}
		_, err = s.emitRef(ctx, q, p, "channel.disconnected", Ref{Channel: id}, map[string]any{"channel": toChannelOut(row)})
		return err
	})
}

// TestChannel checks the stored credentials against the platform and reports the profile.
func (s *Service) TestChannel(ctx context.Context, p Principal, id string) (map[string]any, error) {
	if err := p.require(ScopeChannelsManage); err != nil {
		return nil, err
	}
	row, err := s.channelRow(ctx, p, id)
	if err != nil {
		return nil, err
	}
	e, ok := providers.Get(row.Provider)
	if !ok {
		return nil, conflict("this channel's provider is not part of this build")
	}
	if e.Auth() == providers.AuthOAuth2 {
		unlock, err := s.lockRefresh(ctx, row)
		if err != nil {
			return nil, err
		}
		defer unlock() // a refresh rotates the refresh token: read it under the lock
	}
	stored, creds, err := s.storedCredentials(ctx, row.ID)
	if errors.Is(err, providers.ErrReauth) {
		return map[string]any{"ok": false, "error": err.Error()}, nil
	}
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(s.providerCtx(ctx), connectTimeout)
	defer cancel()
	var profile providers.Profile
	switch e.Auth() {
	case providers.AuthOAuth2:
		app, err := s.providerApp(ctx, p.WorkspaceID, row.Provider)
		if err != nil {
			return nil, err
		}
		fresh, err := e.Refresh(cctx, app, creds)
		if err != nil {
			if errors.Is(err, providers.ErrReauth) { // a platform that can't be reached now is no reason to reconnect
				s.markChannel(ctx, stored, "needs_reconnect", err.Error())
			}
			return map[string]any{"ok": false, "error": truncateRunes(err.Error(), 500)}, nil
		}
		if sealed, err := s.seal(fresh); err == nil {
			if n, err := s.W.RenewChannelCredentials(context.WithoutCancel(ctx), db.RenewChannelCredentialsParams{Credentials: sealed, UpdatedAt: s.now(), ID: row.ID, Was: stored.Credentials}); err == nil && n > 0 {
				stored.Credentials = sealed
				s.shareRefresh(ctx, row, creds, fresh)
			}
		}
		profile = providers.Profile{Handle: row.Handle, Name: row.Name}
	default:
		_, profile, err = e.Connect(s.providerCtx(cctx), map[string]string(creds))
		if err != nil {
			var field *providers.ValidationError
			if errors.Is(err, providers.ErrReauth) || errors.Is(err, providers.ErrRejected) || errors.As(err, &field) {
				s.markChannel(ctx, stored, "needs_reconnect", err.Error())
			}
			return map[string]any{"ok": false, "error": truncateRunes(err.Error(), 500)}, nil
		}
	}
	if stored.Status == "needs_reconnect" {
		s.markChannel(ctx, stored, "connected", "")
	}
	return map[string]any{"ok": true, "profile": profile}, nil
}

// ChannelOptions lists the choices of a remote setting the platform gives for the channel (Slack's channels).
func (s *Service) ChannelOptions(ctx context.Context, p Principal, id, key string) ([]providers.Option, error) {
	if err := p.require(ScopeChannelsRead); err != nil {
		return nil, err
	}
	row, err := s.channelRow(ctx, p, id)
	if err != nil {
		return nil, err
	}
	e, ok := providers.Get(row.Provider)
	if !ok {
		return nil, conflict("this channel's provider is not part of this build")
	}
	lister, ok := e.Provider.(providers.OptionLister)
	remote := false
	for _, f := range e.SettingsFields() {
		remote = remote || (f.Key == key && f.Kind == "remote")
	}
	if !ok || !remote {
		return nil, notFound("setting")
	}
	_, creds, err := s.storedCredentials(ctx, row.ID)
	if errors.Is(err, providers.ErrReauth) {
		return nil, conflict(err.Error())
	}
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(s.providerCtx(ctx), connectTimeout)
	defer cancel()
	out, err := lister.Options(cctx, creds, key)
	if err != nil {
		// The platform's own reason: nothing was typed, so "did not accept these details" would mislead.
		return nil, &Error{Code: "connect_failed", Status: 422, Message: truncateRunes(err.Error(), 500)}
	}
	return out, nil
}

func (s *Service) markChannel(ctx context.Context, checked db.Channel, status, lastError string) {
	if err := s.W.SetChannelHealth(ctx, db.SetChannelHealthParams{WorkspaceID: checked.WorkspaceID, ID: checked.ID,
		PreviousStatus: checked.Status, Was: checked.Credentials, Status: status, LastError: truncateRunes(lastError, 500), UpdatedAt: s.now()}); err != nil {
		s.logger(ctx).Warn("channel health not saved", "channel_id", checked.ID, "err", err)
	}
}

// scheduleRefresh queues a token refresh a day before the credentials expire ("expires_at", RFC3339 or unix).
func (s *Service) scheduleRefresh(ctx context.Context, row db.Channel, creds providers.Credentials) {
	exp, ok := credentialsExpiry(creds)
	if !ok {
		return
	}
	runAt := exp.Add(-24 * time.Hour)
	if _, ok := runsOut(row.Provider, creds); ok && exp.Add(-renewNotice).After(s.Now()) {
		runAt = exp.Add(-renewNotice) // nothing to renew: the look that far ahead tells people (refreshChannel)
	}
	if runAt.Before(s.Now()) {
		// Short-lived tokens (X: 2 hours) refresh half an hour before they run out, not again and again
		// right away; one about to expire is refreshed when it is used (refreshIfDue).
		runAt = exp.Add(-30 * time.Minute)
		if runAt.Before(s.Now().Add(time.Minute)) {
			return
		}
	}
	_ = s.enqueue(ctx, s.W, row.WorkspaceID, "refresh_channel", "refresh_channel:"+row.ID, map[string]any{"channel_id": row.ID}, runAt, 3)
}

// advanceRenewalNotices runs when the queue starts: a sign-in that can't be renewed and was connected before
// channel.expiring existed still has its look queued a day before the end. That look moves to renewNotice ahead
// (now, when that has passed), so those channels are announced like new ones. Only a queued look dated before the
// end moves: after the announcement the next one waits past the end, so every later start leaves it alone.
func (s *Service) advanceRenewalNotices(ctx context.Context) {
	for _, e := range providers.All() {
		if _, ok := e.Provider.(providers.Unrenewable); !ok {
			continue
		}
		rows, err := s.Q.ConnectedChannelsOfProvider(ctx, e.ID())
		if err != nil {
			s.logger(ctx).Warn("renewal notices: channels not read", "provider", e.ID(), "err", err)
			continue
		}
		for _, r := range rows {
			row, err := s.Q.GetChannelByID(ctx, r.ID)
			if err != nil {
				continue
			}
			var creds providers.Credentials
			if s.unseal(row.Credentials, &creds) != nil {
				continue
			}
			exp, ok := runsOut(row.Provider, creds)
			if !ok || !exp.After(s.Now()) {
				continue
			}
			want := exp.Add(-renewNotice)
			if want.Before(s.Now()) {
				want = s.Now()
			}
			key := "refresh_channel:" + row.ID
			err = s.tx(ctx, func(q *db.Queries) error {
				queued, err := s.river.JobListTx(ctx, s.sqlTx(q), river.NewJobListParams().Kinds("refresh_channel").States(queuedJobStates...).
					Where(s.jobArgsWhere("key"), river.NamedArgs{"key": key}).First(1))
				if err != nil || len(queued.Jobs) == 0 {
					return err // none, or running right now
				}
				if at := queued.Jobs[0].ScheduledAt; !at.Before(exp) || !at.After(want.Add(time.Minute)) {
					return nil // announced already, or early enough
				}
				return s.enqueue(ctx, q, row.WorkspaceID, "refresh_channel", key, map[string]any{"channel_id": row.ID}, want, 3)
			})
			if err != nil {
				s.logger(ctx).Warn("renewal notices: look not moved", "channel_id", row.ID, "err", err)
			}
		}
	}
}

func credentialsExpiry(creds providers.Credentials) (time.Time, bool) {
	v := creds["expires_at"]
	if v == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, true
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		return time.Unix(n, 0), true
	}
	return time.Time{}, false
}

// refreshRetryDelay: a token refresh that failed every attempt without the platform refusing the sign-in
// (unreachable, 5xx) runs again this much later.
const refreshRetryDelay = 15 * time.Minute

// refreshChannel is the refresh_channel job: a refused refresh marks the channel needs_reconnect; an unreachable
// platform is tried again (jobFailed), the channel stays connected.
func (s *Service) refreshChannel(ctx context.Context, channelID string) error {
	row, err := s.Q.GetChannelByID(ctx, channelID)
	if isNoRows(err) {
		return nil // gone
	}
	if err != nil {
		return err
	}
	// The credentials are read (again) under the lock: a publish or a sibling may have just refreshed them.
	unlock, err := s.lockRefresh(ctx, row)
	if err != nil {
		return err
	}
	defer unlock()
	if row, err = s.Q.GetChannelByID(ctx, channelID); isNoRows(err) {
		return nil
	} else if err != nil {
		return err
	}
	e, ok := providers.Get(row.Provider)
	if !ok || e.Auth() != providers.AuthOAuth2 || row.Status == "disabled" {
		return nil
	}
	creds, err := s.channelCredentials(ctx, row)
	if err != nil {
		return nil // marked needs_reconnect
	}
	app, err := s.providerApp(ctx, row.WorkspaceID, row.Provider)
	if err != nil {
		return s.channelNeedsReconnect(ctx, row, err)
	}
	cctx, cancel := context.WithTimeout(s.providerCtx(ctx), connectTimeout)
	defer cancel()
	fresh, err := e.Refresh(cctx, app, creds)
	if errors.Is(err, providers.ErrReauth) {
		return s.channelNeedsReconnect(ctx, row, err)
	}
	if err != nil {
		return err // the platform could not be reached: the job tries again, then again later (jobFailed)
	}
	sealed, err := s.seal(fresh)
	if err != nil {
		return err
	}
	// Saved even if the job's budget just ran out: the platform may have spent the old refresh token already.
	// Only over the credentials read above: a channel removed, wiped (a platform's data deletion request) or
	// connected again meanwhile keeps what it has now.
	n, err := s.W.RenewChannelCredentials(context.WithoutCancel(ctx), db.RenewChannelCredentialsParams{Credentials: sealed, UpdatedAt: s.now(), ID: row.ID, Was: row.Credentials})
	if err != nil || n == 0 {
		return err
	}
	s.shareRefresh(ctx, row, creds, fresh)
	s.syncComments(ctx, row, creds, fresh)
	if old, ok := credentialsExpiry(creds); ok {
		if exp, ok := credentialsExpiry(fresh); ok && exp.Equal(old) {
			// Nothing was renewed (a platform without refresh tokens, like LinkedIn for most apps): people are told
			// now, once (this look runs once per sign-in, and the event and the next look are one transaction), and
			// the next look is when the token runs out, so the channel turns needs_reconnect and alerts then, not
			// at its next post.
			sys := Principal{WorkspaceID: row.WorkspaceID, Kind: PrincipalSystem, ID: "channels", Name: "Channels"}
			return s.tx(ctx, func(q *db.Queries) error {
				if _, ok := runsOut(row.Provider, fresh); ok {
					out := toChannelOut(row)
					out.RenewBy = s.renewBy(row)
					if _, err := s.emitRef(ctx, q, sys, "channel.expiring", Ref{Channel: row.ID}, map[string]any{"channel": out}); err != nil {
						return err
					}
				}
				return s.enqueue(ctx, q, row.WorkspaceID, "refresh_channel", "refresh_channel:"+row.ID, map[string]any{"channel_id": row.ID}, exp.Add(time.Minute), 3)
			})
		}
	}
	s.scheduleRefresh(ctx, row, fresh)
	return nil
}

// A rotating sign-in is shared by a workspace's sibling channels. PostgreSQL also serializes separate
// server processes; no transaction stays open while the provider is called. The local gates avoid reserving
// a pool connection for every waiter. ponytail: one small gate per workspace/platform is never pruned.
var refreshLocks sync.Map // workspace id + ":" + provider -> chan struct{}

const refreshAdvisoryKey = "hashtextextended(current_schema() || ':staqly:oauth:' || ?, 0)"

func (s *Service) lockRefresh(ctx context.Context, row db.Channel) (func(), error) {
	v, _ := refreshLocks.LoadOrStore(row.WorkspaceID+":"+row.Provider, make(chan struct{}, 1))
	gate := v.(chan struct{})
	select {
	case gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	unlock := func() { <-gate }
	if !s.pg {
		return unlock, nil
	}
	if s.DB.Stats().MaxOpenConnections == 1 {
		unlock()
		return nil, errors.New("OAuth refresh needs at least two PostgreSQL connections")
	}
	select {
	case s.refreshSlots <- struct{}{}:
	case <-ctx.Done():
		unlock()
		return nil, ctx.Err()
	}
	release := func() {
		<-s.refreshSlots
		unlock()
	}
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		release()
		return nil, err
	}
	key := row.WorkspaceID + ":" + row.Provider
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock("+refreshAdvisoryKey+")", key); err != nil {
		// A canceled acquire may have reached the server: closing the physical session is definitive.
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		_ = conn.Close()
		release()
		return nil, err
	}
	return func() {
		defer release()
		defer conn.Close()
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), jobWriteTimeout)
		defer cancel()
		if _, err := conn.ExecContext(cleanup, "SELECT pg_advisory_unlock("+refreshAdvisoryKey+")", key); err != nil {
			// Conn.Close alone returns it to the pool, potentially still owning a session lock.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			s.logger(cleanup).Warn("OAuth refresh lock release failed", "err", err)
		}
	}, nil
}

// storedCredentials reads a channel's credentials as saved now (another run may have refreshed them).
func (s *Service) storedCredentials(ctx context.Context, channelID string) (db.Channel, providers.Credentials, error) {
	row, err := s.Q.GetChannelByID(ctx, channelID)
	if err != nil {
		return row, nil, err
	}
	creds, err := s.channelCredentials(ctx, row)
	return row, creds, err
}

// channelCredentials opens a channel's sealed credentials. When this server's key can't open them (a restore
// without secret.key, a changed STAQLY_SECRET_KEY) no retry will help: the channel is marked needs_reconnect and
// the error is a providers.ErrReauth, which every caller already settles as "reconnect the channel".
func (s *Service) channelCredentials(ctx context.Context, row db.Channel) (providers.Credentials, error) {
	var creds providers.Credentials
	if err := s.unseal(row.Credentials, &creds); err != nil {
		f := &providers.Failure{Kind: providers.ErrReauth, Msg: errUnreadableCredentials}
		_ = s.channelNeedsReconnect(context.WithoutCancel(ctx), row, f)
		return nil, f
	}
	return creds, nil
}

// refreshIfDue refreshes an OAuth channel whose access token runs out within two minutes (X tokens last two
// hours) and saves the new credentials; a failed refresh marks the channel needs_reconnect.
func (s *Service) refreshIfDue(ctx context.Context, row db.Channel, e providers.Entry, creds providers.Credentials) (providers.Credentials, error) {
	due := func(c providers.Credentials) bool {
		exp, ok := credentialsExpiry(c)
		return ok && !exp.After(s.Now().Add(2*time.Minute))
	}
	if e.Auth() != providers.AuthOAuth2 || !due(creds) {
		return creds, nil
	}
	unlock, err := s.lockRefresh(ctx, row)
	if err != nil {
		return nil, err
	}
	defer unlock()
	was := row.Credentials
	if now, stored, err := s.storedCredentials(ctx, row.ID); err == nil {
		if !due(stored) {
			return stored, nil // refreshed by another run while this one waited
		}
		creds, was = stored, now.Credentials
	}
	app, err := s.providerApp(ctx, row.WorkspaceID, row.Provider)
	var appErr *Error
	if errors.As(err, &appErr) {
		// No usable app (none saved, or one that can't be read): a retry would not help, as in refreshChannel.
		_ = s.channelNeedsReconnect(ctx, row, appErr)
		return nil, &providers.Failure{Kind: providers.ErrReauth, Msg: appErr.Message}
	}
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(s.providerCtx(ctx), connectTimeout)
	defer cancel()
	fresh, err := e.Refresh(cctx, app, creds)
	if errors.Is(err, providers.ErrReauth) {
		_ = s.channelNeedsReconnect(ctx, row, err)
		return nil, &providers.Failure{Kind: providers.ErrReauth, Msg: "the sign-in expired and could not be renewed: " + err.Error()}
	}
	if err != nil {
		// Not reachable right now: the publish is retried, the channel stays connected.
		return nil, &providers.Failure{Msg: "the sign-in could not be renewed right now: " + err.Error()}
	}
	sealed, err := s.seal(fresh)
	if err != nil {
		return nil, err
	}
	n, err := s.W.RenewChannelCredentials(context.WithoutCancel(ctx), db.RenewChannelCredentialsParams{Credentials: sealed, UpdatedAt: s.now(), ID: row.ID, Was: was})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		// Removed, wiped (a platform's data deletion request) or connected again while the platform was asked:
		// the renewed sign-in is dropped, and the publish is retried with what the channel has now.
		return nil, &providers.Failure{Msg: "the channel's sign-in changed while it was being renewed"}
	}
	s.shareRefresh(ctx, row, creds, fresh)
	s.syncComments(ctx, row, creds, fresh)
	s.scheduleRefresh(ctx, row, fresh)
	return fresh, nil
}

// syncComments: a refresh that finds the comments permission taken away (or back) turns the channel's comments
// off (or on), as connecting does.
func (s *Service) syncComments(ctx context.Context, row db.Channel, old, fresh providers.Credentials) {
	if old["no_comments"] == fresh["no_comments"] {
		return
	}
	if err := s.W.SetChannelComments(context.WithoutCancel(ctx), db.SetChannelCommentsParams{Comments: boolInt(fresh["no_comments"] != "true"), ID: row.ID}); err != nil {
		s.logger(ctx).Warn("channel comments not saved", "channel_id", row.ID, "err", err)
	}
}

// shareRefresh hands a renewed sign-in to the other channels made from the same one (the accounts picked after one
// sign-in: Tumblr blogs, Slack channels). Platforms that rotate refresh tokens retire the old one when it is used,
// so a sibling still holding it could not renew any more. Called under the refresh lock, which siblings share.
func (s *Service) shareRefresh(ctx context.Context, row db.Channel, old, fresh providers.Credentials) {
	was := old["refresh_token"]
	if was == "" || fresh["refresh_token"] == "" || fresh["refresh_token"] == was {
		return
	}
	rows, err := s.Q.ListChannels(ctx, row.WorkspaceID)
	if err != nil {
		return
	}
	for _, other := range rows {
		if other.ID == row.ID || other.Provider != row.Provider {
			continue
		}
		var c providers.Credentials
		if s.unseal(other.Credentials, &c) != nil || c["refresh_token"] != was {
			continue
		}
		for _, k := range []string{"access_token", "refresh_token", "expires_at", "refresh_expires_at"} {
			if v, ok := fresh[k]; ok {
				c[k] = v
			}
		}
		if sealed, err := s.seal(c); err == nil {
			_, _ = s.W.RenewChannelCredentials(context.WithoutCancel(ctx), db.RenewChannelCredentialsParams{Credentials: sealed, UpdatedAt: s.now(), ID: other.ID, Was: other.Credentials})
		}
	}
}

// channelNeedsReconnect marks a channel whose sign-in the platform refused. One already marked stays as it is, so
// several posts failing on it at once alert once; one turned off meanwhile stays off. The check and the change are
// one conditional UPDATE, so two workers failing at the same moment cannot both pass it.
func (s *Service) channelNeedsReconnect(ctx context.Context, row db.Channel, cause error) error {
	sys := Principal{WorkspaceID: row.WorkspaceID, Kind: PrincipalSystem, ID: "channels", Name: "Channels"}
	return s.tx(ctx, func(q *db.Queries) error {
		n, err := q.MarkChannelNeedsReconnect(ctx, db.MarkChannelNeedsReconnectParams{LastError: truncateRunes(cause.Error(), 500), UpdatedAt: s.now(), ID: row.ID})
		if err != nil || n == 0 {
			return err
		}
		row.Status = "needs_reconnect"
		_, err = s.emitRef(ctx, q, sys, "channel.needs_reconnect", Ref{Channel: row.ID}, map[string]any{"channel": toChannelOut(row), "error": cause.Error()})
		return err
	})
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// MoveInstagramLoginChannels runs at start: channels connected with Instagram login become instagram_standalone.
// Before v0.34 both sign-ins were "instagram", told apart only by the sealed credentials, which a migration can't read.
// ponytail: reads every Instagram channel at each start; drop it once nobody upgrades from before v0.34.
func (s *Service) MoveInstagramLoginChannels(ctx context.Context) error {
	rows, err := s.Q.InstagramChannels(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		var c providers.Credentials
		if s.unseal(r.Credentials, &c) != nil || c["login"] != "instagram" {
			continue
		}
		if err := s.W.SetChannelProvider(ctx, db.SetChannelProviderParams{Provider: "instagram_standalone", WorkspaceID: r.WorkspaceID, ID: r.ID}); err != nil {
			return err
		}
	}
	return nil
}
