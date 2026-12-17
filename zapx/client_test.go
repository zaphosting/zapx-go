package zapx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient(
		WithToken("zapx_test"),
		WithEndpoint(srv.URL+"/api/v1/"),
		WithPollInterval(time.Millisecond),
		WithBackoff(func(int) time.Duration { return time.Millisecond }),
	)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func ok(data any) map[string]any { return map[string]any{"success": true, "data": data} }

func TestAuthHeaderAndEnvelope(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer zapx_test" {
			t.Errorf("missing bearer token")
		}
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "zapx-go/") {
			t.Errorf("unexpected user agent %q", r.Header.Get("User-Agent"))
		}
		if r.URL.Path != "/api/v1/vservers/clvs_1" {
			t.Errorf("path %s", r.URL.Path)
		}
		writeJSON(w, 200, ok(map[string]any{"vserver": map[string]any{"id": "clvs_1", "name": "web", "status": "running", "primaryIp": nil}}))
	})
	v, err := c.VServers.Get(context.Background(), "clvs_1")
	if err != nil {
		t.Fatal(err)
	}
	if v.ID != "clvs_1" || v.Status != VServerRunning || v.PrimaryIP != nil {
		t.Fatalf("unexpected %+v", v)
	}
}

func TestErrorParsing(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 409, map[string]any{"success": false, "error": "Order blocked", "code": "order_blocked",
			"details": map[string]any{"blockingReasons": []any{map[string]any{"code": "VSERVER_TEMPLATE_DISK_TOO_SMALL", "message": "too small"}}}})
	})
	_, err := c.Orders.Create(context.Background(), VServerOrder("p", "monthly", "de-egh", "t", "", ""), "k1")
	e, isAPI := AsError(err)
	if !isAPI || e.Code != ErrorCodeOrderBlocked || e.StatusCode != 409 {
		t.Fatalf("unexpected error %v", err)
	}
	rs := e.BlockingReasons()
	if len(rs) != 1 || rs[0].Code != "VSERVER_TEMPLATE_DISK_TOO_SMALL" || rs[0].Message != "too small" {
		t.Fatalf("blocking reasons %+v", rs)
	}
	if !IsErrorCode(err, ErrorCodeOrderBlocked) || IsNotFound(err) {
		t.Fatal("helpers")
	}
}

func TestRetryOn429WithRetryAfter(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) < 3 {
			w.Header().Set("Retry-After", "0")
			writeJSON(w, 429, map[string]any{"success": false, "error": "slow down", "code": "api_rate_limited"})
			return
		}
		writeJSON(w, 200, ok(map[string]any{"vservers": []any{}}))
	})
	if _, err := c.VServers.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("requests %d, want 3", n)
	}
}

func TestNoRetryForUnsafePostOn502(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(502)
		_, _ = io.WriteString(w, "<html>bad gateway</html>")
	})
	_, err := c.VServers.Start(context.Background(), "clvs_1")
	if e, ok := AsError(err); !ok || e.StatusCode != 502 || e.Message != "Bad Gateway" {
		t.Fatalf("unexpected %v", err)
	}
	if n != 1 {
		t.Fatalf("POST without idempotency key retried %d times", n)
	}
}

func TestOrderRetriesWithSameIdempotencyKey(t *testing.T) {
	var keys []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		if len(keys) == 1 {
			w.WriteHeader(503)
			return
		}
		writeJSON(w, 200, ok(map[string]any{"order": map[string]any{"orderId": "clord_1", "status": "active", "flow": "direct"}}))
	})
	res, err := c.Orders.Create(context.Background(), VServerOrder("p", "monthly", "de-egh", "t", "n", ""), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] || res.IdempotencyKey != keys[0] {
		t.Fatalf("keys %v result %q", keys, res.IdempotencyKey)
	}
}

func TestOrderRequestBody(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["productSlug"] != "vps" || body["planSlug"] != "vps-4gb" {
			t.Errorf("body %v", body)
		}
		cfg := body["configuration"].(map[string]any)
		if cfg["templateId"] != "tpl" || cfg["name"] != "web" {
			t.Errorf("configuration %v", cfg)
		}
		if _, has := body["resourceConfig"]; has {
			t.Errorf("empty resourceConfig must be omitted")
		}
		writeJSON(w, 200, ok(map[string]any{"preview": map[string]any{"allowed": true, "blockingReasons": []any{}, "currency": "eur", "totalCents": 579}}))
	})
	pv, err := c.Orders.Preview(context.Background(), VServerOrder("vps-4gb", "monthly", "de-egh", "tpl", "web", ""))
	if err != nil || !pv.Allowed || pv.TotalCents != 579 {
		t.Fatalf("%v %+v", err, pv)
	}
}

func TestWaitForResourceAndJobs(t *testing.T) {
	var orderCalls, jobCalls int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/orders/"):
			items := []any{map[string]any{"id": "i1", "resourceType": "vserver", "resourceId": nil}}
			if atomic.AddInt32(&orderCalls, 1) >= 2 {
				items = []any{map[string]any{"id": "i1", "resourceType": "vserver", "resourceId": "clvs_9"}}
			}
			writeJSON(w, 200, ok(map[string]any{"order": map[string]any{"id": "o1", "status": "provisioning", "items": items}}))
		case strings.HasPrefix(r.URL.Path, "/api/v1/jobs/"):
			st := "running"
			if atomic.AddInt32(&jobCalls, 1) >= 2 {
				st = "failed"
			}
			writeJSON(w, 200, ok(map[string]any{"operation": map[string]any{"id": "op1", "status": st, "action": "start", "error": "boom"}}))
		}
	})
	id, _, err := c.Orders.WaitForResource(context.Background(), "o1", "vserver")
	if err != nil || id != "clvs_9" {
		t.Fatalf("%v %q", err, id)
	}
	_, err = c.Jobs.Wait(context.Background(), &Operation{ID: "op1", Status: OperationQueued})
	if _, isOpErr := err.(*OperationError); !isOpErr || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("unexpected %v", err)
	}
}

func TestFailedOrderStopsWaiting(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, ok(map[string]any{"order": map[string]any{"id": "o1", "status": "failed", "items": []any{}}}))
	})
	if _, _, err := c.Orders.WaitForResource(context.Background(), "o1", "vserver"); err == nil || !strings.Contains(err.Error(), "failed") {
		t.Fatalf("unexpected %v", err)
	}
}

func TestNoToken(t *testing.T) {
	c := NewClient()
	if _, err := c.Account.Me(context.Background()); err != ErrNoToken {
		t.Fatalf("unexpected %v", err)
	}
}

func TestFlexBool(t *testing.T) {
	var r FirewallRule
	if err := json.Unmarshal([]byte(`{"type":"in","action":"ACCEPT","enable":1}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Enable == nil || !bool(*r.Enable) {
		t.Fatal("enable 1 not decoded")
	}
}

func TestDoerAddsAuthAndRetries(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer zapx_test" {
			t.Errorf("doer did not add token")
		}
		if atomic.AddInt32(&n, 1) == 1 {
			writeJSON(w, 429, map[string]any{"success": false, "code": "api_rate_limited", "error": "x"})
			return
		}
		writeJSON(w, 200, ok(map[string]any{}))
	})
	req, _ := http.NewRequest("GET", c.Endpoint()+"/api/v1/me", nil)
	resp, err := c.Doer().Do(req)
	if err != nil || resp.StatusCode != 200 || n != 2 {
		t.Fatalf("%v %v %d", err, resp, n)
	}
}

func TestReinstallKeepsFirewallByDefault(t *testing.T) {
	for _, reset := range []bool{false, true} {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["keepFirewall"] != !reset || body["confirm"] != true || body["templateId"] != "tpl_1" {
				t.Errorf("reset=%v: unexpected body %v", reset, body)
			}
			writeJSON(w, 202, ok(map[string]any{"operation": map[string]any{"id": "op_1", "status": "running"}}))
		})
		if _, err := c.VServers.Reinstall(context.Background(), "v1", ReinstallOptions{TemplateID: "tpl_1", ResetFirewall: reset}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOrderListPaging(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/orders" || r.URL.Query().Get("limit") != "100" {
			t.Errorf("unexpected request %s", r.URL)
		}
		if r.URL.Query().Get("cursor") == "" {
			writeJSON(w, 200, ok(map[string]any{"orders": []any{map[string]any{"id": "o2"}}, "nextCursor": "o2"}))
			return
		}
		writeJSON(w, 200, ok(map[string]any{"orders": []any{map[string]any{"id": "o1", "billingCycleSlug": "monthly"}}, "nextCursor": nil}))
	})
	all, err := c.Orders.ListAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[1].ID != "o1" || *all[1].BillingCycleSlug != BillingCycleMonthly {
		t.Fatalf("unexpected %+v", all)
	}
}

func TestSnapshotSlotsAndVServerSlugs(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/snapshots") {
			writeJSON(w, 200, ok(map[string]any{"snapshots": []any{}, "slots": map[string]any{"limit": 3, "used": 1, "remaining": 2, "canCreate": true}}))
			return
		}
		writeJSON(w, 200, ok(map[string]any{"vserver": map[string]any{"id": "v1", "planSlug": nil, "regionSlug": "eu", "templateId": "t1", "billingCycleSlug": "monthly"}}))
	})
	_, slots, err := c.Snapshots.ListWithSlots(context.Background(), "v1")
	if err != nil || slots == nil || slots.Remaining != 2 || !slots.CanCreate {
		t.Fatalf("slots %+v, %v", slots, err)
	}
	v, err := c.VServers.Get(context.Background(), "v1")
	if err != nil || v.PlanSlug != nil || *v.RegionSlug != "eu" || *v.TemplateID != "t1" || *v.BillingCycleSlug != "monthly" {
		t.Fatalf("vserver %+v, %v", v, err)
	}
}

// A full sliding window frees slots one by one, so a request may be refused
// more often than maxRetries before it succeeds.
func TestRateLimitIsBoundByTimeNotAttempts(t *testing.T) {
	var n atomic.Int32
	h := func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) <= 20 {
			writeJSON(w, 429, map[string]any{"success": false, "error": "Rate limit exceeded", "code": "api_rate_limited"})
			return
		}
		writeJSON(w, 200, ok(map[string]any{"vservers": []any{}}))
	}
	if _, err := newTestClient(t, h).VServers.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	n.Store(0)
	c := newTestClient(t, h)
	c.maxRateLimitWait = 5 * time.Millisecond
	if _, err := c.VServers.List(context.Background()); !IsErrorCode(err, ErrorCodeRateLimited) {
		t.Fatalf("expected the rate limit error after the maximum wait, got %v", err)
	}
	if got := n.Load(); got != 6 {
		t.Fatalf("expected 6 requests, got %d", got)
	}
}

func TestRequestImmediateStartIsOnlySentWhenSet(t *testing.T) {
	for _, set := range []bool{false, true} {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if v, has := body["requestImmediateStart"]; has != set || (set && v != true) {
				t.Errorf("set=%v: body %v", set, body)
			}
			if !set {
				writeJSON(w, 400, map[string]any{"success": false, "error": "send requestImmediateStart", "code": "WITHDRAWAL_EARLY_START_REQUIRED"})
				return
			}
			writeJSON(w, 200, ok(map[string]any{"order": map[string]any{"orderId": "o1", "status": "paid"}}))
		})
		req := VServerOrder("p", "monthly", "de-egh", "t", "", "")
		req.RequestImmediateStart = set
		_, err := c.Orders.Create(context.Background(), req, "k")
		if set && err != nil || !set && !IsErrorCode(err, ErrorCodeImmediateStartRequired) {
			t.Fatalf("set=%v: %v", set, err)
		}
	}
}

func TestSSHKeyWaitUntilApplied(t *testing.T) {
	var polls atomic.Int32
	states := map[string][]any{
		"k1":   {"pending", "pending", "applied"},
		"k2":   {"pending", "applied"},
		"bad":  {"pending", "failed"},
		"old":  {nil},
		"stay": {"pending"},
	}
	vsStatus := "running"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/ssh-keys") {
			writeJSON(w, 200, ok(map[string]any{"vserver": map[string]any{"id": "vs", "status": vsStatus}}))
			return
		}
		n := int(polls.Add(1)) - 1
		var list []any
		for _, id := range []string{"k1", "k2", "bad", "old", "stay"} {
			st := states[id]
			a := map[string]any{"assignmentId": "a-" + id, "sshKeyId": id, "deployState": st[min(n, len(st)-1)], "deployErrorKind": nil, "deployedAt": nil}
			if a["deployState"] == "failed" {
				a["deployErrorKind"] = "guest_unreachable"
			}
			list = append(list, a)
		}
		writeJSON(w, 200, ok(map[string]any{"sshKeys": list}))
	})
	wait := func(ids ...string) ([]SSHKeyAssignment, error) {
		polls.Store(0)
		return c.SSHKeys.WaitUntilApplied(context.Background(), "vs", ids...)
	}

	keys, err := wait("k1", "k2")
	if err != nil || len(keys) != 2 || keys[0].DeployState != SSHKeyApplied || polls.Load() != 3 {
		t.Fatalf("applied: %v %+v polls=%d", err, keys, polls.Load())
	}
	if _, err = wait("old"); err != nil || polls.Load() != 1 {
		t.Fatalf("an unknown state must not be waited for: %v polls=%d", err, polls.Load())
	}
	_, err = wait("k1", "bad")
	var de *SSHKeyDeployError
	if !errors.As(err, &de) || de.Assignment.SSHKeyID != "bad" || de.Assignment.DeployErrorKind != SSHKeyErrorGuestUnreachable || polls.Load() != 3 {
		t.Fatalf("failed key: %v polls=%d", err, polls.Load())
	}
	if _, err = wait("nope"); err == nil || !strings.Contains(err.Error(), "not assigned") {
		t.Fatalf("missing key: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err = c.SSHKeys.WaitUntilApplied(ctx, "vs", "stay"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
	vsStatus = "stopped"
	if _, err = wait("stay"); !errors.Is(err, ErrSSHKeyServerStopped) {
		t.Fatalf("stopped: %v", err)
	}
}
