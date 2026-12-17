//go:build integration

package zapx

import (
	"context"
	"os"
	"testing"
	"time"
)

// Run with: ZAPX_TOKEN=... [ZAPX_ENDPOINT=...] go test -tags integration -run Integration ./zapx/
// Read-only.
func TestIntegrationReadOnly(t *testing.T) {
	token := os.Getenv("ZAPX_TOKEN")
	if token == "" {
		t.Skip("ZAPX_TOKEN not set")
	}
	endpoint := os.Getenv("ZAPX_ENDPOINT")
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	c := NewClient(WithToken(token), WithEndpoint(endpoint))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	me, err := c.Account.Me(ctx)
	if err != nil {
		t.Fatalf("me: %v", err)
	}
	t.Logf("token %q, %d account permissions", me.Token.Name, len(me.Token.AccountPermissions))

	if _, err := c.Account.Services(ctx, ""); err != nil {
		t.Fatalf("services: %v", err)
	}
	cat, err := c.Catalog.Plans(ctx, ProductVServer, "")
	if err != nil || len(cat.Plans) == 0 {
		t.Fatalf("plans: %v (%d)", err, len(cat.Plans))
	}
	if regions, err := c.Catalog.Regions(ctx, ProductVServer); err != nil || len(regions) == 0 {
		t.Fatalf("regions: %v", err)
	}
	if tpls, err := c.Catalog.VServerTemplates(ctx); err != nil || len(tpls) == 0 {
		t.Fatalf("templates: %v", err)
	}
	list, err := c.VServers.List(ctx)
	if err != nil {
		t.Fatalf("vservers: %v", err)
	}
	for _, v := range list {
		if _, err := c.VServers.Get(ctx, v.ID); err != nil {
			t.Errorf("get %s: %v", v.ID, err)
		}
		if _, err := c.Firewall.Get(ctx, v.ID); err != nil {
			t.Errorf("firewall %s: %v", v.ID, err)
		}
		if _, err := c.VServers.Billing(ctx, v.ID); err != nil {
			t.Errorf("billing %s: %v", v.ID, err)
		}
	}
	if _, err := c.VServers.Get(ctx, "cmxdoesnotexist0000000000"); !IsNotFound(err) {
		t.Errorf("expected 404, got %v", err)
	}
}
