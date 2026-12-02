package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/staqly/staqly/apps/api/internal/db"
)

// Operator alerts (cloud mode): a new account and a subscription that starts or ends are sent to one private
// Telegram chat (ADMIN_TELEGRAM_BOT_TOKEN, ADMIN_TELEGRAM_CHAT_ID; off unless both are set). The admin_alert job is
// queued in the transaction that makes the change, so a rolled-back sign-up or a replayed Stripe event says nothing,
// and a Telegram outage only delays it (the job's retries).

// adminTelegramAPI is the Bot API host, a variable so tests point it at httptest.
var adminTelegramAPI = "https://api.telegram.org"

func (s *Service) adminAlertsOn() bool {
	return s.Cfg.Mode == ModeCloud && s.Env("ADMIN_TELEGRAM_BOT_TOKEN", "") != "" && s.Env("ADMIN_TELEGRAM_CHAT_ID", "") != ""
}

// queueAdminAlert queues one message, in the caller's transaction; key makes it once per thing it tells about.
func (s *Service) queueAdminAlert(ctx context.Context, q *db.Queries, workspaceID, key, message string) error {
	if !s.adminAlertsOn() {
		return nil
	}
	return s.enqueue(ctx, q, workspaceID, "admin_alert", "admin_alert:"+key, jobPayload{Message: message}, s.Now(), 0)
}

// adminSubscriptionNews: what the operator hears about a subscription going from cur (the workspace before) to sub.
// A subscription seen started before (same id, a live or held status) is not new again on a replay or a renewal;
// one that was incomplete (its first payment waiting, 3-D Secure) is new once it is paid.
func adminSubscriptionNews(cur db.GetWorkspaceBillingRow, sub stripeSubscription) string {
	was := cur.SubscriptionStatus.String
	started := cur.StripeSubscriptionID.String == sub.ID && was != "incomplete" && (liveSubscription(was) || was == "unpaid" || was == "paused")
	switch {
	case started && was != "canceled" && sub.Status == "canceled":
		return "Subscription ended"
	case sub.Status == "trialing" && !started:
		return "New subscription (trial)"
	case sub.Status == "active" && (!started || was == "trialing"):
		return "New active subscription"
	}
	return ""
}

// alertSubscription runs in applySubscription's transaction (cur is the workspace before it).
func (s *Service) alertSubscription(ctx context.Context, q *db.Queries, cur db.GetWorkspaceBillingRow, sub stripeSubscription) error {
	title := adminSubscriptionNews(cur, sub)
	if title == "" || !s.adminAlertsOn() {
		return nil
	}
	who, err := s.alertWorkspace(ctx, q, cur.ID, cur.Name)
	if err != nil {
		return err
	}
	plan := s.planOfSubscription(sub)
	if p, ok := PlanByID(plan); ok {
		plan = p.Name
	}
	if plan == "" {
		plan = "unknown"
	}
	line := "Plan: " + plan
	if i, ok := s.planItem(sub); ok {
		it := sub.Items.Data[i]
		seats := int(max(it.Quantity, 1))
		line += fmt.Sprintf(", %sly, %d %s", it.Price.Recurring.Interval, seats, plural(seats, "seat", "seats"))
	}
	if sub.Status == "canceled" && sub.CancellationDetails.Reason != "" {
		line += "\nReason: " + sub.CancellationDetails.Reason
	}
	return s.queueAdminAlert(ctx, q, cur.ID, sub.ID+":"+sub.Status, title+"\n"+who+"\n"+line)
}

// alertWorkspace names a workspace for an alert: its name and its first owner.
func (s *Service) alertWorkspace(ctx context.Context, q *db.Queries, workspaceID, name string) (string, error) {
	members, err := q.ListMembers(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	out := "Workspace: " + name
	for _, m := range members {
		if m.Role == RoleOwner {
			return out + "\nOwner: " + nameAndEmail(m.Name, m.Email), nil
		}
	}
	return out, nil
}

// nameAndEmail is "Ann <ann@example.com>", or whichever of the two is known.
func nameAndEmail(name, email string) string {
	if name = strings.TrimSpace(name); name == "" || name == email {
		return email
	}
	return name + " <" + email + ">"
}

// runAdminAlert is the admin_alert job: the message to the operator's chat. A failed send is retried like any job.
func (s *Service) runAdminAlert(ctx context.Context, p jobPayload) error {
	if !s.adminAlertsOn() || p.Message == "" {
		return nil
	}
	body, err := json.Marshal(map[string]string{"chat_id": s.Env("ADMIN_TELEGRAM_CHAT_ID", ""), "text": "staqly\n" + p.Message})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		adminTelegramAPI+"/bot"+s.Env("ADMIN_TELEGRAM_BOT_TOKEN", "")+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return errors.New("admin alert: invalid Telegram request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("admin alert: Telegram request failed") // the transport's error carries the URL, token included
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("admin alert: Telegram answered HTTP %d", res.StatusCode)
	}
	return nil
}
