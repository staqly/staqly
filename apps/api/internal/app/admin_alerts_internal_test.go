package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/staqly/staqly/apps/api/internal/db"
)

func TestAdminSubscriptionNews(t *testing.T) {
	row := func(id, status string) db.GetWorkspaceBillingRow {
		return db.GetWorkspaceBillingRow{StripeSubscriptionID: sql.NullString{String: id, Valid: id != ""},
			SubscriptionStatus: sql.NullString{String: status, Valid: status != ""}}
	}
	for _, c := range []struct {
		before db.GetWorkspaceBillingRow
		status string
		want   string
	}{
		{row("", ""), "trialing", "New subscription (trial)"},
		{row("", ""), "active", "New active subscription"},
		{row("sub_1", "trialing"), "active", "New active subscription"},
		{row("sub_1", "incomplete"), "active", "New active subscription"},
		{row("sub_0", "canceled"), "active", "New active subscription"}, // a new subscription after an old one ended
		{row("sub_1", "active"), "canceled", "Subscription ended"},
		{row("sub_1", "past_due"), "canceled", "Subscription ended"},
		{row("sub_1", "trialing"), "trialing", ""}, // a replay
		{row("sub_1", "active"), "active", ""},     // a renewal
		{row("sub_1", "active"), "past_due", ""},
		{row("sub_1", "canceled"), "canceled", ""},
		{row("", ""), "incomplete", ""},
		{row("", ""), "canceled", ""}, // never seen started
	} {
		if got := adminSubscriptionNews(c.before, stripeSubscription{ID: "sub_1", Status: c.status}); got != c.want {
			t.Errorf("%s/%s -> %s: got %q, want %q", c.before.StripeSubscriptionID.String, c.before.SubscriptionStatus.String, c.status, got, c.want)
		}
	}
}

func TestAdminAlertQueuedAndSent(t *testing.T) {
	s, p, _ := publishTest(t)
	ctx := context.Background()
	var got map[string]string
	var path string
	status := http.StatusOK
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
	}))
	t.Cleanup(tg.Close)
	old := adminTelegramAPI
	adminTelegramAPI = tg.URL
	t.Cleanup(func() { adminTelegramAPI = old })
	env := map[string]string{"ADMIN_TELEGRAM_BOT_TOKEN": "123:secret", "ADMIN_TELEGRAM_CHAT_ID": "-10042"}
	s.Getenv = func(k string) string { return env[k] }

	queued := func() (n int) {
		t.Helper()
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM river_job WHERE kind = 'admin_alert'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	queue := func() {
		t.Helper()
		if err := s.tx(ctx, func(q *db.Queries) error {
			return s.queueAdminAlert(ctx, q, p.WorkspaceID, "signup:usr_1", "New sign-up\nUser: Ann <ann@example.com>")
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Local mode: nothing, even with the settings.
	queue()
	if n := queued(); n != 0 {
		t.Fatalf("local mode queued %d", n)
	}
	s.Cfg.Mode = ModeCloud
	queue()
	queue() // the same key again: still one
	if n := queued(); n != 1 {
		t.Fatalf("queued %d, want 1", n)
	}

	if err := s.runAdminAlert(ctx, jobPayload{Message: "New sign-up\nUser: Ann <ann@example.com>"}); err != nil {
		t.Fatal(err)
	}
	if path != "/bot123:secret/sendMessage" || got["chat_id"] != "-10042" || got["text"] != "staqly\nNew sign-up\nUser: Ann <ann@example.com>" {
		t.Fatalf("sent %q %v", path, got)
	}

	// A failure is retried by the queue and never shows the token.
	status = http.StatusTooManyRequests
	err := s.runAdminAlert(ctx, jobPayload{Message: "x"})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("error %v", err)
	}
	adminTelegramAPI = "http://127.0.0.1:1"
	if err := s.runAdminAlert(ctx, jobPayload{Message: "x"}); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("transport error %v", err)
	}
}
