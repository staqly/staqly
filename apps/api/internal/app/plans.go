package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/staqly/staqly/apps/api/internal/db"
)

// Unlimited marks a limit that does not apply.
const Unlimited = -1

const (
	LimitPostsPerMonth = "posts_per_month"
	LimitChannels      = "channels"
	LimitAlerts        = "alerts"
	LimitWebhooks      = "webhooks"
	LimitAPIKeys       = "api_keys"
	LimitStorage       = "storage_bytes"
	LimitMaxUpload     = "max_upload_bytes"
	LimitDataExport    = "data_export"
	// LimitXPosts: posts to X this month (each post and reply; one with a live link counts XLinkPostWeight).
	LimitXPosts = "x_posts_per_period"
	// LimitLinkedInPosts: posts to LinkedIn (profiles and Pages) this month; LimitLinkedInVideos: those with a video.
	LimitLinkedInPosts  = "linkedin_posts_per_period"
	LimitLinkedInVideos = "linkedin_videos_per_period"
	LimitAIMonthlyCents = "ai_monthly_cents"
	// UsageSeats: the usage meter of billed seats (members); seats are billed per user, never capped.
	UsageSeats = "seats"
)

type PlanLimits struct {
	// PostsPerMonth: posts created per calendar month (by people, agents and schedules).
	PostsPerMonth int64 `json:"posts_per_month"`
	// Channels: connected accounts.
	Channels       int64 `json:"channels"`
	Alerts         int64 `json:"alerts"`
	Webhooks       int64 `json:"webhooks"`
	Keys           int64 `json:"api_keys"` // active API keys; not APIKeys, as CodeQL reads any api.?key name as a secret
	StorageBytes   int64 `json:"storage_bytes"`
	MaxUploadBytes int64 `json:"max_upload_bytes"`
	// DataExport: full workspace ZIP exports with media files (backups) and
	// event exports. Without it (Starter) the workspace export is data only.
	DataExport bool `json:"data_export"`
	// XPostsPerPeriod: posts to X included per month (each post and thread reply; one with a live link counts
	// XLinkPostWeight). Shared per workspace and sized against the discounted annual price; bought
	// credits (XBundles) come on top.
	XPostsPerPeriod int64 `json:"x_posts_per_period"`
	// LinkedInPostsPerPeriod: posts to LinkedIn included per month (profiles and Pages; comments don't count);
	// LinkedInVideosPerPeriod: how many of them may carry a video. LinkedIn's API quotas are per day and shared
	// by every workspace of the app, so each one keeps to a fair share. No bought posts.
	LinkedInPostsPerPeriod  int64 `json:"linkedin_posts_per_period"`
	LinkedInVideosPerPeriod int64 `json:"linkedin_videos_per_period"`
	// AIMonthlyCents: what the workspace may spend on AI (pictures, videos, the assistant) per calendar month, in
	// US dollar cents as estimated from the providers' list prices; shared by all members and AI tools.
	AIMonthlyCents int64 `json:"ai_monthly_cents"`
}

type Plan struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// PriceMonth: per user (seat), billed monthly, in whole units of Currency. PriceYear: per user, billed
	// yearly, twelve whole months at 20 % off or a little more (rounded down): €12, €23, €47, €79 a month.
	// Every member of the workspace is a seat, whatever the role.
	PriceMonth int    `json:"price_month"`
	PriceYear  int    `json:"price_year"`
	Currency   string `json:"currency"`
	// Unavailable: the intervals (month, year) whose Stripe price isn't sold in Currency; checkout answers 409.
	Unavailable []string `json:"unavailable,omitempty"`
	Highlight   bool     `json:"highlight"`
	// Hidden plans can be given by the operator (`server set-plan`) but are not offered or listed.
	Hidden   bool       `json:"-"`
	Limits   PlanLimits `json:"limits"`
	Features []string   `json:"features"`
	// Entitlements: the Stripe features the workspace's subscription grants (lookup keys); a workspace's plan only.
	Entitlements []string `json:"entitlements,omitempty"`
	// BaseLimits: the plan's own limits when entitlements changed Limits; LimitBonuses: what each one added.
	BaseLimits   *PlanLimits  `json:"base_limits,omitempty"`
	LimitBonuses []LimitBonus `json:"limit_bonuses,omitempty"`
}

const gb = 1 << 30

// Currency: what every price is in (ISO 4217, lower case as Stripe has it). The Stripe prices must match;
// a price in another currency isn't shown (the built-in amount is).
const Currency = "eur"

// Billing intervals a plan is sold in.
const (
	IntervalMonth = "month"
	IntervalYear  = "year"
)

// yearly: twelve months at 20 % off, each rounded down to a whole euro (€29 -> €23 a month, €276 a year).
func yearly(month int) int { return month * 80 / 100 * 12 }

// Plans are the cloud packages, cheapest first: names and prices. Their limits (and the feature list made from
// them) are in the database, editable in the admin panel (limits.go). Every new workspace gets a
// TrialDays trial of TrialPlan (Starter); afterwards it is read-only until a plan is paid for (billing
// checkout) or the operator sets one (`server set-plan <workspace> <plan>`). There is no free plan.
var Plans = []Plan{
	{ID: "starter", Name: "Starter", PriceMonth: 15, PriceYear: yearly(15), Currency: Currency},
	{ID: "plus", Name: "Plus", PriceMonth: 29, PriceYear: yearly(29), Currency: Currency, Highlight: true},
	{ID: "pro", Name: "Pro", PriceMonth: 59, PriceYear: yearly(59), Currency: Currency},
	{ID: "business", Name: "Business", PriceMonth: 99, PriceYear: yearly(99), Currency: Currency},
}

// TrialDays: the Starter trial. With billing on it is Stripe's: Starter's checkout starts a 7-day trial with a
// card required, and a new workspace has no plan (read-only) until its owner starts one. Without billing (a
// cloud server without Stripe: self-hosting, tests) a new workspace gets trialPlan() for this long, no card.
const TrialDays = 7

// TrialPlan: only Starter has a free trial; Plus, Pro and Business are paid from the first day.
const TrialPlan = "starter"

// newWorkspacePlan: the plan and its end for a new cloud workspace. With billing: Starter ending now, so the
// workspace is read-only until a subscription (Stripe's card-required trial, or a paid plan) starts; without
// billing: the server-side trial of trialPlan().
func (s *Service) newWorkspacePlan() (string, string) {
	if s.BillingEnabled() {
		return TrialPlan, s.now()
	}
	return s.trialPlan(), formatTime(s.Now().Add(TrialDays * 24 * time.Hour))
}

// trialPlan is the plan a new workspace's trial gives without billing: TrialPlan unless the server sets
// TRIAL_PLAN (test and demo servers).
func (s *Service) trialPlan() string {
	if p, ok := PlanByID(s.Cfg.TrialPlan); ok {
		return p.ID
	}
	return TrialPlan
}

// OfferedPlans: the plans people can pick (GET /plans, the plan picker, MCP).
func OfferedPlans() []Plan {
	out := make([]Plan, 0, len(Plans))
	for _, p := range Plans {
		if !p.Hidden {
			out = append(out, p)
		}
	}
	return out
}

// UnlockedPlan applies to local installs: everything is unlimited.
// UnlockedPlan is the plan of a local install, the Community Edition (staqly serve, the image).
var UnlockedPlan = Plan{ID: "unlocked", Name: "Community Edition",
	Limits: PlanLimits{PostsPerMonth: Unlimited, Channels: Unlimited, Alerts: Unlimited, Webhooks: Unlimited, Keys: Unlimited,
		StorageBytes: Unlimited, MaxUploadBytes: Unlimited, DataExport: true, XPostsPerPeriod: Unlimited,
		LinkedInPostsPerPeriod: Unlimited, LinkedInVideosPerPeriod: Unlimited, AIMonthlyCents: Unlimited},
	Features: []string{"Self-hosted", "No plan limits"}}

func PlanByID(id string) (Plan, bool) {
	for _, p := range Plans {
		if p.ID == id {
			return p, true
		}
	}
	return Plan{}, false
}

// ShownPlanID is the plan id to show for a workspace's stored plan: in local mode every workspace is on the
// Community Edition (unlocked), whatever the row says (a local workspace's row keeps the column's default).
func (s *Service) ShownPlanID(stored string) string {
	if s.Cfg.Mode == ModeLocal {
		return UnlockedPlan.ID
	}
	return stored
}

// planFor returns the effective plan of a workspace.
func (s *Service) planFor(ctx context.Context, q *db.Queries, workspaceID string) (Plan, error) {
	p, _, _, err := s.planState(ctx, q, workspaceID)
	return p, err
}

// planState returns the plan, when it ends ("" = no end) and whether the
// workspace is suspended: a paid plan whose trial or paid period ended.
func (s *Service) planState(ctx context.Context, q *db.Queries, workspaceID string) (Plan, string, bool, error) {
	if s.Cfg.Mode == ModeLocal {
		return UnlockedPlan, "", false, nil
	}
	row, err := q.GetWorkspacePlan(ctx, workspaceID)
	if err != nil {
		return Plan{}, "", false, err
	}
	p, ok := PlanByID(row.Plan)
	suspended := false
	if !ok {
		// An unknown plan id (e.g. the retired free plan): the cheapest plan, read-only, never unlimited.
		p, suspended = Plans[0], true
	}
	if p.Limits, err = s.planLimits(ctx, q, p.ID, workspaceID); err != nil {
		return Plan{}, "", false, err
	}
	p.Features = planFeatures(p.Limits)
	if suspended {
		return p, row.PlanExpiresAt.String, true, nil
	}
	expires := row.PlanExpiresAt.String
	// The plan as its subscription's entitlements leave it: every limit check reads this one. Without billing
	// (Stripe off) nothing grants features, so stored ones from before don't count.
	if s.BillingEnabled() {
		p = ApplyEntitlements(p, parseEntitlements(row.Entitlements))
	}
	return p, expires, p.PriceMonth > 0 && expires != "" && expires <= s.now(), nil
}

// ErrSuspended: a suspended workspace is read-only (reading and exporting
// still work) until a plan is paid for.
var ErrSuspended = &Error{Code: "plan_expired", Status: 402,
	Message: "The trial or subscription has ended, so this workspace is read-only. Choose a plan in Settings → Plan & usage to continue."}

// suspended: the workspace is read-only (CheckWritable), for work that runs in the background: publishing,
// schedules and repeats stop with it, as they do over the API. An error reading the plan counts as not
// suspended (the work goes on; the request path still checks).
func (s *Service) suspended(ctx context.Context, workspaceID string) bool {
	return s.publishBlocked(ctx, workspaceID) != nil
}

// publishBlocked: why the workspace publishes nothing now: ErrSuspended (read-only), errTrialReview (its trial is
// paused for review: drafts stay editable, publishing waits), nil otherwise; an error reading the state counts as
// nil, as in suspended.
func (s *Service) publishBlocked(ctx context.Context, workspaceID string) error {
	if errors.Is(s.CheckWritable(ctx, workspaceID), ErrSuspended) {
		return ErrSuspended
	}
	if errors.Is(s.checkTrialReview(ctx, workspaceID), errTrialReview) {
		return errTrialReview
	}
	return nil
}

// CheckWritable returns ErrSuspended when the workspace may not change.
func (s *Service) CheckWritable(ctx context.Context, workspaceID string) error {
	if workspaceID == "" {
		return nil
	}
	_, _, suspended, err := s.planState(ctx, s.Q, workspaceID)
	if err != nil {
		return err
	}
	if suspended {
		return ErrSuspended
	}
	return nil
}

func (s *Service) period() string { return s.Now().UTC().Format("2006-01") }

func limitErr(plan Plan, limit string, max, used int64) *Error {
	return &Error{Code: "plan_limit_exceeded", Status: 402,
		Message: fmt.Sprintf("The %s plan allows %s; upgrade the workspace plan to continue.", plan.Name, describeLimit(limit, max)),
		Details: map[string]any{"limit": limit, "max": max, "used": used, "plan": plan.ID}}
}

// MaxUploadMB: the largest file any workspace may upload, MAX_UPLOAD_MB's default and ceiling. With its multipart
// wrapping it fits through the dashboard's proxy (web.MaxProxyBodyBytes, 95 MB, below a Cloudflare proxy's 100 MB),
// so every upload, replace and project save goes the same way.
const MaxUploadMB = 90

// uploadMax: the workspace's plan and the largest file it may upload, the smaller of the plan's limit and
// MAX_UPLOAD_MB.
func (s *Service) uploadMax(ctx context.Context, q *db.Queries, workspaceID string) (Plan, int64, error) {
	plan, err := s.planFor(ctx, q, workspaceID)
	if err != nil {
		return Plan{}, 0, err
	}
	maxBytes := s.Cfg.MaxUploadBytes
	if l := plan.Limits.MaxUploadBytes; l != Unlimited && l < maxBytes {
		maxBytes = l
	}
	return plan, maxBytes, nil
}

// multipartSlack: what a multipart body may carry besides its file (boundaries, headers, small fields).
const multipartSlack = 1 << 20

// CheckUploadSize refuses a body whose declared length (Content-Length, -1 when unknown) can't hold a file the
// workspace may upload, before any of it is read. The file's own size is checked again as it streams in.
func (s *Service) CheckUploadSize(ctx context.Context, p Principal, declared int64) error {
	plan, maxBytes, err := s.uploadMax(ctx, s.Q, p.WorkspaceID)
	if err != nil || declared <= maxBytes+multipartSlack {
		return err
	}
	return s.uploadTooLarge(ctx, s.Q, plan, maxBytes, declared)
}

// uploadTooLarge: the 413 for a file over maxBytes. When the plan sets that limit it says so and names the next
// plan that takes bigger files (plan_limit_exceeded: the dashboard offers its plans); otherwise only the size.
func (s *Service) uploadTooLarge(ctx context.Context, q *db.Queries, plan Plan, maxBytes, n int64) *Error {
	if plan.Limits.MaxUploadBytes != maxBytes {
		return &Error{Code: "too_large", Status: 413, Message: fmt.Sprintf("Files can be up to %s.", sizeText(maxBytes)),
			Details: map[string]any{"limit": LimitMaxUpload, "max": maxBytes}}
	}
	msg := fmt.Sprintf("The %s plan takes files up to %s", plan.Name, sizeText(maxBytes))
	details := map[string]any{"limit": LimitMaxUpload, "max": maxBytes, "used": n, "plan": plan.ID}
	if next, nextMax, ok := s.biggerUploadPlan(ctx, q, plan.ID, maxBytes); ok {
		msg += fmt.Sprintf("; %s takes files up to %s", next.Name, sizeText(nextMax))
		details["upgrade_plan"], details["upgrade_max"] = next.ID, nextMax
	}
	return &Error{Code: "plan_limit_exceeded", Status: 413, Message: msg + ".", Details: details}
}

// biggerUploadPlan: the first offered plan after current whose files may be larger than than.
func (s *Service) biggerUploadPlan(ctx context.Context, q *db.Queries, current string, than int64) (Plan, int64, bool) {
	i := slices.IndexFunc(Plans, func(p Plan) bool { return p.ID == current })
	for _, p := range Plans[i+1:] {
		if p.Hidden {
			continue
		}
		l, err := s.planLimits(ctx, q, p.ID, "")
		if err != nil {
			return Plan{}, 0, false
		}
		m := s.Cfg.MaxUploadBytes
		if l.MaxUploadBytes != Unlimited && l.MaxUploadBytes < m {
			m = l.MaxUploadBytes
		}
		if m > than {
			return p, m, true
		}
	}
	return Plan{}, 0, false
}

func describeLimit(limit string, max int64) string {
	switch limit {
	case LimitPostsPerMonth:
		return fmt.Sprintf("%d posts per month", max)
	case "x_statistics_reads":
		return fmt.Sprintf("%d X statistics refreshes per month", max)
	case LimitChannels:
		return fmt.Sprintf("%d channels", max)
	case LimitAlerts:
		return fmt.Sprintf("%d alerts", max)
	case LimitStorage:
		if max < gb/10 { // "0.0 GB" for a limit in megabytes
			return sizeText(max) + " of storage"
		}
		return fmt.Sprintf("%.1f GB of storage", float64(max)/gb)
	case LimitMaxUpload:
		return fmt.Sprintf("files up to %d MB", max>>20)
	}
	return fmt.Sprintf("%d %s", max, limit)
}

// requireDataExport: full exports (workspace backups with media files, event exports) are a paid feature;
// local installs have them. Starter still gets a data-only workspace export (RequestWorkspaceExport).
func (s *Service) requireDataExport(ctx context.Context, workspaceID string) error {
	plan, _, _, err := s.planState(ctx, s.Q, workspaceID)
	if err != nil {
		return err
	}
	if !plan.Limits.DataExport {
		return &Error{Code: "plan_limit_exceeded", Status: 402,
			Message: fmt.Sprintf("The %s plan has no activity log export or backups; upgrade the workspace plan to export them. The workspace export (data without files) works on every plan.", plan.Name),
			Details: map[string]any{"limit": LimitDataExport, "plan": plan.ID}}
	}
	return nil
}

// checkCount fails when adding one more would exceed max.
func checkCount(plan Plan, limit string, max, used int64) error {
	if max != Unlimited && used >= max {
		return limitErr(plan, limit, max, used)
	}
	return nil
}

// planOverage: a count limit the workspace is over on another plan.
type planOverage struct {
	Limit string `json:"limit"`
	Used  int64  `json:"used"`
	Max   int64  `json:"max"`
}

// planFits refuses a plan switch to a plan the workspace has more on than it allows (channels, alerts, webhooks,
// API keys, storage), measured against that plan's limits with the workspace's own values and its add-ons, which
// stay. Monthly allowances don't block: they start again each month.
func (s *Service) planFits(ctx context.Context, q *db.Queries, workspaceID string, target Plan) error {
	row, err := q.GetWorkspacePlan(ctx, workspaceID)
	if err != nil {
		return err
	}
	if target.Limits, err = s.planLimits(ctx, q, target.ID, workspaceID); err != nil {
		return err
	}
	l := ApplyEntitlements(target, parseEntitlements(row.Entitlements)).Limits
	channels, err := q.CountChannels(ctx, workspaceID)
	if err != nil {
		return err
	}
	alerts, err := q.CountNotifyChannels(ctx, workspaceID)
	if err != nil {
		return err
	}
	hooks, err := q.CountWebhooks(ctx, workspaceID)
	if err != nil {
		return err
	}
	keys, err := q.CountActiveAPIKeys(ctx, db.CountActiveAPIKeysParams{WorkspaceID: workspaceID, Now: nullStr(s.now())})
	if err != nil {
		return err
	}
	storage, err := q.StorageUsed(ctx, workspaceID)
	if err != nil {
		return err
	}
	var over []planOverage
	var msgs []string
	for _, c := range []planOverage{{LimitChannels, channels, l.Channels}, {LimitAlerts, alerts, l.Alerts},
		{LimitWebhooks, hooks, l.Webhooks}, {LimitAPIKeys, keys, l.Keys}, {LimitStorage, storage, l.StorageBytes}} {
		if c.Max != Unlimited && c.Used > c.Max {
			over = append(over, c)
			msgs = append(msgs, overageText(target.Name, c))
		}
	}
	if len(over) == 0 {
		return nil
	}
	return &Error{Code: "plan_limits_exceeded", Status: 409, Message: strings.Join(msgs, " "),
		Details: map[string]any{"plan": target.ID, "overages": over}}
}

// overageText: "Plus allows 10 channels; this workspace has 14. Remove 4 channels first."
func overageText(plan string, o planOverage) string {
	if o.Limit == LimitStorage {
		return fmt.Sprintf("%s allows %s of storage; this workspace uses %s. Free up %s first.",
			plan, bytesText(o.Max), bytesText(o.Used), bytesText(o.Used-o.Max))
	}
	w := map[string][2]string{LimitChannels: {"channel", "Remove"}, LimitAlerts: {"alert", "Remove"},
		LimitWebhooks: {"webhook", "Remove"}, LimitAPIKeys: {"API key", "Revoke"}}[o.Limit]
	noun, verb := w[0], w[1]
	n := func(v int64) string {
		if v == 1 {
			return "1 " + noun
		}
		return fmt.Sprintf("%d %ss", v, noun)
	}
	return fmt.Sprintf("%s allows %s; this workspace has %d. %s %s first.", plan, n(o.Max), o.Used, verb, n(o.Used-o.Max))
}

// bytesText: a size in GB with one decimal, or in MB below a tenth of a GB.
func bytesText(b int64) string {
	if b < gb/10 {
		return fmt.Sprintf("%d MB", max(b>>20, 1))
	}
	return fmt.Sprintf("%.1f GB", float64(b)/gb)
}

// usePostQuota counts one created post against this month's quota, inside the
// caller's transaction (so a rolled-back create does not consume quota).
func (s *Service) usePostQuota(ctx context.Context, q *db.Queries, workspaceID string) error {
	return s.useMonthlyQuota(ctx, q, workspaceID, LimitPostsPerMonth, func(l PlanLimits) int64 { return l.PostsPerMonth })
}

// useChannelQuota checks the connected-channels limit before one more is connected.
func (s *Service) useChannelQuota(ctx context.Context, q *db.Queries, workspaceID string) error {
	plan, err := s.planFor(ctx, q, workspaceID)
	if err != nil {
		return err
	}
	n, err := q.CountChannels(ctx, workspaceID)
	if err != nil {
		return err
	}
	return checkCount(plan, LimitChannels, plan.Limits.Channels, n)
}

// seatsUsed: the seats billed, one per member (open invitations are billed once accepted).
func (s *Service) seatsUsed(ctx context.Context, q *db.Queries, workspaceID string) (int64, error) {
	return q.CountMembers(ctx, workspaceID)
}

// useScheduleQuota: schedules are unlimited on every plan; the hook stays so a limit is one line away.
func (s *Service) useScheduleQuota(context.Context, *db.Queries, string) error { return nil }

func (s *Service) useMonthlyQuota(ctx context.Context, q *db.Queries, workspaceID, metric string, max func(PlanLimits) int64) error {
	plan, err := s.planFor(ctx, q, workspaceID)
	if err != nil {
		return err
	}
	period := s.period()
	if limit := max(plan.Limits); limit != Unlimited {
		used, err := q.GetUsage(ctx, db.GetUsageParams{WorkspaceID: workspaceID, Period: period, Metric: metric})
		if err != nil && !isNoRows(err) {
			return err
		}
		if used >= limit {
			return limitErr(plan, metric, limit, used)
		}
	}
	_, err = q.IncrementUsage(ctx, db.IncrementUsageParams{WorkspaceID: workspaceID, Period: period, Metric: metric})
	return err
}

// isDecision: the status records a decision.
type Usage struct {
	Plan   Plan             `json:"plan"`
	Period string           `json:"period"`
	Usage  map[string]int64 `json:"usage"`
	// PlanExpiresAt: end of the trial or paid period (null = no end).
	PlanExpiresAt *string `json:"plan_expires_at"`
	// TrialEndsAt: when the free trial ends (null = not in one). Stripe's trial_end for a Stripe trial, whose
	// PlanExpiresAt adds the payment grace; the end of the server-side trial without billing.
	TrialEndsAt *string `json:"trial_ends_at"`
	// TrialDiscount: the promotion code's terms a trialing subscription not set to cancel carries (null otherwise),
	// so every member learns what the trial turns into, not only those who may read the billing details.
	TrialDiscount *SubscriptionDiscount `json:"trial_discount"`
	// Suspended: the period ended unpaid; the workspace is read-only.
	Suspended bool `json:"suspended"`
	// ItemsByStatus: items created this period, by their current status.
	PostsByStatus map[string]int64 `json:"posts_by_status"`
	// Deliveries: webhook deliveries waiting (queued, retrying) or given up (failed).
	Deliveries db.WebhookDeliveryBacklogRow `json:"webhook_deliveries"`
}

func (s *Service) GetUsage(ctx context.Context, p Principal) (Usage, error) {
	if p.WorkspaceID == "" {
		return Usage{}, ErrUnauthorized
	}
	plan, expires, suspended, err := s.planState(ctx, s.Q, p.WorkspaceID)
	if err != nil {
		return Usage{}, err
	}
	var expiresAt, trialEnds *string
	var trialDiscount *SubscriptionDiscount
	if expires != "" {
		expiresAt = &expires
	}
	if s.Cfg.Mode != ModeLocal {
		w, err := s.Q.GetWorkspaceBilling(ctx, p.WorkspaceID)
		if err != nil {
			return Usage{}, err
		}
		trialEnds = s.trialEndsAt(w)
		// Stripe out of reach costs the trial card its discount, not the usage.
		if trialDiscount, err = s.trialDiscount(ctx, w); err != nil {
			s.Log.Warn("trial discount not read", "workspace_id", p.WorkspaceID, "err", err)
		}
	}
	period := s.period()
	posts, err := s.Q.GetUsage(ctx, db.GetUsageParams{WorkspaceID: p.WorkspaceID, Period: period, Metric: LimitPostsPerMonth})
	if err != nil && !isNoRows(err) {
		return Usage{}, err
	}
	hooks, err := s.Q.CountWebhooks(ctx, p.WorkspaceID)
	if err != nil {
		return Usage{}, err
	}
	keys, err := s.Q.CountActiveAPIKeys(ctx, db.CountActiveAPIKeysParams{WorkspaceID: p.WorkspaceID, Now: nullStr(s.now())})
	if err != nil {
		return Usage{}, err
	}
	storage, err := s.Q.StorageUsed(ctx, p.WorkspaceID)
	if err != nil {
		return Usage{}, err
	}
	channels, err := s.Q.CountChannels(ctx, p.WorkspaceID)
	if err != nil {
		return Usage{}, err
	}
	alerts, err := s.Q.CountNotifyChannels(ctx, p.WorkspaceID)
	if err != nil {
		return Usage{}, err
	}
	seats, err := s.seatsUsed(ctx, s.Q, p.WorkspaceID)
	if err != nil {
		return Usage{}, err
	}
	xPosts, err := s.Q.SumUnitsUsage(ctx, db.SumUnitsUsageParams{WorkspaceID: p.WorkspaceID, Provider: ProviderX, Period: period})
	if err != nil {
		return Usage{}, err
	}
	liPosts, err := s.Q.SumUnitsUsage(ctx, db.SumUnitsUsageParams{WorkspaceID: p.WorkspaceID, Provider: MeterLinkedIn, Period: period})
	if err != nil {
		return Usage{}, err
	}
	liVideos, err := s.Q.SumUnitsUsage(ctx, db.SumUnitsUsageParams{WorkspaceID: p.WorkspaceID, Provider: MeterLinkedInVideo, Period: period})
	if err != nil {
		return Usage{}, err
	}
	rows, err := s.Q.PostStatusCountsSince(ctx, db.PostStatusCountsSinceParams{WorkspaceID: p.WorkspaceID, CreatedAt: period})
	if err != nil {
		return Usage{}, err
	}
	byStatus := map[string]int64{}
	for _, r := range rows {
		byStatus[r.Status] = r.N
	}
	deliveries, err := s.Q.WebhookDeliveryBacklog(ctx, p.WorkspaceID)
	if err != nil {
		return Usage{}, err
	}
	return Usage{Plan: s.withLivePrices(ctx, plan, s.workspaceCurrency(ctx, p.WorkspaceID, "")), Period: period, PlanExpiresAt: expiresAt, TrialEndsAt: trialEnds, TrialDiscount: trialDiscount,
		Suspended: suspended, PostsByStatus: byStatus, Deliveries: deliveries, Usage: map[string]int64{
			LimitPostsPerMonth: posts, LimitChannels: channels, UsageSeats: seats, LimitXPosts: xPosts,
			LimitLinkedInPosts: liPosts, LimitLinkedInVideos: liVideos, LimitAlerts: alerts, LimitWebhooks: hooks, LimitAPIKeys: keys, LimitStorage: storage}}, nil
}

// changePlan sets a workspace's plan (expires "" = no end date, which also
// ends a trial or a suspension) and records workspace.plan_changed.
func (s *Service) changePlan(ctx context.Context, q *db.Queries, actor Principal, planID, expires, reason string) error {
	cur, err := q.GetWorkspacePlan(ctx, actor.WorkspaceID)
	if isNoRows(err) {
		return notFound("workspace")
	}
	if err != nil {
		return err
	}
	// Stripe tells the same state more than once (the checkout and the subscription's events): no change, no event.
	// The reason counts too: unpaid and paused leave the same plan and date but are different changes.
	if cur.Plan == planID && cur.PlanExpiresAt.String == expires {
		var last struct{ Reason string }
		if data, err := q.LastPlanChange(ctx, actor.WorkspaceID); err == nil && json.Unmarshal([]byte(data), &last) == nil &&
			last.Reason == reason {
			return nil
		}
	}
	if _, err := q.SetWorkspacePlan(ctx, db.SetWorkspacePlanParams{Plan: planID, PlanExpiresAt: nullStr(expires),
		UpdatedAt: s.now(), ID: actor.WorkspaceID}); err != nil {
		return err
	}
	var exp any
	if expires != "" {
		exp = expires
	}
	_, err = s.emit(ctx, q, actor, "workspace.plan_changed", "", "", map[string]any{"from": cur.Plan, "to": planID,
		"expires_at": exp, "reason": reason})
	return err
}

// SetPlan is the operator's switch (server CLI `set-plan`): until "" applies
// the plan with no end date; a date (RFC 3339 or YYYY-MM-DD) comps it until
// then, after which the workspace is suspended like an unpaid one.
func (s *Service) SetPlan(ctx context.Context, workspaceID, planID, until string) error {
	if _, ok := PlanByID(planID); !ok || planID == UnlockedPlan.ID {
		return fmt.Errorf("unknown plan %q (use starter, plus, pro or business)", planID)
	}
	exp := ""
	if until != "" {
		v, err := ParseTimeFilter("until", until)
		if err != nil {
			return fmt.Errorf("--until must be RFC 3339 or YYYY-MM-DD")
		}
		exp = v.(string)
	}
	err := s.tx(ctx, func(q *db.Queries) error {
		return s.setOperatorPlan(ctx, q, workspaceID, planID, exp)
	})
	if isNotFound(err) {
		return fmt.Errorf("workspace %s not found", workspaceID)
	}
	return err
}

func (s *Service) setOperatorPlan(ctx context.Context, q *db.Queries, workspaceID, planID, exp string) error {
	reason := "operator"
	if exp != "" {
		reason = "operator_comp"
	}
	actor := Principal{WorkspaceID: workspaceID, Kind: PrincipalSystem, ID: "operator", Name: "Operator"}
	if err := s.changePlan(ctx, q, actor, planID, exp, reason); err != nil || exp == "" || !s.BillingEnabled() {
		return err
	}
	// At the end date Stripe's subscription is the plan again (applySubscription): read it then, not up to
	// ten minutes later with the reconcile round, during which a paying workspace would be read-only.
	end, err := time.Parse(timeFormat, exp)
	if err != nil {
		return err
	}
	return s.enqueue(ctx, q, workspaceID, "sync_billing", "sync_billing:"+workspaceID, jobPayload{}, end, 0)
}

// Stats is the operator's overview of an instance (server CLI `stats`).
type Stats struct {
	Workspaces int64            `json:"workspaces"`
	ByPlan     map[string]int64 `json:"by_plan"`
	Trialing   int64            `json:"trialing"`  // a plan with an end date still ahead (trial or paid period)
	Suspended  int64            `json:"suspended"` // a plan whose end date passed
	Signups7d  int64            `json:"signups_7d"`
	Signups30d int64            `json:"signups_30d"`
	Period     string           `json:"period"`
	// Usage this month per metric: total and how many workspaces used it.
	Usage map[string]UsageTotal `json:"usage"`
}

type UsageTotal struct {
	Total      int64 `json:"total"`
	Workspaces int64 `json:"workspaces"`
}

func (s *Service) OperatorStats(ctx context.Context) (Stats, error) {
	st := Stats{ByPlan: map[string]int64{}, Usage: map[string]UsageTotal{}, Period: s.period()}
	rows, err := s.Q.ListWorkspaces(ctx)
	if err != nil {
		return st, err
	}
	now := s.Now()
	for _, w := range rows {
		st.Workspaces++
		st.ByPlan[s.ShownPlanID(w.Plan)]++
		if w.PlanExpiresAt.Valid {
			if t, err := time.Parse(timeFormat, w.PlanExpiresAt.String); err == nil && t.After(now) {
				st.Trialing++
			} else {
				st.Suspended++
			}
		}
		if t, err := time.Parse(timeFormat, w.CreatedAt); err == nil {
			if now.Sub(t) <= 7*24*time.Hour {
				st.Signups7d++
			}
			if now.Sub(t) <= 30*24*time.Hour {
				st.Signups30d++
			}
		}
	}
	totals, err := s.Q.UsageTotals(ctx, st.Period)
	for _, u := range totals {
		st.Usage[u.Metric] = UsageTotal{Total: u.Total, Workspaces: u.Workspaces}
	}
	return st, err
}
