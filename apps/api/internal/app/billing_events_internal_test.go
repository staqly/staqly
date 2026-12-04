package app

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/staqly/staqly/apps/api/internal/db"
)

// Was a bug: the dev stack's Stripe listener (compose.dev.yml) forwarded fewer events than HandleStripeWebhook
// handles, so a refund kept its bought posts there and nobody saw why. The listener forwards exactly the events
// the handler has a case for: add a case, add it there (and to the production endpoint's list).
func TestDevStripeListenerForwardsHandledEvents(t *testing.T) {
	src, err := parser.ParseFile(token.NewFileSet(), "billing.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var handled []string
	ast.Inspect(src, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok {
			return true
		}
		if fn.Name.Name != "HandleStripeWebhook" {
			return false
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			if tag, ok := sw.Tag.(*ast.SelectorExpr); !ok || tag.Sel.Name != "Type" { // switch ev.Type
				return true
			}
			for _, c := range sw.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					if lit, ok := e.(*ast.BasicLit); ok {
						if v, err := strconv.Unquote(lit.Value); err == nil {
							handled = append(handled, v)
						}
					}
				}
			}
			return false
		})
		return false
	})
	if len(handled) < 5 {
		t.Fatalf("HandleStripeWebhook's events were not found: %v", handled)
	}
	compose, err := os.ReadFile("../../../../compose.dev.yml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`--events (\S+)`).FindSubmatch(compose)
	if m == nil {
		t.Fatal("compose.dev.yml: no stripe listen --events")
	}
	forwarded := strings.Split(string(m[1]), ",")
	slices.Sort(handled)
	slices.Sort(forwarded)
	if !slices.Equal(handled, forwarded) {
		t.Fatalf("compose.dev.yml forwards\n  %v\nHandleStripeWebhook handles\n  %v", forwarded, handled)
	}
}

func TestCreditReversalAndDisputeAreWorkspaceScoped(t *testing.T) {
	s, p, _ := publishTest(t)
	ctx := context.Background()
	_, err := s.Q.InsertCreditGrant(ctx, db.InsertCreditGrantParams{ID: "crg_scoped", WorkspaceID: p.WorkspaceID, Provider: ProviderX, Units: 200, Source: "stripe:cs_1", ExpiresAt: s.now(), CreatedAt: s.now()})
	if err != nil {
		t.Fatal(err)
	}
	cs := creditSession{ID: "cs_1", ClientReferenceID: "different-workspace", Metadata: map[string]string{"staqly_posts": "200"}}
	if err := s.revokeCredits(ctx, s.Q, cs, 10, 10, "charge.refunded"); err != nil {
		t.Fatal(err)
	}
	var units int
	if err := s.DB.QueryRow("SELECT units FROM credit_grants WHERE workspace_id = ? AND id = ?", p.WorkspaceID, "crg_scoped").Scan(&units); err != nil || units != 200 {
		t.Fatalf("units = %d, %v", units, err)
	}
	_, err = s.Q.InsertBillingDispute(ctx, db.InsertBillingDisputeParams{ID: "dp_1", WorkspaceID: p.WorkspaceID, Status: "needs_response", UpdatedAt: s.now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Q.SetBillingDisputeStatus(ctx, db.SetBillingDisputeStatusParams{ID: "dp_1", WorkspaceID: "different-workspace", Status: "lost", UpdatedAt: s.now()}); err != nil {
		t.Fatal(err)
	}
	if open, err := s.Q.CountOpenDisputes(ctx, p.WorkspaceID); err != nil || open != 1 {
		t.Fatalf("open disputes = %d, %v", open, err)
	}
}

func TestCreditsExpireWithPlanInsteadOfLongestAddon(t *testing.T) {
	end := time.Now().Add(30 * 24 * time.Hour).Truncate(time.Second)
	s, p, _ := adminStripeTest(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"status":"active","items":{"data":[
			{"price":{"lookup_key":"staqly_addon_pack_year"},"current_period_end":%d},
			{"price":{"lookup_key":"staqly_plus_month"},"current_period_end":%d}]}}`,
			end.Add(300*24*time.Hour).Unix(), end.Unix())
	})
	if _, err := s.DB.Exec("UPDATE workspaces SET stripe_subscription_id = ?, subscription_status = ? WHERE id = ?", "sub_1", "active", p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if got := s.creditsExpiry(context.Background(), p.WorkspaceID); got != formatTime(end) {
		t.Fatalf("expiry = %s, want %s", got, formatTime(end))
	}
}
