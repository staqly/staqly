package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/staqly/staqly/apps/api/internal/db"
)

// BillingConfig: Stripe settings (cloud mode). Billing is on when SecretKey and WebhookSecret are set.
//
// Each plan and interval is one recurring Stripe price. The server finds it by its lookup key,
// staqly_<plan>_<interval> (e.g. staqly_plus_year), so creating the prices with those lookup keys is all the
// setup it needs; Prices overrides a lookup with a price id (STRIPE_PRICE_<PLAN>_<MONTHLY|YEARLY>).
type BillingConfig struct {
	SecretKey     string            // STRIPE_SECRET_KEY (sk_test_... or sk_live_...)
	WebhookSecret string            // STRIPE_WEBHOOK_SECRET (whsec_...; several comma-separated while two endpoints deliver)
	Prices        map[string]string // "<plan>_<interval>" -> price id, from STRIPE_PRICE_<PLAN>_<MONTHLY|YEARLY>
	// ManagedPayments (STRIPE_MANAGED_PAYMENTS): checkouts use Stripe Managed Payments, so Stripe (through Link)
	// is the merchant of record and handles tax, invoices to the customer, fraud and disputes. The account must
	// have it enabled in the Dashboard and the products need an eligible tax code (txcd_10103001, SaaS).
	ManagedPayments bool
	APIBase         string // tests only; default https://api.stripe.com
}

// managedCheckout turns a Checkout Session form into a Managed Payments one when that is on: Stripe then
// collects the name, address and tax, so the parameters for doing that ourselves are refused and go.
func (s *Service) managedCheckout(form url.Values) {
	if !s.Cfg.Billing.ManagedPayments {
		return
	}
	for _, k := range []string{"automatic_tax[enabled]", "tax_id_collection[enabled]", "tax_id_collection[required]", "customer_update[name]",
		"customer_update[address]", "invoice_creation[enabled]"} {
		form.Del(k)
	}
	form.Set("managed_payments[enabled]", "true")
}

// checkoutTax sets the tax parameters every Checkout Session sends (plans and X post packs alike): Stripe Tax
// works out the VAT part of the VAT-inclusive prices from the required billing address and the tax ID, both
// saved on the customer. Under Managed Payments Stripe does that itself and the parameters it refuses go.
// The business name is its own required field, apart from the tax ID: a business without a VAT number (a
// Swiss one under the registration threshold) still buys, named on the customer and the invoice, and the
// tax ID stays optional for those who have one. Both modes take name_collection (checked in test mode).
func (s *Service) checkoutTax(form url.Values) {
	form.Set("name_collection[business][enabled]", "true")
	form.Set("name_collection[business][optional]", "false")
	form.Set("tax_id_collection[enabled]", "true")
	form.Set("tax_id_collection[required]", "never")
	form.Set("customer_update[name]", "auto")
	form.Set("customer_update[address]", "auto")
	form.Set("automatic_tax[enabled]", "true")
	form.Set("billing_address_collection", "required")
	s.managedCheckout(form)
}

// PriceLookupKey is the Stripe lookup key of a plan's price in an interval (month or year).
func PriceLookupKey(plan, interval string) string { return "staqly_" + plan + "_" + interval }

// priceIDs caches lookup key (or pinned price id) -> the price's id and amount for 10 minutes (a price never
// changes its amount; a new amount is a new price that takes the key over).
var priceIDs = struct {
	sync.Mutex
	m map[string]priceCacheEntry
}{m: map[string]priceCacheEntry{}}

type priceCacheEntry struct {
	id       string
	cents    int64            // unit amount per seat, in cents of currency
	currency string           // e.g. eur
	options  map[string]int64 // currency -> unit amount in its cents (the price's currency_options); see in
	err      error            // a price Stripe doesn't have, or a failed lookup (kept a minute, so pages don't hammer Stripe)
	exp      time.Time
}

// priceCacheTTL: how long a looked-up price (id and amount) is reused.
const priceCacheTTL = 10 * time.Minute

// billingGrace keeps a paid plan active a little past the paid period, so a renewal
// paid a few hours late does not suspend the workspace in between.
const billingGrace = 3 * 24 * time.Hour

// stripeVersion: the Stripe API version every request names, so the account's default can't change the shapes read.
const stripeVersion = "2026-09-30.endive"

// stripeSignatureTolerance: maximum age of a webhook signature.
const stripeSignatureTolerance = 5 * time.Minute

func (s *Service) BillingEnabled() bool {
	b := s.Cfg.Billing
	return s.Cfg.Mode == ModeCloud && b.SecretKey != "" && b.WebhookSecret != ""
}

// checkoutPlan validates the plan and interval a checkout or a switch asks for.
func checkoutPlan(planID, interval string) (Plan, string, error) {
	if planID == "" {
		planID = "pro"
	}
	if interval == "" {
		interval = IntervalMonth
	}
	p, ok := PlanByID(planID)
	if !ok || p.Hidden {
		return Plan{}, "", invalid("plan", "unknown plan: use starter, plus, pro or business")
	}
	if interval != IntervalMonth && interval != IntervalYear {
		return Plan{}, "", invalid("interval", "use month or year")
	}
	return p, interval, nil
}

// priceID: the Stripe price of a plan in an interval, from STRIPE_PRICE_* or found by its lookup key.
func (s *Service) priceID(ctx context.Context, plan Plan, interval string) (string, error) {
	pr, err := s.livePrice(ctx, plan, interval)
	if pinned := s.Cfg.Billing.Prices[plan.ID+"_"+interval]; err != nil && pinned != "" {
		// Couldn't read the pinned price: try it anyway (a missing one falls back in unpinnedPrice).
		return pinned, nil
	}
	return pr.id, err
}

// livePrice: the Stripe price (id and per-seat amount) a plan is charged at in an interval, cached. A pinned
// STRIPE_PRICE_* id is read by id; otherwise the active price holding the lookup key.
func (s *Service) livePrice(ctx context.Context, plan Plan, interval string) (priceCacheEntry, error) {
	return s.lookupPrice(ctx, PriceLookupKey(plan.ID, interval), s.Cfg.Billing.Prices[plan.ID+"_"+interval],
		fmt.Sprintf("the %s plan billed %sly is not set up for payment on this instance", plan.Name, interval))
}

// lookupPrice: a Stripe price (id and unit amount) by lookup key, or a pinned id, cached; missing says what
// isn't set up.
func (s *Service) lookupPrice(ctx context.Context, key, pinned, missing string) (priceCacheEntry, error) {
	cacheKey := s.priceCacheKey(key, pinned)
	priceIDs.Lock()
	c, ok := priceIDs.m[cacheKey]
	priceIDs.Unlock()
	if ok && s.Now().Before(c.exp) {
		return c, c.err
	}
	remember := func(c priceCacheEntry) (priceCacheEntry, error) {
		// A request that was canceled or timed out says nothing about Stripe: the next caller asks again.
		if c.err != nil && ctx.Err() != nil {
			return c, c.err
		}
		priceIDs.Lock()
		priceIDs.m[cacheKey] = c
		priceIDs.Unlock()
		return c, c.err
	}
	type price struct {
		ID              string `json:"id"`
		Active          *bool  `json:"active"`
		UnitAmount      int64  `json:"unit_amount"`
		Currency        string `json:"currency"`
		CurrencyOptions map[string]struct {
			UnitAmount int64 `json:"unit_amount"`
		} `json:"currency_options"` // only when expanded
	}
	var found price
	if pinned != "" {
		if err := s.stripe(ctx, "GET", "/v1/prices/"+url.PathEscape(pinned)+"?expand[]=currency_options", nil, &found); err != nil {
			return remember(priceCacheEntry{err: err, exp: s.Now().Add(time.Minute)})
		}
		found.ID = pinned
		if found.Active != nil && !*found.Active {
			// Archived: Checkout refuses inactive prices, so the lookup key's active price stands in.
			s.logger(ctx).Warn("billing: STRIPE_PRICE_* names an archived price; used the lookup key instead (remove the setting)",
				"key", key, "price", pinned)
			pinned = ""
		}
	}
	if pinned == "" {
		var list struct {
			Data []price `json:"data"`
		}
		if err := s.stripe(ctx, "GET", "/v1/prices?active=true&limit=1&expand[]=data.currency_options&lookup_keys[]="+url.QueryEscape(key), nil, &list); err != nil {
			return remember(priceCacheEntry{err: err, exp: s.Now().Add(time.Minute)})
		}
		if len(list.Data) == 0 {
			return remember(priceCacheEntry{exp: s.Now().Add(time.Minute), err: &Error{Code: "not_available", Status: 409, Message: missing}})
		}
		found = list.Data[0]
	}
	options := map[string]int64{}
	for cur, o := range found.CurrencyOptions {
		options[cur] = o.UnitAmount
	}
	return remember(priceCacheEntry{id: found.ID, cents: found.UnitAmount, currency: found.Currency, options: options, exp: s.Now().Add(priceCacheTTL)})
}

// priceCacheKey: one Stripe account's price by lookup key (and pinned id) in priceIDs.
func (s *Service) priceCacheKey(key, pinned string) string {
	return s.Cfg.Billing.APIBase + "|" + s.Cfg.Billing.SecretKey + "|" + key + "|" + pinned
}

// forgetPrice drops what lookupPrice remembers for a lookup key: Stripe just refused the price it names.
func (s *Service) forgetPrice(key string) {
	priceIDs.Lock()
	delete(priceIDs.m, s.priceCacheKey(key, ""))
	priceIDs.Unlock()
}

// stripeParam: the request parameter Stripe refused in err ("" when err is no refusal by Stripe, or names none).
func stripeParam(err error) string {
	var e *Error
	if !errors.As(err, &e) || e.Code != "payment_provider_error" {
		return ""
	}
	param, _ := e.Details["provider_param"].(string)
	return param
}

// withLivePrices: a plan with the amounts Stripe actually charges (per seat, monthly and yearly) in a currency,
// so what people read is what they pay. The built-in amounts are the same number in every currency; Stripe's
// stand in when billing is on, from the price's own currency or its currency options. A price Stripe has but not
// in that currency, or doesn't have, can't be bought: its interval is listed in Unavailable. Without billing, or
// when Stripe can't be reached or a price is not in whole units, the plan keeps its built-in amounts (and the
// reason is logged).
func (s *Service) withLivePrices(ctx context.Context, p Plan, currency string) Plan {
	p.Currency = currency
	if !s.BillingEnabled() || p.Hidden {
		return p
	}
	if _, ok := PlanByID(p.ID); !ok {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, iv := range []string{IntervalMonth, IntervalYear} {
		pr, err := s.livePrice(ctx, p, iv)
		cents, sold := pr.in(currency)
		if (err == nil && !sold) || notAvailable(err) {
			p.Unavailable = append(p.Unavailable, iv)
			continue
		}
		if err != nil || cents <= 0 || cents%100 != 0 {
			s.logger(ctx).Warn("billing: showing the built-in price", "plan", p.ID, "interval", iv, "err", err, "cents", cents, "currency", currency)
			continue
		}
		if iv == IntervalMonth {
			p.PriceMonth = int(cents / 100)
		} else {
			p.PriceYear = int(cents / 100)
		}
	}
	return p
}

// notAvailable: err says a price isn't set up for payment (lookupPrice's 409).
func notAvailable(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == "not_available"
}

// errNotSoldIn: a price Stripe has, but not in the currency the workspace pays in.
func errNotSoldIn(what, currency string) *Error {
	return &Error{Code: "not_available", Status: 409, Message: fmt.Sprintf("%s is not sold in %s on this instance", what, strings.ToUpper(currency))}
}

// LivePlans: the offered plans with their charged amounts in a currency (see withLivePrices and PlansCurrency);
// GET /plans, MCP, the dashboard.
func (s *Service) LivePlans(ctx context.Context, currency string) ([]Plan, error) {
	out, err := s.withLimits(ctx, OfferedPlans())
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i] = s.withLivePrices(ctx, out[i], currency)
	}
	return out, nil
}

// stripePrice is the part of a Stripe price staqly reads to know which plan and interval was bought.
type stripePrice struct {
	UnitAmount int64             `json:"unit_amount"`
	Currency   string            `json:"currency"`
	ID         string            `json:"id"`
	LookupKey  string            `json:"lookup_key"`
	Metadata   map[string]string `json:"metadata"`
	Product    json.RawMessage   `json:"product"` // an id, or the product when expanded
	Recurring  struct {
		Interval string `json:"interval"`
	} `json:"recurring"`
}

// planOf maps a price back to its plan: the staqly_plan metadata, the lookup key, or a STRIPE_PRICE_* id.
func (s *Service) planOf(pr stripePrice) (string, bool) {
	if id := pr.Metadata["staqly_plan"]; id != "" {
		if p, ok := PlanByID(id); ok {
			return p.ID, true
		}
	}
	if rest, ok := strings.CutPrefix(pr.LookupKey, "staqly_"); ok {
		for _, iv := range []string{IntervalMonth, IntervalYear} {
			if id, ok := strings.CutSuffix(rest, "_"+iv); ok {
				if p, ok := PlanByID(id); ok {
					return p.ID, true
				}
			}
		}
	}
	for k, id := range s.Cfg.Billing.Prices {
		if id == pr.ID && pr.ID != "" {
			planID, _, _ := strings.Cut(k, "_")
			return planID, true
		}
	}
	return "", false
}

var errBillingOff = &Error{Code: "not_available", Status: 409, Message: "billing is not enabled on this instance"}

// Billing is the workspace's subscription as staqly knows it.
type Billing struct {
	Enabled bool   `json:"enabled"`
	Plan    string `json:"plan"`
	// SubscriptionStatus: Stripe's status (active, trialing, past_due,
	// canceled, unpaid, incomplete, ...); null when never subscribed.
	SubscriptionStatus *string `json:"subscription_status"`
	// PlanExpiresAt: end of the trial or paid period (null = no end).
	PlanExpiresAt *string `json:"plan_expires_at"`
	// TrialEndsAt: when the free trial ends (null = not in one); see trialEndsAt.
	TrialEndsAt *string `json:"trial_ends_at"`
	Suspended   bool    `json:"suspended"`
	HasCustomer bool    `json:"has_customer"`
	// Seats: the people billed, every workspace member whatever their role (open invitations are billed once
	// accepted). The subscription's quantity follows it.
	Seats int64 `json:"seats"`
	// Trial: whether choosing Starter now starts its 7-day trial: "available"; "used" (this workspace had a
	// subscription before); "card_used" (its card on file was used in an earlier free trial that wasn't paid for);
	// "other_workspace" (another workspace of the account is in its trial); "none" (billing is off, or the
	// workspace already pays).
	Trial string `json:"trial"`
	// TrialRevoked: "card" when the free trial was ended at once because the workspace's card was used in an
	// earlier unpaid trial (Stripe charged it then): while unpaid, and for two weeks after; null otherwise.
	TrialRevoked *string `json:"trial_revoked"`
	// TrialReview: "channels" while the free trial is paused because the workspace connected accounts an earlier
	// unpaid trial used: publishing and new channels wait until it pays (StartPaidPlan) or the operator clears it.
	TrialReview *string `json:"trial_review"`
	// EndedFor: "payment_failed" when the subscription ended (or is unpaid) because a payment failed, as Stripe
	// says (cancellation_details.reason); null otherwise, and once the workspace subscribes again.
	EndedFor *string `json:"ended_for"`
	// Disputed: a payment of the workspace is in a chargeback not closed yet (disputes.go); everything keeps working.
	Disputed bool `json:"disputed"`
}

// Trial availability (Billing.Trial).
const (
	TrialAvailable      = "available"
	TrialUsed           = "used"
	TrialOtherWorkspace = "other_workspace"
	TrialNone           = "none"
)

// trialOffer: Starter's 7-day Stripe trial (card required) goes to each workspace once (one that ever had a
// subscription doesn't get it again), and to one workspace per person at a time: a workspace whose owner already
// trials another one pays from the first day. Workspaces without people (local mode) have no others.
func (s *Service) trialOffer(ctx context.Context, q *db.Queries, w db.GetWorkspaceBillingRow) (string, error) {
	switch {
	case !s.BillingEnabled() || (w.SubscriptionStatus.Valid && liveSubscription(w.SubscriptionStatus.String)):
		return TrialNone, nil
	case w.StripeSubscriptionID.Valid && w.StripeSubscriptionID.String != "":
		return TrialUsed, nil
	}
	// A card on file that an unpaid trial used: no trial, said before Checkout opens.
	if used, err := s.cardUsed(ctx, q, w.ID); err != nil || used {
		return TrialCardUsed, err
	}
	n, err := q.CountOwnersOtherTrials(ctx, w.ID)
	if err != nil {
		return "", err
	}
	if n > 0 {
		return TrialOtherWorkspace, nil
	}
	return TrialAvailable, nil
}

// trialEndsAt: when the workspace's free trial ends, nil when it is in none. Stripe's trial (status trialing):
// Stripe's trial_end, which is the trial period's end; plan_expires_at carries billingGrace on top of it (see
// applySubscription), so counting down to plan_expires_at would promise 3 days too many. Without billing: the
// server-side trial (no subscription, an end still ahead), whose end is plan_expires_at itself.
func (s *Service) trialEndsAt(w db.GetWorkspaceBillingRow) *string {
	if s.Cfg.Mode == ModeLocal || !w.PlanExpiresAt.Valid || w.PlanExpiresAt.String == "" {
		return nil
	}
	if w.SubscriptionStatus.Valid {
		if w.SubscriptionStatus.String != "trialing" {
			return nil
		}
		t, err := time.Parse(timeFormat, w.PlanExpiresAt.String)
		if err != nil {
			return nil
		}
		v := formatTime(t.Add(-billingGrace))
		return &v
	}
	if s.BillingEnabled() || w.PlanExpiresAt.String <= s.now() {
		return nil
	}
	v := w.PlanExpiresAt.String
	return &v
}

func (s *Service) GetBilling(ctx context.Context, p Principal) (Billing, error) {
	if err := p.require(ScopeAdmin); err != nil {
		return Billing{}, err
	}
	w, err := s.Q.GetWorkspaceBilling(ctx, p.WorkspaceID)
	if err != nil {
		return Billing{}, err
	}
	_, _, suspended, err := s.planState(ctx, s.Q, p.WorkspaceID)
	if err != nil {
		return Billing{}, err
	}
	seats, err := s.seatCount(ctx, s.Q, p.WorkspaceID)
	if err != nil {
		return Billing{}, err
	}
	trial, err := s.trialOffer(ctx, s.Q, w)
	if err != nil {
		return Billing{}, err
	}
	b := Billing{Enabled: s.BillingEnabled(), Plan: w.Plan, Suspended: suspended, HasCustomer: w.StripeCustomerID.Valid, Seats: seats, Trial: trial}
	if w.SubscriptionStatus.Valid {
		b.SubscriptionStatus = &w.SubscriptionStatus.String
	}
	if w.PlanExpiresAt.Valid {
		b.PlanExpiresAt = &w.PlanExpiresAt.String
	}
	if w.SubscriptionEndedFor.Valid && w.SubscriptionEndedFor.String != "" {
		b.EndedFor = &w.SubscriptionEndedFor.String
	}
	b.TrialEndsAt = s.trialEndsAt(w)
	disputes, err := s.Q.CountOpenDisputes(ctx, p.WorkspaceID)
	if err != nil {
		return Billing{}, err
	}
	b.Disputed = disputes > 0
	if b.TrialRevoked, b.TrialReview, err = s.trialState(ctx, p.WorkspaceID); err != nil {
		return Billing{}, err
	}
	if s.Cfg.Mode == ModeLocal {
		b.Plan = UnlockedPlan.ID
	}
	return b, nil
}

// CheckoutSession starts a Stripe Checkout for a plan billed monthly or yearly and returns its URL. A workspace
// that already pays switches its subscription to that price instead (Stripe prorates the difference) and gets
// the billing page back.
// CheckoutOptions: where Stripe sends the person back (`welcome`: the dashboard's welcome steps) and a promotion
// code typed in staqly (a switch of a live subscription never opens Checkout, whose own code box needs none).
type CheckoutOptions struct {
	ReturnTo      string
	PromotionCode string
}

func (s *Service) CheckoutSession(ctx context.Context, p Principal, planID, interval string, opts ...CheckoutOptions) (string, error) {
	var opt CheckoutOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	if err := s.requireOwner(ctx, p); err != nil {
		return "", err
	}
	if !s.BillingEnabled() {
		return "", errBillingOff
	}
	if err := requirePerson(p); err != nil {
		return "", err
	}
	plan, interval, err := checkoutPlan(planID, interval)
	if err != nil {
		return "", err
	}
	// Serialize replacing an open checkout, including the first one created for a workspace.
	unlock, err := s.lockBilling(ctx, "checkout:"+p.WorkspaceID)
	if err != nil {
		return "", err
	}
	defer unlock()
	w, err := s.Q.GetWorkspaceBilling(ctx, p.WorkspaceID)
	if err != nil {
		return "", err
	}
	price, err := s.priceID(ctx, plan, interval)
	if err != nil {
		return "", err
	}
	// A price is sold only in the currencies it carries: never charged in another than the workspace's.
	currency := s.workspaceCurrency(ctx, w.ID, "")
	if pr, err := s.livePrice(ctx, plan, interval); err == nil {
		if _, ok := pr.in(currency); !ok {
			return "", errNotSoldIn(fmt.Sprintf("the %s plan billed %sly", plan.Name, interval), currency)
		}
	}
	promo := ""
	if code := strings.TrimSpace(opt.PromotionCode); code != "" {
		if err := s.noDiscount(ctx, w); err != nil {
			return "", err
		}
		promo, err = s.promotionCodeID(ctx, code, plan, price, currency)
		if found, ok := s.unpinnedPrice(ctx, plan, interval, err); ok { // a stale STRIPE_PRICE_* (as below)
			price = found
			promo, err = s.promotionCodeID(ctx, code, plan, price, currency)
		}
		if err != nil {
			return "", err
		}
	}
	if w.SubscriptionStatus.Valid && liveSubscription(w.SubscriptionStatus.String) && w.StripeSubscriptionID.Valid {
		// Another plan must hold what the workspace has; refused before Stripe is asked. The same plan (another
		// interval, a code) always may, even over limits an operator lowered since.
		if plan.ID != w.Plan {
			if err := s.planFits(ctx, s.Q, w.ID, plan); err != nil {
				return "", err
			}
		}
		err := s.switchSubscription(ctx, w.ID, w.StripeSubscriptionID.String, price, plan.ID, interval, promo)
		if found, ok := s.unpinnedPrice(ctx, plan, interval, err); ok {
			err = s.switchSubscription(ctx, w.ID, w.StripeSubscriptionID.String, found, plan.ID, interval, promo)
		}
		if err != nil {
			return "", err
		}
		return s.planPageURL() + "?checkout=switched", nil
	}
	customer, err := s.ensureCustomer(ctx, w)
	if err != nil {
		return "", err
	}
	if w.StripeCustomerID.Valid && w.StripeCustomerID.String != "" {
		if err := s.expireOpenCheckouts(ctx, customer, "subscription"); err != nil {
			s.logger(ctx).Warn("billing: older open checkouts not expired", "err", err)
		}
	}
	seats, err := s.seatCount(ctx, s.Q, w.ID)
	if err != nil {
		return "", err
	}
	back := s.planPageURL()
	success, cancel := back+"?checkout=success", back+"?checkout=canceled"
	if opt.ReturnTo == "welcome" { // started from the welcome steps: back to them
		welcome := strings.TrimRight(firstNonEmpty(s.Cfg.PublicDashboardURL, s.Cfg.PublicURL), "/") + "/welcome"
		success, cancel = welcome+"?step=done&checkout=success", welcome+"?step=plan"
	}
	var cs struct {
		URL string `json:"url"`
	}
	form := url.Values{
		"mode":                    {"subscription"},
		"customer":                {customer},
		"client_reference_id":     {w.ID},
		"line_items[0][price]":    {price},
		"line_items[0][quantity]": {strconv.FormatInt(seats, 10)}, // one seat per member
		"subscription_data[metadata][workspace_id]":    {w.ID},
		"subscription_data[metadata][staqly_plan]":     {plan.ID},
		"subscription_data[metadata][staqly_interval]": {interval},
		"success_url": {success},
		"cancel_url":  {cancel},
	}
	// Discount codes made in Stripe (Coupons, then a promotion code): the one typed in staqly, else Checkout's
	// own code box (Stripe takes one or the other).
	if promo != "" {
		form.Set("discounts[0][promotion_code]", promo)
	} else {
		form.Set("allow_promotion_codes", "true")
	}
	// Only Starter has a trial, Stripe's own: 7 days with a card required, cancelled if no card is on file when
	// it ends; trialOffer says who gets it (once per workspace, one at a time per account). Plus, Pro and
	// Business charge at once.
	trial, err := s.trialOffer(ctx, s.Q, w)
	if err != nil {
		return "", err
	}
	if plan.ID == TrialPlan && trial == TrialAvailable {
		form.Set("subscription_data[trial_period_days]", strconv.Itoa(TrialDays))
		form.Set("subscription_data[trial_settings][end_behavior][missing_payment_method]", "cancel")
	}
	form.Set("payment_method_collection", "always")
	form.Set("currency", currency)
	s.checkoutTax(form)
	err = s.stripe(ctx, "POST", "/v1/checkout/sessions", form, &cs)
	if found, ok := s.unpinnedPrice(ctx, plan, interval, err); ok {
		form.Set("line_items[0][price]", found)
		err = s.stripe(ctx, "POST", "/v1/checkout/sessions", form, &cs)
	}
	if err == nil {
		s.trackAs(nil, p, "checkout_started", "plan", plan.ID, "interval", interval, "trial", plan.ID == TrialPlan && trial == TrialAvailable)
	}
	return cs.URL, err
}

// unpinnedPrice: when Stripe doesn't know a price pinned with STRIPE_PRICE_* (archived, from another account
// or mode), the plan's price by its lookup key, to retry once with.
func (s *Service) unpinnedPrice(ctx context.Context, plan Plan, interval string, err error) (string, bool) {
	var e *Error
	if !errors.As(err, &e) || s.Cfg.Billing.Prices[plan.ID+"_"+interval] == "" {
		return "", false
	}
	// resource_missing: a price Stripe doesn't have; any other refusal of the price parameter: one it won't
	// take (archived since it was read and cached).
	if param, _ := e.Details["provider_param"].(string); e.Details["provider_code"] != "resource_missing" && !strings.HasSuffix(param, "[price]") {
		return "", false
	}
	pr, lerr := s.lookupPrice(ctx, PriceLookupKey(plan.ID, interval), "", "")
	if lerr != nil || pr.id == "" {
		return "", false
	}
	s.logger(ctx).Warn("billing: STRIPE_PRICE_* names a price Stripe doesn't have; used the lookup key instead (remove the setting)",
		"plan", plan.ID, "interval", interval, "price", pr.id)
	return pr.id, true
}

// customerDetails: who a workspace's Stripe customer is, so it can be found in Stripe: the person who pays, its first
// owner (their full name as the customer's name, the email they sign in with: Google or an email code, their user id
// in the metadata) and the workspace (its id, which unlike its name never changes, in the metadata and the
// description). The business name comes from Checkout, never from a workspace that may still be called "My
// workspace": sending it here would overwrite the one the customer typed on every later checkout.
func (s *Service) customerDetails(ctx context.Context, w db.GetWorkspaceBillingRow) url.Values {
	v := url.Values{
		"description":            {"staqly " + w.ID},
		"metadata[workspace_id]": {w.ID},
	}
	// The customer's contact: the workspace's first owner.
	if members, err := s.Q.ListMembers(ctx, w.ID); err == nil {
		for _, m := range members {
			if m.Role != RoleOwner {
				continue
			}
			v.Set("metadata[user_id]", m.UserID)
			if m.Email != "" {
				v.Set("email", m.Email)
			}
			if m.Name != "" && !strings.Contains(m.Name, "@") {
				v.Set("name", m.Name)
				v.Set("individual_name", m.Name)
			}
			break
		}
	}
	return v
}

// ensureCustomer: the workspace's Stripe customer, made on its first checkout and brought up to date (workspace,
// payer's name and email) on every later one.
func (s *Service) ensureCustomer(ctx context.Context, w db.GetWorkspaceBillingRow) (string, error) {
	details := s.customerDetails(ctx, w)
	if w.StripeCustomerID.Valid && w.StripeCustomerID.String != "" {
		// Best effort: a customer that can't be updated still checks out.
		if err := s.stripe(ctx, "POST", "/v1/customers/"+url.PathEscape(w.StripeCustomerID.String), details, nil); err != nil {
			s.logger(ctx).Warn("billing: customer details not updated", "err", err)
		}
		return w.StripeCustomerID.String, nil
	}
	var c struct {
		ID string `json:"id"`
	}
	// Concurrent first checkouts (a double click, two tabs) get the same customer back: Stripe answers a repeated
	// idempotency key (24 hours) with the first result. The key covers the parameters, as Stripe refuses a key
	// reused with others (a renamed workspace, another email).
	sum := sha256.Sum256([]byte(details.Encode()))
	key := "staqly-customer-" + w.ID + "-" + hex.EncodeToString(sum[:8])
	if err := s.stripeKeyed(ctx, "POST", "/v1/customers", details, &c, key); err != nil {
		return "", err
	}
	return c.ID, s.W.SetStripeCustomer(ctx, db.SetStripeCustomerParams{StripeCustomerID: nullStr(c.ID), UpdatedAt: s.now(), ID: w.ID})
}

// switchSubscription moves a live subscription to another price (plan or interval); Stripe prorates.
// The plan changes here when Stripe's subscription.updated event arrives.
// A change the customer pays for now is invoiced at once and waits for that payment (a pending update), like
// leaving the trial: a paying (active) subscription moving to a higher plan, and monthly to yearly on any plan
// (the year is due now: with billing_mode=flexible Stripe neither resets the billing cycle nor invoices an
// interval change by itself, so create_prorations would leave the year unbilled until the next invoice, a
// year away). Anything else (a lower or the same plan on the same interval or yearly to monthly) is invoiced at
// once too, without waiting: its credit is that invoice's negative total, which Stripe puts on the customer's
// balance right away, and the balance pays the next invoices, an upgrade's included. (Left as pending invoice
// items by create_prorations, a credit is skipped by the invoice of a pending update and waits for the renewal,
// up to a year away.)
// With a promotion code (its id), the code's discount replaces the subscription's; with the same price only the
// code is applied.
func (s *Service) switchSubscription(ctx context.Context, workspaceID, subscriptionID, price, planID, interval, promo string) error {
	var sub stripeSubscription
	if err := s.stripe(ctx, "GET", "/v1/subscriptions/"+url.PathEscape(subscriptionID), nil, &sub); err != nil {
		return err
	}
	i, ok := s.planItem(sub)
	if !ok {
		return &Error{Code: "conflict", Status: 409, Message: "the subscription has no item to change; use the billing portal"}
	}
	if sub.Items.Data[i].Price.ID == price {
		if promo == "" {
			return &Error{Code: "conflict", Status: 409, Message: "the workspace is already on this plan and interval"}
		}
		return s.stripe(ctx, "POST", "/v1/subscriptions/"+url.PathEscape(subscriptionID),
			url.Values{"discounts[0][promotion_code]": {promo}}, nil)
	}
	seats, err := s.seatCount(ctx, s.Q, workspaceID)
	if err != nil {
		return err
	}
	form := url.Values{
		"items[0][id]":              {sub.Items.Data[i].ID},
		"items[0][price]":           {price},
		"items[0][quantity]":        {strconv.FormatInt(seats, 10)},
		"proration_behavior":        {"always_invoice"},
		"metadata[staqly_plan]":     {planID},
		"metadata[staqly_interval]": {interval},
	}
	if promo != "" {
		form.Set("discounts[0][promotion_code]", promo)
	}
	// Every item of a subscription bills alike (AddAddon picks the add-on's price by the plan's interval): an
	// interval change takes the add-ons along, each to its price in the new interval.
	n := 1
	for _, it := range sub.Items.Data {
		addon := addonOf(it.Price)
		if addon == "" || it.Price.Recurring.Interval == "" || it.Price.Recurring.Interval == interval {
			continue
		}
		pr, err := s.lookupPrice(ctx, AddonLookupKey(addon, interval), "", fmt.Sprintf("an add-on of this workspace is not sold %sly on this instance; remove it before changing the interval", interval))
		if err != nil {
			return err
		}
		form.Set(fmt.Sprintf("items[%d][id]", n), it.ID)
		form.Set(fmt.Sprintf("items[%d][price]", n), pr.id)
		// Stripe resets the quantity to one when an item changes price.
		form.Set(fmt.Sprintf("items[%d][quantity]", n), strconv.FormatInt(max(it.Quantity, 1), 10))
		n++
	}
	// Leaving the trial for another plan: the trial ends now and the new plan is charged at once; the change
	// waits for that payment (a pending update), so a card that fails leaves the trial as it was. The trial plan's
	// other interval keeps the trial: nothing is due until it ends.
	cur, known := s.planOf(sub.Items.Data[i].Price)
	trial := sub.Status == "trialing" && !(known && cur == planID)
	toYear := interval == IntervalYear && sub.Items.Data[i].Price.Recurring.Interval == IntervalMonth
	payNow := sub.Status != "trialing" && (toYear || sub.Status == "active" && known && planRank(planID) > planRank(cur))
	keeps := "your current plan"
	if trial {
		form.Set("trial_end", "now")
		keeps = "the trial"
	}
	if trial || payNow {
		form.Set("payment_behavior", "pending_if_incomplete")
		form.Set("expand[]", "latest_invoice")
	}
	var out struct {
		PendingUpdate *stripePendingUpdate `json:"pending_update"`
		LatestInvoice json.RawMessage      `json:"latest_invoice"`
	}
	if err := s.stripe(ctx, "POST", "/v1/subscriptions/"+url.PathEscape(subscriptionID), form, &out); err != nil {
		return err
	}
	// Not paid: read why from the invoice and its payment (outside any transaction), so the dashboard can send
	// the person to the right Stripe page: the invoice page to confirm with the bank, or the billing portal.
	if (trial || payNow) && out.PendingUpdate != nil {
		return s.pendingPayment(ctx, *out.PendingUpdate, out.LatestInvoice, planID).error(keeps)
	}
	return nil
}

// planRank: a plan's place in Plans (cheapest first), -1 for one that isn't sold.
func planRank(id string) int {
	return slices.IndexFunc(Plans, func(p Plan) bool { return p.ID == id })
}

// stripeCoupon: what a promotion code's coupon takes off, and the products it is limited to (none: every plan).
type stripeCoupon struct {
	Valid            bool    `json:"valid"`
	PercentOff       float64 `json:"percent_off"`
	AmountOff        int64   `json:"amount_off"`
	Currency         string  `json:"currency"`
	Duration         string  `json:"duration"`
	DurationInMonths int64   `json:"duration_in_months"`
	// CurrencyOptions: an amount-off coupon's amounts in its other currencies (when expanded).
	CurrencyOptions map[string]struct {
		AmountOff int64 `json:"amount_off"`
	} `json:"currency_options"`
	AppliesTo *struct {
		Products []string `json:"products"`
	} `json:"applies_to"`
}

// promotion: the active promotion code `code` (trimmed and upper-cased, as codes are made): its id and its coupon
// (nil when Stripe sent none). Refused when expired, used up or its coupon is no longer valid.
func (s *Service) promotion(ctx context.Context, code string) (string, *stripeCoupon, error) {
	notValid := invalid("promotion_code", "this code isn't valid (or has been used up)")
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" || len(code) > 100 {
		return "", nil, invalid("promotion_code", "type the code, such as SPRING20")
	}
	var list struct {
		Data []struct {
			ID             string          `json:"id"`
			Code           string          `json:"code"`
			ExpiresAt      int64           `json:"expires_at"`
			MaxRedemptions int64           `json:"max_redemptions"`
			TimesRedeemed  int64           `json:"times_redeemed"`
			Coupon         json.RawMessage `json:"coupon"` // before API 2025-09: the coupon (an object)
			// From API 2025-09: promotion.coupon (an id).
			Promotion struct {
				Coupon string `json:"coupon"`
			} `json:"promotion"`
		} `json:"data"`
	}
	q := url.Values{"code": {code}, "active": {"true"}, "limit": {"1"}}
	if err := s.stripe(ctx, "GET", "/v1/promotion_codes?"+q.Encode(), nil, &list); err != nil {
		return "", nil, err
	}
	// Stripe lists active codes only, whatever their case; staqly takes only the code as it was made (SPRING20).
	// Expiry and redemptions are checked here too: Stripe may still list a code as active for a moment after either.
	if len(list.Data) == 0 || list.Data[0].Code != code {
		return "", nil, notValid
	}
	pc := list.Data[0]
	if (pc.ExpiresAt > 0 && pc.ExpiresAt <= s.Now().Unix()) || (pc.MaxRedemptions > 0 && pc.TimesRedeemed >= pc.MaxRedemptions) {
		return "", nil, notValid
	}
	couponID := pc.Promotion.Coupon
	if couponID == "" {
		var c struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(pc.Coupon, &c) == nil {
			couponID = c.ID
		}
	}
	if couponID == "" {
		return pc.ID, nil, nil
	}
	var coupon stripeCoupon
	if err := s.stripe(ctx, "GET", "/v1/coupons/"+url.PathEscape(couponID)+"?expand[]=applies_to&expand[]=currency_options", nil, &coupon); err != nil {
		return "", nil, err
	}
	if !coupon.Valid {
		return "", nil, notValid
	}
	return pc.ID, &coupon, nil
}

// amountIn: what an amount-off coupon takes off in a currency (cents; 0 for a percent-off coupon), and whether it
// can be used there at all: Stripe refuses an amount-off coupon on a payment in a currency it has no amount for.
func (c *stripeCoupon) amountIn(currency string) (int64, bool) {
	switch {
	case c == nil || c.AmountOff == 0:
		return 0, true
	case c.Currency == currency:
		return c.AmountOff, true
	}
	o, ok := c.CurrencyOptions[currency]
	return o.AmountOff, ok && o.AmountOff > 0
}

// errCouponCurrency: an amount-off code made for payments in other currencies than the workspace's.
func errCouponCurrency(c *stripeCoupon) *Error {
	return invalid("promotion_code", "this code is for payments in "+strings.ToUpper(c.Currency))
}

// couponFits: whether a coupon covers a plan's price (a coupon limited to products names the price's product).
func (s *Service) couponFits(ctx context.Context, coupon *stripeCoupon, price string) (bool, error) {
	if coupon == nil || coupon.AppliesTo == nil || len(coupon.AppliesTo.Products) == 0 {
		return true, nil
	}
	var pr struct {
		Product string `json:"product"`
	}
	if err := s.stripe(ctx, "GET", "/v1/prices/"+url.PathEscape(price), nil, &pr); err != nil {
		return false, err
	}
	return slices.Contains(coupon.AppliesTo.Products, pr.Product), nil
}

// promotionCodeID: the id of the active promotion code `code` (as typed), checked against the plan the person
// picked and the currency they pay in: a code limited to other plans, or an amount off in another currency, is
// refused here rather than by Stripe.
func (s *Service) promotionCodeID(ctx context.Context, code string, plan Plan, price, currency string) (string, error) {
	id, coupon, err := s.promotion(ctx, code)
	if err != nil {
		return "", err
	}
	if _, ok := coupon.amountIn(currency); !ok {
		return "", errCouponCurrency(coupon)
	}
	fits, err := s.couponFits(ctx, coupon, price)
	if err != nil {
		return "", err
	}
	if !fits {
		return "", invalid("promotion_code", fmt.Sprintf("this code doesn't apply to the %s plan", plan.Name))
	}
	return id, nil
}

// errDiscounted: one discount at a time. Stripe drops a discount from the subscription when it ends; until then
// neither another code nor the same one again is taken.
var errDiscounted = invalid("promotion_code", "this workspace already has a discount; another code can be added once it ends")

// noDiscount: errDiscounted while the workspace's live subscription has a discount.
func (s *Service) noDiscount(ctx context.Context, w db.GetWorkspaceBillingRow) error {
	if !w.SubscriptionStatus.Valid || !liveSubscription(w.SubscriptionStatus.String) || !w.StripeSubscriptionID.Valid {
		return nil
	}
	var sub stripeSubscription
	if err := s.stripe(ctx, "GET", "/v1/subscriptions/"+url.PathEscape(w.StripeSubscriptionID.String), nil, &sub); err != nil {
		return err
	}
	if len(sub.Discounts) > 0 {
		return errDiscounted
	}
	return nil
}

// PromotionCode: what a promotion code takes off and the plans it is good for, so the plan picker can check a
// code and show the discounted prices before anyone pays. Checkout checks it again for the plan chosen.
type PromotionCode struct {
	Code             string   `json:"code"`
	PercentOff       float64  `json:"percent_off,omitempty"`
	AmountOff        int64    `json:"amount_off,omitempty"` // in cents of currency
	Currency         string   `json:"currency,omitempty"`
	Duration         string   `json:"duration,omitempty"` // once, repeating (duration_in_months) or forever
	DurationInMonths int64    `json:"duration_in_months,omitempty"`
	Plans            []string `json:"plans"`
}

// CheckPromotionCode: a promotion code typed in staqly, with its discount and the offered plans it applies to
// (a plan is in when either of its prices fits); a code that fits no plan is refused.
func (s *Service) CheckPromotionCode(ctx context.Context, p Principal, code string) (PromotionCode, error) {
	if err := s.requireOwner(ctx, p); err != nil {
		return PromotionCode{}, err
	}
	if !s.BillingEnabled() {
		return PromotionCode{}, errBillingOff
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" || len(code) > 100 {
		return PromotionCode{}, invalid("promotion_code", "type the code, such as SPRING20")
	}
	w, err := s.Q.GetWorkspaceBilling(ctx, p.WorkspaceID)
	if err != nil {
		return PromotionCode{}, err
	}
	if err := s.noDiscount(ctx, w); err != nil {
		return PromotionCode{}, err
	}
	_, coupon, err := s.promotion(ctx, code)
	if err != nil {
		return PromotionCode{}, err
	}
	out := PromotionCode{Code: code, Plans: []string{}}
	if coupon != nil {
		// An amount off is told in the workspace's currency, the one its prices are shown and charged in.
		currency := s.workspaceCurrency(ctx, p.WorkspaceID, "")
		amount, ok := coupon.amountIn(currency)
		if !ok {
			return PromotionCode{}, errCouponCurrency(coupon)
		}
		out.PercentOff, out.AmountOff = coupon.PercentOff, amount
		if amount > 0 {
			out.Currency = currency
		}
		out.Duration, out.DurationInMonths = coupon.Duration, coupon.DurationInMonths
	}
	for _, plan := range OfferedPlans() {
		for _, interval := range []string{IntervalMonth, IntervalYear} {
			price, err := s.priceID(ctx, plan, interval)
			if err != nil {
				continue // not for sale in this interval: nothing to discount
			}
			fits, err := s.couponFits(ctx, coupon, price)
			if err != nil {
				return PromotionCode{}, err
			}
			if fits {
				out.Plans = append(out.Plans, plan.ID)
				break
			}
		}
	}
	if len(out.Plans) == 0 {
		return PromotionCode{}, invalid("promotion_code", "this code doesn't apply to any plan")
	}
	return out, nil
}

// PortalSession opens the Stripe customer portal (payment method, invoices,
// cancel) and returns its URL.
func (s *Service) PortalSession(ctx context.Context, p Principal) (string, error) {
	if err := s.requireOwner(ctx, p); err != nil {
		return "", err
	}
	if !s.BillingEnabled() {
		return "", errBillingOff
	}
	if err := requirePerson(p); err != nil {
		return "", err
	}
	w, err := s.Q.GetWorkspaceBilling(ctx, p.WorkspaceID)
	if err != nil {
		return "", err
	}
	if !w.StripeCustomerID.Valid {
		return "", &Error{Code: "conflict", Status: 409, Message: "no billing account yet; start a checkout first"}
	}
	var ps struct {
		URL string `json:"url"`
	}
	err = s.stripe(ctx, "POST", "/v1/billing_portal/sessions", url.Values{"customer": {w.StripeCustomerID.String},
		"return_url": {s.planPageURL()}}, &ps)
	return ps.URL, err
}

func (s *Service) planPageURL() string {
	return strings.TrimRight(firstNonEmpty(s.Cfg.PublicDashboardURL, s.Cfg.PublicURL), "/") + "/settings/plan"
}

// liveSubscription: statuses in which the customer still has (or is about to
// have) a paid plan.
// cancellableSubscription: any status but the two that are over for good.
func cancellableSubscription(status string) bool {
	return status != "" && status != "canceled" && status != "incomplete_expired"
}

func liveSubscription(status string) bool {
	switch status {
	case "active", "trialing", "past_due", "incomplete":
		return true
	}
	return false
}

// finalSubscription: statuses a Stripe subscription never leaves (paying again makes a new subscription).
func finalSubscription(status string) bool {
	return status == "canceled" || status == "incomplete_expired"
}

// stripeSubscription is the part of a Stripe subscription staqly reads.
// current_period_end moved to the items in newer API versions; both are read.
type stripeSubscription struct {
	ID                 string            `json:"id"`
	Customer           string            `json:"customer"`
	Status             string            `json:"status"`
	Currency           string            `json:"currency"`
	CurrentPeriodStart int64             `json:"current_period_start"`
	CurrentPeriodEnd   int64             `json:"current_period_end"`
	EndedAt            int64             `json:"ended_at"`
	TrialEnd           int64             `json:"trial_end"`
	Metadata           map[string]string `json:"metadata"`
	Discounts          []json.RawMessage `json:"discounts"` // ids, or objects when expanded
	// DefaultPaymentMethod: an id, or the payment method when expanded (its card's fingerprint: cardFingerprint).
	DefaultPaymentMethod json.RawMessage `json:"default_payment_method"`
	// LatestInvoice: an id, or the invoice when expanded (unpaidRenewal).
	LatestInvoice       json.RawMessage `json:"latest_invoice"`
	CancellationDetails struct {
		Reason string `json:"reason"` // cancellation_requested, payment_disputed, payment_failed
	} `json:"cancellation_details"`
	// Items: Stripe embeds the first 10; stripeKeyed reads the rest (completeItems), so Data is all of them.
	Items struct {
		Data    []stripeSubscriptionItem `json:"data"`
		HasMore bool                     `json:"has_more"`
	} `json:"items"`
}

type stripeSubscriptionItem struct {
	ID                 string      `json:"id"`
	Quantity           int64       `json:"quantity"`
	CurrentPeriodStart int64       `json:"current_period_start"`
	CurrentPeriodEnd   int64       `json:"current_period_end"`
	Price              stripePrice `json:"price"`
}

// subscription lets stripeKeyed find a subscription it decoded, also inside a struct that embeds one.
func (sub *stripeSubscription) subscription() *stripeSubscription { return sub }

// completeItems reads the items Stripe left out of a subscription (more than 10: a plan and many add-ons), so
// nothing that looks for the plan's item or an add-on's misses one.
func (s *Service) completeItems(ctx context.Context, sub *stripeSubscription) error {
	if !sub.Items.HasMore || sub.ID == "" {
		return nil
	}
	items, err := stripeListAll[stripeSubscriptionItem](ctx, s, "/v1/subscription_items",
		url.Values{"subscription": {sub.ID}}, func(it stripeSubscriptionItem) string { return it.ID })
	if err != nil {
		return err
	}
	sub.Items.Data, sub.Items.HasMore = items, false
	return nil
}

// stripeListMaxPages bounds stripeListAll: 100 pages of 100, far beyond any customer's subscriptions, invoices,
// items or products, so a runaway list can't hold a request forever.
const stripeListMaxPages = 100

// stripeListAll reads every page of a Stripe list (limit 100, starting_after the last item's id). q is not changed.
func stripeListAll[T any](ctx context.Context, s *Service, path string, q url.Values, id func(T) string) ([]T, error) {
	q = maps.Clone(q)
	if q == nil {
		q = url.Values{}
	}
	q.Set("limit", "100")
	var out []T
	for range stripeListMaxPages {
		var page struct {
			Data    []T  `json:"data"`
			HasMore bool `json:"has_more"`
		}
		if err := s.stripe(ctx, "GET", path+"?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Data...)
		if !page.HasMore || len(page.Data) == 0 {
			return out, nil
		}
		q.Set("starting_after", id(page.Data[len(page.Data)-1]))
	}
	return nil, fmt.Errorf("stripe: %s has more than %d pages", path, stripeListMaxPages)
}

// plan: the plan the subscription's price stands for ("" when it maps to none).
func (s *Service) planOfSubscription(sub stripeSubscription) string {
	for _, it := range sub.Items.Data {
		if id, ok := s.planOf(it.Price); ok {
			return id
		}
	}
	if id := sub.Metadata["staqly_plan"]; id != "" {
		if _, ok := PlanByID(id); ok {
			return id
		}
	}
	return ""
}

// planItem: the subscription item that bills the plan per seat (add-ons are items of their own); the first
// item when none maps to a plan (a price staqly can't place).
func (s *Service) planItem(sub stripeSubscription) (int, bool) {
	if len(sub.Items.Data) == 0 {
		return 0, false
	}
	for i, it := range sub.Items.Data {
		if _, ok := s.planOf(it.Price); ok {
			return i, true
		}
	}
	for i, it := range sub.Items.Data {
		if it.Price.Metadata["staqly_addon"] == "" && !strings.HasPrefix(it.Price.LookupKey, "staqly_addon_") {
			return i, true
		}
	}
	return 0, false
}

func (sub stripeSubscription) periodEnd() int64 {
	if sub.CurrentPeriodEnd > 0 {
		return sub.CurrentPeriodEnd
	}
	var end int64
	for _, it := range sub.Items.Data {
		end = max(end, it.CurrentPeriodEnd)
	}
	return end
}

// periodStart: when the current period began (0 when Stripe didn't say).
func (sub stripeSubscription) periodStart() int64 {
	start := sub.CurrentPeriodStart
	for _, it := range sub.Items.Data {
		start = max(start, it.CurrentPeriodStart)
	}
	return start
}

// planPeriod: the period the plan's item is in (0 where Stripe didn't say), and whether it is the newest of the
// subscription's items. An add-on billed on a shorter interval (bought monthly before the plan went yearly) renews
// by itself: its period then starts after the plan's, and its renewal is not the plan's.
func (s *Service) planPeriod(sub stripeSubscription) (start, end int64, newest bool) {
	start, end = sub.periodStart(), sub.periodEnd()
	i, ok := s.planItem(sub)
	if !ok {
		return start, end, true
	}
	it := sub.Items.Data[i]
	newest = it.CurrentPeriodStart == 0 || it.CurrentPeriodStart >= start
	if it.CurrentPeriodStart > 0 {
		start = it.CurrentPeriodStart
	}
	if it.CurrentPeriodEnd > 0 {
		end = it.CurrentPeriodEnd
	}
	return start, end, newest
}

// unpaidRenewal: the latest invoice (expanded: subscriptionExpand) is a renewal's and still open, so the
// current period hasn't been paid for.
func (sub stripeSubscription) unpaidRenewal() bool {
	var inv struct {
		Status        string `json:"status"`
		BillingReason string `json:"billing_reason"`
	}
	return json.Unmarshal(sub.LatestInvoice, &inv) == nil && inv.BillingReason == "subscription_cycle" && inv.Status == "open"
}

// unpaidExtra: the latest invoice is open and not a renewal's: a seat or an add-on charged mid-period whose payment
// failed. The paid period stands then, and Stripe ends the subscription when its retries of that invoice run out,
// a day staqly doesn't know.
func (sub stripeSubscription) unpaidExtra() bool {
	var inv struct {
		Status        string `json:"status"`
		BillingReason string `json:"billing_reason"`
	}
	return json.Unmarshal(sub.LatestInvoice, &inv) == nil && inv.Status == "open" && inv.BillingReason != "" && inv.BillingReason != "subscription_cycle"
}

// endedFor: "payment_failed" for a subscription Stripe ended, or holds unpaid, because a payment failed; ""
// otherwise (Billing.EndedFor).
func (sub stripeSubscription) endedFor() string {
	if sub.Status == "unpaid" || (sub.Status == "canceled" && sub.CancellationDetails.Reason == "payment_failed") {
		return "payment_failed"
	}
	return ""
}

// HandleStripeWebhook verifies and applies one Stripe event. Unknown event
// types are acknowledged and ignored; each event id is applied once.
func (s *Service) HandleStripeWebhook(ctx context.Context, payload []byte, signature string) error {
	if !s.BillingEnabled() {
		return errBillingOff
	}
	if err := verifyStripeSignature(payload, signature, s.Cfg.Billing.WebhookSecret, s.Now()); err != nil {
		return &Error{Code: "unauthorized", Status: 400, Message: "invalid Stripe signature: " + err.Error()}
	}
	var ev struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil || ev.ID == "" {
		return invalid("body", "not a Stripe event")
	}
	var sub stripeSubscription
	switch ev.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		// A paid bundle of extra posts: granted once per session, expiring at the end of the billing period
		// (read here, outside the transaction, as it may ask Stripe).
		if cs := decodeCreditSession(ev.Data.Object); cs != nil {
			ws := cs.Metadata["workspace_id"]
			if ws == "" {
				ws = cs.ClientReferenceID
			}
			expires := s.creditsExpiry(ctx, ws)
			return s.tx(ctx, func(q *db.Queries) error {
				if n, err := q.InsertStripeEvent(ctx, db.InsertStripeEventParams{ID: ev.ID, CreatedAt: s.now()}); err != nil || n == 0 {
					return err
				}
				return s.grantCredits(ctx, q, *cs, expires)
			})
		}
		if ev.Type != "checkout.session.completed" {
			return nil
		}
		var cs struct {
			Subscription string `json:"subscription"`
			Customer     string `json:"customer"`
		}
		if err := json.Unmarshal(ev.Data.Object, &cs); err != nil || cs.Subscription == "" {
			return nil // not a subscription checkout
		}
		// The session carries only the id; the subscription itself is read below (with the card it is paid with).
		sub.ID, sub.Customer = cs.Subscription, cs.Customer
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted",
		"customer.subscription.paused", "customer.subscription.resumed", "customer.subscription.trial_will_end":
		if err := json.Unmarshal(ev.Data.Object, &sub); err != nil || sub.ID == "" {
			return invalid("body", "bad subscription object")
		}
		// Stripe sends events out of order and retries failed ones for days, so the payload may be older than
		// what was already applied: apply the subscription as Stripe has it now. Subscriptions of no workspace
		// here are ignored without asking; when Stripe can't be reached the event fails and Stripe retries it.
		if ok, err := s.subscriptionIsOurs(ctx, sub); err != nil || !ok {
			if err == nil {
				s.logger(ctx).Warn("stripe: subscription for an unknown customer", "subscription", sub.ID, "event", ev.Type)
			}
			return err
		}
	case "payment_method.attached":
		// A card added to a customer: fingerprinted, and checked while the workspace is in its trial.
		return s.paymentMethodAttached(ctx, ev.ID, ev.Data.Object)
	case "charge.refunded", "charge.dispute.created", "charge.dispute.updated", "charge.dispute.closed":
		// Read again from Stripe (outside any transaction); unreachable Stripe fails the event so it is retried.
		var obj struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(ev.Data.Object, &obj); err != nil || obj.ID == "" {
			return invalid("body", "bad charge or dispute object")
		}
		if ev.Type == "charge.refunded" {
			return s.refund(ctx, ev.ID, obj.ID)
		}
		return s.dispute(ctx, ev.ID, obj.ID)
	case "entitlements.active_entitlement_summary.updated":
		// The customer's features changed (an add-on, a plan switch, a deal set in the Dashboard): the job reads
		// the current set, so events arriving out of order can't leave an old one.
		var sum struct {
			Customer string `json:"customer"`
		}
		if err := json.Unmarshal(ev.Data.Object, &sum); err != nil || sum.Customer == "" {
			return invalid("body", "bad entitlement summary")
		}
		return s.tx(ctx, func(q *db.Queries) error {
			if n, err := q.InsertStripeEvent(ctx, db.InsertStripeEventParams{ID: ev.ID, CreatedAt: s.now()}); err != nil || n == 0 {
				return err
			}
			ws, err := q.GetWorkspaceIDByStripeCustomer(ctx, nullStr(sum.Customer))
			if isNoRows(err) {
				return nil
			}
			if err != nil {
				return err
			}
			return s.queueEntitlementSync(ctx, q, ws)
		})
	default:
		return nil
	}
	// Read and applied under the customer's lock, so two events (or an event and a sync) can't commit an older
	// read over a newer one.
	unlock, err := s.lockBilling(ctx, sub.Customer)
	if err != nil {
		return err
	}
	defer unlock()
	id := sub.ID
	sub = stripeSubscription{}
	if err := s.stripe(ctx, "GET", "/v1/subscriptions/"+url.PathEscape(id)+subscriptionExpand, nil, &sub); err != nil {
		return err
	}
	err = s.tx(ctx, func(q *db.Queries) error {
		if n, err := q.InsertStripeEvent(ctx, db.InsertStripeEventParams{ID: ev.ID, CreatedAt: s.now()}); err != nil || n == 0 {
			return err // n == 0: already applied
		}
		return s.applySubscription(ctx, q, sub, ev.Type)
	})
	if err != nil {
		return err
	}
	if err := s.settleDuplicate(ctx, sub); err != nil {
		return err
	}
	s.voidUnpaidInvoices(ctx, sub)
	// A trial paid with a card an unpaid trial used ends now (Stripe is called after the transaction). On a
	// retried event too: the check reads the subscription as it is, so it runs again until it went through.
	return s.guardCard(ctx, sub)
}

// subscriptionExpand: subscription reads expand the default payment method, whose card fingerprint is kept for
// repeated trials (trials.go), and the latest invoice, which tells an unpaid renewal (unpaidRenewal).
const subscriptionExpand = "?expand[]=default_payment_method&expand[]=latest_invoice"

// subscriptionIsOurs: the subscription names a workspace of this instance (metadata or a known customer).
func (s *Service) subscriptionIsOurs(ctx context.Context, sub stripeSubscription) (bool, error) {
	if ws := sub.Metadata["workspace_id"]; ws != "" {
		_, err := s.Q.GetWorkspaceBilling(ctx, ws)
		if isNoRows(err) {
			return false, nil
		}
		return err == nil, err
	}
	_, err := s.Q.GetWorkspaceIDByStripeCustomer(ctx, nullStr(sub.Customer))
	if isNoRows(err) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) applySubscription(ctx context.Context, q *db.Queries, sub stripeSubscription, eventType string) error {
	ws := sub.Metadata["workspace_id"]
	if ws == "" {
		id, err := q.GetWorkspaceIDByStripeCustomer(ctx, nullStr(sub.Customer))
		if isNoRows(err) {
			s.logger(ctx).Warn("stripe: subscription for an unknown customer", "subscription", sub.ID, "event", eventType)
			return nil
		}
		if err != nil {
			return err
		}
		ws = id
	}
	cur, err := q.GetWorkspaceBilling(ctx, ws)
	if isNoRows(err) {
		return nil // workspace deleted
	}
	if err != nil {
		return err
	}
	if cur.StripeSubscriptionID.Valid && cur.StripeSubscriptionID.String != sub.ID && cur.SubscriptionStatus.Valid &&
		liveSubscription(cur.SubscriptionStatus.String) && !liveSubscription(sub.Status) {
		return nil // an old subscription ending does not touch the current one
	}
	if otherLive(cur, sub) {
		return nil // a second live subscription (two checkouts paid) never replaces the one on record: settleDuplicate
	}
	if cur.StripeSubscriptionID.Valid && cur.StripeSubscriptionID.String == sub.ID && cur.SubscriptionStatus.Valid &&
		finalSubscription(cur.SubscriptionStatus.String) && sub.Status != cur.SubscriptionStatus.String {
		// Stripe never revives a canceled subscription: an event saying otherwise was sent before the
		// cancellation and arrived late (out of order or retried), so it must not bring the paid plan back.
		s.logger(ctx).Warn("stripe: stale event for an ended subscription", "subscription", sub.ID, "event", eventType, "status", sub.Status)
		return nil
	}
	if err := q.SetSubscription(ctx, db.SetSubscriptionParams{StripeSubscriptionID: nullStr(sub.ID),
		SubscriptionStatus: nullStr(sub.Status), SubscriptionEndedFor: nullStr(sub.endedFor()), UpdatedAt: s.now(), ID: ws}); err != nil {
		return err
	}
	// The trial's start and the first payment are told to the owners once (before settleTrial records them).
	if err := s.welcomeSubscription(ctx, q, cur, sub); err != nil {
		return err
	}
	if err := s.alertSubscription(ctx, q, cur, sub); err != nil {
		return err
	}
	if err := s.settleTrial(ctx, q, ws, sub); err != nil {
		return err
	}
	// Stripe's notice three days before the trial ends: the owners hear once (the event is applied once).
	if eventType == "customer.subscription.trial_will_end" && sub.Status == "trialing" {
		if err := s.queueWelcome(ctx, q, ws, emailTrialEnding, ""); err != nil {
			return err
		}
	}
	// The quantity follows the members: a subscription whose seats differ (changed at Stripe, or a join that
	// raced the checkout) is put right by the seat sync job, after this transaction.
	if i, ok := s.planItem(sub); liveSubscription(sub.Status) && ok {
		if n, err := s.seatCount(ctx, q, ws); err == nil && n != sub.Items.Data[i].Quantity {
			if err := s.queueSeatSync(ctx, q, ws); err != nil {
				return err
			}
		}
	}
	// Plan switches, add-ons and cancellations change the features Stripe grants.
	if err := s.queueEntitlementSync(ctx, q, ws); err != nil {
		return err
	}
	actor := Principal{WorkspaceID: ws, Kind: PrincipalSystem, ID: "stripe", Name: "Stripe"}
	reason := "stripe:" + sub.Status
	planID := s.planOfSubscription(sub)
	if planID == "" {
		// A price staqly can't place: keep the plan the workspace has (a known one), else the cheapest.
		s.logger(ctx).Warn("stripe: subscription price maps to no plan", "subscription", sub.ID, "event", eventType)
		planID = cur.Plan
		if _, ok := PlanByID(planID); !ok {
			planID = Plans[0].ID
		}
	}
	switch sub.Status {
	case "past_due", "incomplete":
		if cur.SubscriptionStatus.String != sub.Status {
			s.trackAs(q, actor, "subscription_payment_failed", "status", sub.Status, "plan", planID)
			// The owners are told once per failure (an incomplete first payment is told by Checkout).
			if sub.Status == "past_due" {
				if err := s.queueWelcome(ctx, q, ws, emailPaymentFailed, ""); err != nil {
					return err
				}
			}
		}
		// Keep the paid end (plus grace); the workspace is suspended if it passes. Stripe starts the new period
		// (as active, which moved the end a period ahead) about an hour before it charges the renewal: when that
		// charge fails, the period wasn't paid for, so the end goes back to where the paid one stopped. An
		// invoice of another kind left unpaid (a seat added mid-period) leaves the paid period alone, and so does
		// the renewal of an add-on on a shorter interval than the plan (planPeriod).
		// An unpaid first payment (incomplete) never grants its plan, nor touches the one the workspace has.
		start, _, plans := s.planPeriod(sub)
		if sub.Status == "incomplete" || !sub.unpaidRenewal() || start == 0 || !plans {
			return nil
		}
		paidUntil := formatTime(time.Unix(start, 0).Add(billingGrace))
		if !cur.PlanExpiresAt.Valid || cur.PlanExpiresAt.String <= paidUntil {
			return nil
		}
		if set, err := operatorPlan(ctx, q, ws); err != nil || set {
			return err
		}
		return s.changePlan(ctx, q, actor, cur.Plan, paidUntil, reason)
	case "active", "trialing":
		// The same subscription told again (a seat sync, a renewal) leaves a plan the operator set since, while
		// it runs. Stripe is back in charge with a new subscription, with a plan above the operator's (the
		// customer paid for more), and once the operator's end date passed (the reconcile round applies the
		// subscription then).
		if cur.StripeSubscriptionID.String == sub.ID && (!cur.PlanExpiresAt.Valid || cur.PlanExpiresAt.String > s.now()) &&
			planRank(planID) <= planRank(cur.Plan) {
			if set, err := operatorPlan(ctx, q, ws); err != nil || set {
				return err
			}
		}
		_, paidUntil, _ := s.planPeriod(sub)
		if sub.Status == "trialing" && sub.TrialEnd > 0 {
			// The trial's period ends with it; trialEndsAt reads it back as plan_expires_at - billingGrace.
			paidUntil = sub.TrialEnd
		}
		end := time.Unix(paidUntil, 0).Add(billingGrace)
		if paidUntil == 0 {
			end = s.Now().Add(31 * 24 * time.Hour)
		}
		return s.changePlan(ctx, q, actor, planID, formatTime(end), reason)
	case "incomplete_expired":
		// The first payment never came, so this subscription never granted anything: it neither ends nor shortens
		// the plan the workspace has (the operator's, another subscription's, a paid period left), nor sets one.
		return nil
	}
	// Canceled, unpaid, paused: the plan ends now, so the
	// workspace becomes read-only until it pays again. A plan the operator set since (server set-plan, the admin
	// panel) stands: an ended subscription told again (a sync, a replayed event) or ending later must not undo it.
	// shortcut: reads the latest workspace.plan_changed event, so event retention (off by default) forgets it;
	// give the plan a source column if operators set plans on installs that prune events.
	if set, err := operatorPlan(ctx, q, ws); err != nil || set {
		return err
	}
	// Ended because a payment failed: the owners are told once per subscription (cur is the workspace before).
	if why := sub.endedFor(); why != "" && (cur.StripeSubscriptionID.String != sub.ID || cur.SubscriptionEndedFor.String != why) {
		if err := s.queueWelcome(ctx, q, ws, emailSubscriptionEnded, ""); err != nil {
			return err
		}
	}
	end := s.Now()
	if cur.PlanExpiresAt.Valid {
		if t, err := time.Parse(timeFormat, cur.PlanExpiresAt.String); err == nil && t.Before(end) {
			end = t
		}
	}
	return s.changePlan(ctx, q, actor, planID, formatTime(end), reason)
}

// operatorPlan: the workspace's plan was last set by the operator (server set-plan, the admin panel).
func operatorPlan(ctx context.Context, q *db.Queries, workspaceID string) (bool, error) {
	data, err := q.LastPlanChange(ctx, workspaceID)
	if isNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var last struct{ Reason string }
	return json.Unmarshal([]byte(data), &last) == nil && strings.HasPrefix(last.Reason, "operator"), nil
}

// otherLive: the workspace has a live subscription on record and sub is another live one. One on record whose
// first payment never came (incomplete; Stripe ends it within a day) gives way to the new one instead.
func otherLive(cur db.GetWorkspaceBillingRow, sub stripeSubscription) bool {
	return cur.StripeSubscriptionID.Valid && cur.StripeSubscriptionID.String != "" && cur.StripeSubscriptionID.String != sub.ID &&
		liveSubscription(cur.SubscriptionStatus.String) && cur.SubscriptionStatus.String != "incomplete" && liveSubscription(sub.Status)
}

// settleDuplicate runs after a subscription was applied (outside the transaction, under lockBilling): a workspace
// has one subscription. A live one arriving while another is live on record (two open checkouts, both paid) is
// cancelled at Stripe, its unused time credited to the customer's balance (which pays the kept one's next
// invoices). When the one on record turns out to have ended at Stripe (its event lost), that is applied first and
// sub takes its place. Like guardCard it reads the state as it is, so a retried event runs it again.
func (s *Service) settleDuplicate(ctx context.Context, sub stripeSubscription) error {
	if !liveSubscription(sub.Status) {
		return nil
	}
	ws := sub.Metadata["workspace_id"]
	if ws == "" {
		id, err := s.Q.GetWorkspaceIDByStripeCustomer(ctx, nullStr(sub.Customer))
		if isNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		ws = id
	}
	cur, err := s.Q.GetWorkspaceBilling(ctx, ws)
	if isNoRows(err) || (err == nil && !otherLive(cur, sub)) {
		return nil
	}
	if err != nil {
		return err
	}
	var kept stripeSubscription
	if err := s.stripe(ctx, "GET", "/v1/subscriptions/"+url.PathEscape(cur.StripeSubscriptionID.String)+subscriptionExpand, nil, &kept); err != nil {
		return err
	}
	if !liveSubscription(kept.Status) {
		return s.tx(ctx, func(q *db.Queries) error {
			if err := s.applySubscription(ctx, q, kept, "billing.sync"); err != nil {
				return err
			}
			return s.applySubscription(ctx, q, sub, "billing.sync")
		})
	}
	s.logger(ctx).Warn("stripe: second live subscription of a workspace cancelled, unused time credited",
		"workspace_id", ws, "kept", kept.ID, "cancelled", sub.ID)
	return s.stripe(ctx, "DELETE", "/v1/subscriptions/"+url.PathEscape(sub.ID), url.Values{"prorate": {"true"}, "invoice_now": {"true"}}, nil)
}

// voidUnpaidInvoices runs after a subscription was applied (outside the transaction): one Stripe cancelled because a
// payment kept failing leaves its other open invoices to be collected (a renewal that failed while a seat's invoice
// was retried), so a card added later is charged for a subscription that is over, and choosing a plan charges
// again. They are voided: nothing is owed for a plan that ended. An unpaid (not cancelled) subscription keeps its
// invoices: paying them is what opens it. Best effort, logged: the reconcile round tells an ended subscription
// again, so it is tried until no invoice is open.
// ponytail: one invoice list per event or sync of such a subscription; keep a "settled" mark if that adds up.
func (s *Service) voidUnpaidInvoices(ctx context.Context, sub stripeSubscription) {
	if sub.Status != "canceled" || sub.CancellationDetails.Reason != "payment_failed" {
		return
	}
	type invoice struct {
		ID string `json:"id"`
	}
	invoices, err := stripeListAll(ctx, s, "/v1/invoices", url.Values{"subscription": {sub.ID}, "status": {"open"}},
		func(inv invoice) string { return inv.ID })
	if err != nil {
		s.logger(ctx).Warn("billing: open invoices of an ended subscription not read", "err", err)
		return
	}
	for _, inv := range invoices {
		// One paid or voided meanwhile is refused by Stripe: logged, and not listed as open the next time.
		if err := s.stripe(ctx, "POST", "/v1/invoices/"+url.PathEscape(inv.ID)+"/void", nil, nil); err != nil {
			s.logger(ctx).Warn("billing: open invoice of an ended subscription not voided", "err", err)
		}
	}
}

// lockBilling serializes "read a customer's subscription from Stripe, then apply it" (webhook events, syncs), in
// this process and, on PostgreSQL, across processes: without it a read that stalls commits its older snapshot
// over a newer one. No transaction is open while Stripe is called.
func (s *Service) lockBilling(ctx context.Context, customer string) (func(), error) {
	return s.lockRefresh(ctx, db.Channel{WorkspaceID: "stripe", Provider: customer})
}

// A new plan checkout supersedes earlier plan checkouts. A deleted workspace cannot fulfill any checkout.
func (s *Service) expireOpenCheckouts(ctx context.Context, customer, mode string) error {
	type session struct {
		ID   string `json:"id"`
		Mode string `json:"mode"`
	}
	list, err := stripeListAll(ctx, s, "/v1/checkout/sessions", url.Values{"customer": {customer}, "status": {"open"}}, func(s session) string { return s.ID })
	if err != nil {
		return err
	}
	for _, cs := range list {
		if mode != "" && cs.Mode != mode {
			continue
		}
		if e := s.stripe(ctx, "POST", "/v1/checkout/sessions/"+url.PathEscape(cs.ID)+"/expire", nil, nil); e != nil {
			err = e
		}
	}
	return err
}

// cancelSubscription ends, right away, every subscription of the workspace's customer (workspace deleted).
func (s *Service) cancelSubscription(ctx context.Context, workspaceID string) error {
	if !s.BillingEnabled() {
		return nil
	}
	w, err := s.Q.GetWorkspaceBilling(ctx, workspaceID)
	if err != nil {
		return err
	}
	// Every subscription Stripe could still bill or resume, unpaid and paused included (not only the live
	// ones): after the workspace is gone nobody could reach them to cancel. The one on record, and any other the
	// customer has (a second checkout that was paid; Stripe lists the ones that aren't canceled).
	var ids []string
	if w.StripeSubscriptionID.Valid && cancellableSubscription(w.SubscriptionStatus.String) {
		ids = append(ids, w.StripeSubscriptionID.String)
	}
	if w.StripeCustomerID.Valid && w.StripeCustomerID.String != "" {
		// Close checkout before deleting the workspace that would receive the purchase.
		if err := s.expireOpenCheckouts(ctx, w.StripeCustomerID.String, ""); err != nil {
			return err
		}
		subs, err := stripeListAll(ctx, s, "/v1/subscriptions", url.Values{"customer": {w.StripeCustomerID.String}}, func(s stripeSubscription) string { return s.ID })
		if err != nil {
			return err
		}
		for _, sub := range subs {
			if cancellableSubscription(sub.Status) && !slices.Contains(ids, sub.ID) {
				ids = append(ids, sub.ID)
			}
		}
	}
	for _, id := range ids {
		if err := s.stripe(ctx, "DELETE", "/v1/subscriptions/"+url.PathEscape(id), nil, nil); err != nil {
			return err
		}
	}
	return nil
}

type stripeHandledKey struct{}

// stripeHandles: a context for a Stripe request whose caller deals with some refusals itself (a lost race
// answered 409 or 404, a replaced price read again): the ones `known` names, by HTTP status and the parameter
// Stripe refused, are logged as warnings. Every other refusal is an error, as without it.
func stripeHandles(ctx context.Context, known func(status int, param string) bool) context.Context {
	return context.WithValue(ctx, stripeHandledKey{}, known)
}

// stripe calls the Stripe API with a form-encoded body and decodes the JSON
// answer into out.
func (s *Service) stripe(ctx context.Context, method, path string, form url.Values, out any) error {
	return s.stripeKeyed(ctx, method, path, form, out, "")
}

// stripeRetries: how often a request Stripe asks to repeat is sent again (see stripeKeyed), and the pause before
// each attempt, doubled every time.
const (
	stripeRetries    = 3
	stripeRetryPause = 300 * time.Millisecond
)

// stripeKeyed is stripe with an Idempotency-Key ("" for none). A request Stripe didn't process and says may be sent
// again is retried a few times: Stripe-Should-Retry: true, a 429 (rate limit, or lock_timeout: another request is
// changing the same object, such as the invoice of a subscription Stripe just cancelled) and a 409
// idempotency_key_in_use (the same key still in flight: two first checkouts of a workspace at once).
func (s *Service) stripeKeyed(ctx context.Context, method, path string, form url.Values, out any, idempotencyKey string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for attempt := 0; ; attempt++ {
		status, raw, retry, err := s.stripeOnce(ctx, method, path, form, idempotencyKey)
		if err != nil {
			return err
		}
		if status < 300 {
			if out == nil {
				return nil
			}
			if err := json.Unmarshal(raw, out); err != nil {
				return err
			}
			if sub, ok := out.(interface{ subscription() *stripeSubscription }); ok {
				return s.completeItems(ctx, sub.subscription())
			}
			return nil
		}
		var e struct {
			Error struct {
				Type  string `json:"type"`
				Code  string `json:"code"`
				Param string `json:"param"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		retry = retry || (status == http.StatusConflict && e.Error.Code == "idempotency_key_in_use")
		if retry && attempt < stripeRetries {
			select {
			case <-ctx.Done():
			case <-time.After(stripeRetryPause << attempt):
				continue
			}
		}
		// Never the query string (ids, a typed promotion code) nor Stripe's message, which may quote them.
		logPath, _, _ := strings.Cut(path, "?")
		level := slog.LevelError
		if known, _ := ctx.Value(stripeHandledKey{}).(func(int, string) bool); known != nil && known(status, e.Error.Param) {
			level = slog.LevelWarn
		}
		s.logger(ctx).Log(ctx, level, "stripe request failed", "path", logPath, "status", status, "code", e.Error.Code, "type", e.Error.Type)
		return &Error{Code: "payment_provider_error", Status: 502, Message: "the payment provider rejected the request",
			Details: map[string]any{"provider_code": e.Error.Code, "provider_param": e.Error.Param}}
	}
}

// stripeOnce sends one Stripe request: its status, body (at most 1 MiB) and whether Stripe says it may be sent
// again (Stripe-Should-Retry, else a 429).
func (s *Service) stripeOnce(ctx context.Context, method, path string, form url.Values, idempotencyKey string) (int, []byte, bool, error) {
	base := firstNonEmpty(s.Cfg.Billing.APIBase, "https://api.stripe.com")
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return 0, nil, false, err
	}
	req.SetBasicAuth(s.Cfg.Billing.SecretKey, "")
	req.Header.Set("Stripe-Version", stripeVersion)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, false, fmt.Errorf("stripe: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	retry := resp.StatusCode == http.StatusTooManyRequests
	if h := resp.Header.Get("Stripe-Should-Retry"); h != "" {
		retry = h == "true"
	}
	return resp.StatusCode, raw, retry, nil
}

// verifyStripeSignature checks the Stripe-Signature header ("t=...,v1=..."):
// HMAC-SHA256 of "<t>.<payload>" with the endpoint secret, at most 5 minutes old.
func verifyStripeSignature(payload []byte, header, secrets string, now time.Time) error {
	var ts int64
	var sigs [][]byte
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts, _ = strconv.ParseInt(v, 10, 64)
		case "v1":
			if b, err := hex.DecodeString(v); err == nil {
				sigs = append(sigs, b)
			}
		}
	}
	if ts == 0 || len(sigs) == 0 {
		return errors.New("missing timestamp or v1 signature")
	}
	if d := now.Sub(time.Unix(ts, 0)); d > stripeSignatureTolerance || d < -stripeSignatureTolerance {
		return errors.New("timestamp outside the tolerance")
	}
	// secrets: one or more, comma-separated, so the old and the new endpoint both verify while Stripe moves to
	// another API version (each endpoint signs with its own secret).
	for _, secret := range strings.Split(secrets, ",") {
		if secret = strings.TrimSpace(secret); secret == "" {
			continue
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(strconv.FormatInt(ts, 10) + "."))
		mac.Write(payload)
		want := mac.Sum(nil)
		for _, sig := range sigs {
			if hmac.Equal(sig, want) {
				return nil
			}
		}
	}
	return errors.New("no matching signature")
}

// seatCount: the seats a workspace is billed for, one per member whatever the role. Open invitations are not
// billed until accepted.
func (s *Service) seatCount(ctx context.Context, q *db.Queries, workspaceID string) (int64, error) {
	n, err := q.CountMembers(ctx, workspaceID)
	return max(n, 1), err
}

// A seat or entitlement sync that used up its attempts (Stripe down, or refusing the change for now) is tried
// again every billingSyncRetryEvery for billingSyncGiveUp (workJob), then fails like any job.
const (
	billingSyncRetryEvery = time.Hour
	billingSyncGiveUp     = 7 * 24 * time.Hour
)

// queueSeatSync: someone joined or left; in the same transaction, so the job runs only once that is saved,
// and Stripe is called from the worker (never inside a transaction). One queued sync per workspace: changes
// that come before it runs are coalesced (it sets the absolute member count), and it prorates from the time
// of the latest change.
func (s *Service) queueSeatSync(ctx context.Context, q *db.Queries, workspaceID string) error {
	if !s.BillingEnabled() || s.Cfg.Mode == ModeLocal {
		return nil
	}
	return s.enqueue(ctx, q, workspaceID, "sync_seats", "sync_seats:"+workspaceID, jobPayload{At: s.now()}, s.Now(), 0)
}

// runSyncSeats sets the live subscription's quantity to the workspace's members, prorated from when the
// membership changed (at), so a person pays exactly for the days they were a member:
//   - more seats: always_invoice, the rest of the period is charged at once (waiting for the next invoice
//     would leave the charge unpaid if the subscription is cancelled at the period's end);
//   - fewer seats: always_invoice too, so the unused rest is the customer's balance at Stripe at once (the
//     invoice's negative total) and pays the next invoices, an upgrade's included;
//   - added and removed in one period: the charge and the credit net to the days in between;
//   - during the Starter trial: no proration (seats are free; the first invoice uses the count at its end).
//
// Idempotent: it reads both counts and changes nothing when they agree.
func (s *Service) runSyncSeats(ctx context.Context, workspaceID, at string) error {
	w, err := s.Q.GetWorkspaceBilling(ctx, workspaceID)
	if isNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !w.StripeSubscriptionID.Valid || !liveSubscription(w.SubscriptionStatus.String) {
		return nil // nothing to bill yet: the checkout takes the count then
	}
	seats, err := s.seatCount(ctx, s.Q, workspaceID)
	if err != nil {
		return err
	}
	var sub stripeSubscription
	if err := s.stripe(ctx, "GET", "/v1/subscriptions/"+url.PathEscape(w.StripeSubscriptionID.String), nil, &sub); err != nil {
		return err
	}
	i, ok := s.planItem(sub)
	if !ok || !liveSubscription(sub.Status) {
		return nil
	}
	item := sub.Items.Data[i]
	if item.Quantity == seats {
		return nil
	}
	form := url.Values{
		"items[0][id]":       {item.ID},
		"items[0][quantity]": {strconv.FormatInt(seats, 10)},
		"proration_behavior": {"always_invoice"},
	}
	if sub.Status == "trialing" {
		form.Set("proration_behavior", "none")
	} else {
		// Prorate from the change, not from when this job ran; Stripe wants a date inside the current period.
		when := s.Now().Unix()
		if t, err := time.Parse(timeFormat, at); err == nil {
			when = t.Unix()
		}
		start := max(sub.CurrentPeriodStart, item.CurrentPeriodStart)
		if start > 0 && when < start {
			when = start
		}
		form.Set("proration_date", strconv.FormatInt(min(when, s.Now().Unix()), 10))
	}
	return s.stripe(ctx, "POST", "/v1/subscriptions/"+url.PathEscape(sub.ID), form, nil)
}
