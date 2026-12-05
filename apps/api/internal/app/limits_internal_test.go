package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/staqly/staqly/apps/api/internal/db"
)

// Limits come from the database: the default, a plan's own value over it, a workspace's over that; Stripe add-ons
// still add to the workspace's value. The pricing text follows the numbers.
func TestLimitsResolveDefaultPlanWorkspace(t *testing.T) {
	s, p, _ := publishTest(t)
	s.Cfg.Mode = ModeCloud // local installs are unlimited
	ctx := context.Background()
	a := Admin{Email: "ops@staqly.ai"}
	if err := s.SetPlan(ctx, p.WorkspaceID, "plus", ""); err != nil {
		t.Fatal(err)
	}
	plan := func() Plan {
		got, err := s.planFor(ctx, s.Q, p.WorkspaceID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if l := plan().Limits; l.Channels != 15 || l.Webhooks != 10 || !l.DataExport || l.StorageBytes != 10*gb {
		t.Fatalf("plus as seeded: %+v", l)
	}
	n := int64(7)
	if err := s.AdminSetLimit(ctx, a, LimitChannels, "plus", &n); err != nil {
		t.Fatal(err)
	}
	if plan().Limits.Channels != 7 {
		t.Fatal("the plan's value applies")
	}
	if err := s.AdminSetLimit(ctx, a, LimitChannels, "plus", nil); err != nil {
		t.Fatal(err)
	}
	def := int64(4)
	if err := s.AdminSetLimit(ctx, a, LimitChannels, "", &def); err != nil {
		t.Fatal(err)
	}
	if plan().Limits.Channels != 4 {
		t.Fatal("without the plan's own value, the default applies")
	}
	w := int64(Unlimited)
	if err := s.AdminSetWorkspaceLimit(ctx, a, p.WorkspaceID, LimitChannels, &w, "deal"); err != nil {
		t.Fatal(err)
	}
	got := plan()
	if got.Limits.Channels != Unlimited || !slices.Contains(got.Features, "Unlimited connected channels") {
		t.Fatalf("the workspace's value wins: %+v %v", got.Limits, got.Features)
	}
	rows, err := s.AdminWorkspaceLimits(ctx, p.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(rows, func(r WorkspaceLimit) bool { return r.Key == LimitChannels })
	if rows[i].Source != LimitFromWorkspace || rows[i].Plan != 4 || rows[i].Note != "deal" {
		t.Fatalf("admin view: %+v", rows[i])
	}
	bad := int64(-2)
	if s.AdminSetLimit(ctx, a, LimitChannels, "", &bad) == nil || s.AdminSetLimit(ctx, a, "nope", "", &def) == nil {
		t.Fatal("invalid values and unknown limits are refused")
	}
	if !hasAudit(t, s, "set_limit") || !hasAudit(t, s, "set_workspace_limit") {
		t.Fatal("changes are in the audit log")
	}
}

func TestPlanFeaturesFollowTheLimits(t *testing.T) {
	f := strings.Join(planFeatures(PlanLimits{Channels: 15, PostsPerMonth: 1500, AIMonthlyCents: 250, XPostsPerPeriod: 100,
		LinkedInPostsPerPeriod: 300, LinkedInVideosPerPeriod: 15, StorageBytes: 10 * gb, MaxUploadBytes: 25 << 20, DataExport: true}), "|")
	for _, want := range []string{"15 connected channels", "1,500 new posts a month", "$2.50 shared AI allowance a month",
		"300 LinkedIn posts a month, 15 with video", "10 GB storage, 25 MB per file", "Backups and full data export with files"} {
		if !strings.Contains(f, want) {
			t.Errorf("missing %q in %s", want, f)
		}
	}
}

func hasAudit(t *testing.T, s *Service, action string) bool {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM admin_audit WHERE action = ?`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

// The refusal of a plan switch says what to reduce, in the limit's own words.
func TestOverageText(t *testing.T) {
	for _, c := range []struct {
		o    planOverage
		want string
	}{
		{planOverage{LimitChannels, 14, 10}, "Plus allows 10 channels; this workspace has 14. Remove 4 channels first."},
		{planOverage{LimitAlerts, 2, 1}, "Plus allows 1 alert; this workspace has 2. Remove 1 alert first."},
		{planOverage{LimitWebhooks, 3, 0}, "Plus allows 0 webhooks; this workspace has 3. Remove 3 webhooks first."},
		{planOverage{LimitAPIKeys, 6, 5}, "Plus allows 5 API keys; this workspace has 6. Revoke 1 API key first."},
		{planOverage{LimitStorage, 12*gb + gb/2, 10 * gb}, "Plus allows 10.0 GB of storage; this workspace uses 12.5 GB. Free up 2.5 GB first."},
		{planOverage{LimitStorage, 10*gb + 3<<20, 10 * gb}, "Plus allows 10.0 GB of storage; this workspace uses 10.0 GB. Free up 3 MB first."},
	} {
		if got := overageText("Plus", c.o); got != c.want {
			t.Errorf("%+v: %q, want %q", c.o, got, c.want)
		}
	}
}

func TestMonthlyQuotaChecksAndIncrementsSamePeriod(t *testing.T) {
	s, p, _ := publishTest(t)
	ctx := context.Background()
	december := time.Date(2050, 12, 31, 23, 59, 59, 0, time.UTC)
	next := december
	s.Now = func() time.Time {
		now := next
		next = december.Add(time.Second)
		return now
	}
	err := s.useMonthlyQuota(ctx, s.Q, p.WorkspaceID, LimitPostsPerMonth, func(PlanLimits) int64 { return 1 })
	if err != nil {
		t.Fatal(err)
	}
	used, err := s.Q.GetUsage(ctx, db.GetUsageParams{WorkspaceID: p.WorkspaceID, Period: "2050-12", Metric: LimitPostsPerMonth})
	if err != nil || used != 1 {
		t.Fatalf("December usage = %d, %v", used, err)
	}
}

func TestLimitChangesRollBackWithoutAudit(t *testing.T) {
	s, p, _ := publishTest(t)
	ctx := context.Background()
	current := func() []db.ResolveLimitsRow {
		t.Helper()
		rows, err := s.Q.ResolveLimits(ctx, db.ResolveLimitsParams{PlanID: "plus", WorkspaceID: p.WorkspaceID})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before := current()
	// Simulate an unavailable audit sink in this test's private database.
	if _, err := s.DB.Exec("ALTER TABLE admin_audit RENAME TO unavailable_admin_audit"); err != nil {
		t.Fatal(err)
	}
	a := Admin{Email: "ops@example.com"}
	value := int64(123)
	for _, err := range []error{
		s.AdminSetLimit(ctx, a, LimitChannels, "", &value),
		s.AdminSetLimit(ctx, a, LimitChannels, "plus", &value),
		s.AdminSetWorkspaceLimit(ctx, a, p.WorkspaceID, LimitChannels, &value, "test"),
	} {
		if err == nil {
			t.Fatal("limit change succeeded without an audit entry")
		}
	}
	if !slices.Equal(current(), before) {
		t.Fatal("failed audit left a changed default, plan or workspace limit")
	}
}

func TestPostQuotaRetryGate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := new(Service)
		unlock, err := s.lockPostRetry(t.Context(), "one")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		waiter := make(chan error, 1)
		go func() {
			_, err := s.lockPostRetry(ctx, "one")
			waiter <- err
		}()
		synctest.Wait()
		select {
		case <-waiter:
			t.Fatal("another retry entered the same workspace")
		default:
		}
		other, err := s.lockPostRetry(t.Context(), "two")
		if err != nil {
			t.Fatal(err)
		}
		other()
		cancel()
		if err := <-waiter; err != context.Canceled {
			t.Fatalf("canceled waiter: %v", err)
		}
		unlock()
		for _, key := range []string{"one", "two"} {
			if _, found := s.postRetries.Load(key); found {
				t.Fatalf("idle gate retained for %s", key)
			}
		}
	})
}
