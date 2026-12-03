package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"
)

// fakeList answers a Stripe list of n objects ("<prefix>_<i>", newest first) page by page, as Stripe does:
// at most limit per page, starting after the given id, has_more while some are left.
func fakeList(w http.ResponseWriter, r *http.Request, prefix string, n int, object func(id string) map[string]any) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	start := 0
	if after := r.URL.Query().Get("starting_after"); after != "" {
		fmt.Sscanf(after, prefix+"_%d", &start)
		start++
	}
	data := []map[string]any{}
	for i := start; i < n && len(data) < limit; i++ {
		data = append(data, object(fmt.Sprintf("%s_%d", prefix, i)))
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "has_more": start+len(data) < n})
}

// A subscription with more items than Stripe embeds (10): the plan's item is the 12th, and an add-on the 11th.
func TestSubscriptionItemsPastTheFirstTen(t *testing.T) {
	item := func(id string) map[string]any {
		price := map[string]any{"id": "price_" + id, "lookup_key": "staqly_addon_other" + id + "_month", "recurring": map[string]any{"interval": "month"}}
		switch id {
		case "si_10":
			price["lookup_key"] = "staqly_addon_white_label_month"
		case "si_11":
			price = map[string]any{"id": "price_plan", "lookup_key": "staqly_pro_year", "metadata": map[string]any{"staqly_plan": "pro"},
				"recurring": map[string]any{"interval": "year"}}
		}
		return map[string]any{"id": id, "quantity": 3, "price": price}
	}
	s, _, _ := adminStripeTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/subscriptions/sub_1":
			embedded := []map[string]any{}
			for i := range 10 {
				embedded = append(embedded, item(fmt.Sprintf("si_%d", i)))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "sub_1", "status": "active",
				"items": map[string]any{"data": embedded, "has_more": true}})
		case "/v1/subscription_items":
			if r.URL.Query().Get("subscription") != "sub_1" {
				t.Errorf("items of %q", r.URL.Query().Get("subscription"))
			}
			fakeList(w, r, "si", 12, item)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	var sub stripeSubscription
	if err := s.stripe(context.Background(), "GET", "/v1/subscriptions/sub_1", nil, &sub); err != nil {
		t.Fatal(err)
	}
	if len(sub.Items.Data) != 12 || sub.Items.HasMore {
		t.Fatalf("items %d, has_more %v", len(sub.Items.Data), sub.Items.HasMore)
	}
	if i, ok := s.planItem(sub); !ok || sub.Items.Data[i].ID != "si_11" {
		t.Errorf("plan item %v %v", i, ok)
	}
	if id, ok := addonItem(sub, "white_label"); !ok || id != "si_10" {
		t.Errorf("add-on item %q %v", id, ok)
	}
	if s.subscriptionInterval(sub) != IntervalYear {
		t.Errorf("interval %s", s.subscriptionInterval(sub))
	}

	// Embedded in a larger struct (the pending payment's read), the items are completed too.
	var wrapped struct {
		stripeSubscription
		PendingUpdate *stripePendingUpdate `json:"pending_update"`
	}
	if err := s.stripe(context.Background(), "GET", "/v1/subscriptions/sub_1", nil, &wrapped); err != nil {
		t.Fatal(err)
	}
	if len(wrapped.Items.Data) != 12 {
		t.Errorf("embedded: items %d", len(wrapped.Items.Data))
	}
}

// stripeListAll follows has_more across pages and stops on a list that never ends.
func TestStripeListAllPages(t *testing.T) {
	calls := 0
	s, _, _ := adminStripeTest(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/v1/products":
			if r.URL.Query().Get("active") != "true" {
				t.Errorf("query %v", r.URL.Query())
			}
			fakeList(w, r, "prod", 250, func(id string) map[string]any { return map[string]any{"id": id} })
		case "/v1/endless":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"id": "x_" + strconv.Itoa(calls)}}, "has_more": true})
		}
	})
	type obj struct {
		ID string `json:"id"`
	}
	id := func(o obj) string { return o.ID }
	got, err := stripeListAll(context.Background(), s, "/v1/products", map[string][]string{"active": {"true"}}, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 250 || got[0].ID != "prod_0" || got[249].ID != "prod_249" || calls != 3 {
		t.Fatalf("%d objects in %d calls", len(got), calls)
	}
	if _, err := stripeListAll(context.Background(), s, "/v1/endless", nil, id); err == nil {
		t.Fatal("an endless list must stop")
	}
}
