package zapx

import (
	"context"
	"fmt"
	"strings"
)

// VServer states reported by the API.
const (
	VServerRunning      = "running"
	VServerStopped      = "stopped"
	VServerInstalling   = "installing"
	VServerReinstalling = "reinstalling"
	VServerError        = "error"
	VServerSuspended    = "suspended"
)

// VServer is a virtual server.
type VServer struct {
	ID        string  `json:"id"`
	NumericID int64   `json:"numericId"`
	Name      string  `json:"name"`
	Status    string  `json:"status"`
	Template  *string `json:"template"`
	// TemplateID is the id of the installed OS template.
	TemplateID        *string `json:"templateId"`
	OSType            *string `json:"osType"`
	IsWindows         *bool   `json:"isWindows"`
	Region            *string `json:"region"`
	RegionDisplayName *string `json:"regionDisplayName"`
	// RegionSlug is the region as used in orders.
	RegionSlug *string `json:"regionSlug"`
	// PlanSlug is the booked plan as used in orders. It is nil when the booked
	// price is no longer sold or the resources differ from the plan.
	PlanSlug *string `json:"planSlug"`
	// BillingCycleSlug is the booked billing cycle as used in orders.
	BillingCycleSlug *string `json:"billingCycleSlug"`
	PrimaryIP        *string `json:"primaryIp"`
	IPv6Prefix       *string `json:"ipv6Prefix"`
	IPv6Address      *string `json:"ipv6Address"`
	Source           string  `json:"source"`
	OwnerName        *string `json:"ownerName"`
	CreatedAt        string  `json:"createdAt"`
}

// Billing is the billing state of a service.
type Billing struct {
	ServiceType  string               `json:"serviceType"`
	ServiceID    string               `json:"serviceId"`
	BillingModel string               `json:"billingModel"`
	Subscription *BillingSubscription `json:"subscription"`
	AutoRenew    bool                 `json:"autoRenew"`
	Cancellation BillingCancellation  `json:"cancellation"`
	// NoticePeriodDays: a cancellation after the deadline ends the following term.
	NoticePeriodDays *int                     `json:"noticePeriodDays"`
	Actions          map[string]BillingAction `json:"actions"`
}

// BillingSubscription is the current term.
type BillingSubscription struct {
	ID                 string  `json:"id"`
	Status             string  `json:"status"`
	CurrentPeriodStart *string `json:"currentPeriodStart"`
	CurrentPeriodEnd   *string `json:"currentPeriodEnd"`
	Paused             bool    `json:"paused"`
}

// BillingCancellation tells whether a cancellation is pending.
type BillingCancellation struct {
	Pending     bool    `json:"pending"`
	EffectiveAt *string `json:"effectiveAt"`
}

// BillingAction tells whether a billing action is available.
type BillingAction struct {
	Available *bool  `json:"available,omitempty"`
	Supported *bool  `json:"supported,omitempty"`
	Code      string `json:"code,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// CancelOptions are optional fields of a cancellation.
type CancelOptions struct {
	Rating   int    // 1-5, 0 = none
	Feedback string // why the service is cancelled
}

// VServerService manages vServers.
type VServerService struct{ c *Client }

// List returns all vServers the token can see.
func (s *VServerService) List(ctx context.Context) ([]VServer, error) {
	var out struct {
		VServers []VServer `json:"vservers"`
	}
	if _, err := s.c.do(ctx, "GET", "/vservers", nil, &out); err != nil {
		return nil, err
	}
	return out.VServers, nil
}

// Get returns one vServer.
func (s *VServerService) Get(ctx context.Context, id string) (*VServer, error) {
	var out struct {
		VServer VServer `json:"vserver"`
	}
	if _, err := s.c.do(ctx, "GET", "/vservers/"+pathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out.VServer, nil
}

// GetByIDOrName resolves a vServer by id, numeric dashboard id or exact name.
func (s *VServerService) GetByIDOrName(ctx context.Context, ref string) (*VServer, error) {
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	var hits []VServer
	for _, v := range list {
		if v.ID == ref || fmt.Sprint(v.NumericID) == ref {
			return &v, nil
		}
		if strings.EqualFold(v.Name, ref) {
			hits = append(hits, v)
		}
	}
	switch len(hits) {
	case 1:
		return &hits[0], nil
	case 0:
		return nil, fmt.Errorf("zapx: no vServer with id or name %q", ref)
	}
	return nil, fmt.Errorf("zapx: %d vServers are named %q, use the id", len(hits), ref)
}

// Rename changes the display name (2-80 characters).
func (s *VServerService) Rename(ctx context.Context, id, name string) error {
	_, err := s.c.do(ctx, "PATCH", "/vservers/"+pathEscape(id), map[string]string{"name": name}, nil)
	return err
}

func (s *VServerService) action(ctx context.Context, id, action string, body any) (*Operation, error) {
	var out operationEnvelope
	if _, err := s.c.do(ctx, "POST", "/vservers/"+pathEscape(id)+"/"+action, body, &out); err != nil {
		return nil, err
	}
	return out.Operation, nil
}

// Start starts the vServer. The returned operation can be awaited with Jobs.Wait.
func (s *VServerService) Start(ctx context.Context, id string) (*Operation, error) {
	return s.action(ctx, id, "start", nil)
}

// Stop stops the vServer.
func (s *VServerService) Stop(ctx context.Context, id string) (*Operation, error) {
	return s.action(ctx, id, "stop", nil)
}

// Restart restarts the vServer.
func (s *VServerService) Restart(ctx context.Context, id string) (*Operation, error) {
	return s.action(ctx, id, "restart", nil)
}

// ReinstallOptions are the options of a reinstall.
type ReinstallOptions struct {
	// TemplateID is the OS template to install; empty keeps the current one.
	TemplateID string
	// ResetFirewall removes all firewall rules and IP sets and sets both
	// policies to ACCEPT. By default the firewall is kept: rules, IP sets and
	// options are restored before the new installation boots.
	ResetFirewall bool
}

// Reinstall reinstalls the OS. All data on the disk and all snapshots are
// lost. The firewall is kept unless opts.ResetFirewall is set. The operation
// is finished when the server has left the state reinstalling.
func (s *VServerService) Reinstall(ctx context.Context, id string, opts ReinstallOptions) (*Operation, error) {
	body := map[string]any{"confirm": true, "keepFirewall": !opts.ResetFirewall}
	if opts.TemplateID != "" {
		body["templateId"] = opts.TemplateID
	}
	return s.action(ctx, id, "reinstall", body)
}

// EnableRescue boots the rescue system.
func (s *VServerService) EnableRescue(ctx context.Context, id string) (*Operation, error) {
	return s.action(ctx, id, "rescue/enable", map[string]any{"confirm": true})
}

// DisableRescue leaves the rescue system.
func (s *VServerService) DisableRescue(ctx context.Context, id string) (*Operation, error) {
	return s.action(ctx, id, "rescue/disable", map[string]any{"confirm": true})
}

// Billing returns the billing state (term, cancellation, available actions).
func (s *VServerService) Billing(ctx context.Context, id string) (*Billing, error) {
	var out struct {
		Billing Billing `json:"billing"`
	}
	if _, err := s.c.do(ctx, "GET", "/vservers/"+pathEscape(id)+"/billing", nil, &out); err != nil {
		return nil, err
	}
	return &out.Billing, nil
}

// Cancel cancels the vServer at the end of its term (there is no immediate
// deletion). Billing.Cancellation.EffectiveAt names the end date.
func (s *VServerService) Cancel(ctx context.Context, id string, opts *CancelOptions) (*Billing, error) {
	body := map[string]any{"confirm": true}
	if opts != nil {
		if opts.Rating > 0 {
			body["rating"] = opts.Rating
		}
		if opts.Feedback != "" {
			body["feedback"] = opts.Feedback
		}
	}
	var out struct {
		Billing Billing `json:"billing"`
	}
	if _, err := s.c.do(ctx, "POST", "/vservers/"+pathEscape(id)+"/billing/cancel", body, &out); err != nil {
		return nil, err
	}
	return &out.Billing, nil
}

// RevokeCancellation withdraws a pending cancellation.
func (s *VServerService) RevokeCancellation(ctx context.Context, id string) (*Billing, error) {
	var out struct {
		Billing Billing `json:"billing"`
	}
	if _, err := s.c.do(ctx, "POST", "/vservers/"+pathEscape(id)+"/billing/revoke-cancellation", map[string]any{"confirm": true}, &out); err != nil {
		return nil, err
	}
	return &out.Billing, nil
}

// WaitForStatus polls until the vServer has one of the given states. The
// state "error" ends the wait with an error unless it is requested.
func (s *VServerService) WaitForStatus(ctx context.Context, id string, states ...string) (*VServer, error) {
	for {
		v, err := s.Get(ctx, id)
		if err != nil && !IsNotFound(err) {
			return v, err
		}
		if v != nil {
			for _, st := range states {
				if v.Status == st {
					return v, nil
				}
			}
			if v.Status == VServerError {
				return v, fmt.Errorf("zapx: vServer %s is in state %q", id, v.Status)
			}
		}
		if err := sleepCtx(ctx, s.c.pollInterval); err != nil {
			st := "unknown"
			if v != nil {
				st = v.Status
			}
			return v, fmt.Errorf("zapx: waiting for vServer %s (state %q): %w", id, st, err)
		}
	}
}

// WaitUntilSettled waits until the vServer left the states installing and
// reinstalling. Operations already wait for this; use it when a change was
// started elsewhere, e.g. in the dashboard.
func (s *VServerService) WaitUntilSettled(ctx context.Context, id string) (*VServer, error) {
	for {
		v, err := s.Get(ctx, id)
		if err != nil {
			return v, err
		}
		if v.Status == VServerError {
			return v, fmt.Errorf("zapx: vServer %s is in state %q", id, v.Status)
		}
		if v.Status != VServerInstalling && v.Status != VServerReinstalling {
			return v, nil
		}
		if err := sleepCtx(ctx, s.c.pollInterval); err != nil {
			return v, fmt.Errorf("zapx: waiting for vServer %s (state %q): %w", id, v.Status, err)
		}
	}
}

// WaitUntilReady waits until a freshly ordered or reinstalled vServer is
// running and has its primary IP.
func (s *VServerService) WaitUntilReady(ctx context.Context, id string) (*VServer, error) {
	for {
		v, err := s.WaitForStatus(ctx, id, VServerRunning)
		if err != nil {
			return v, err
		}
		if v.PrimaryIP != nil && *v.PrimaryIP != "" {
			return v, nil
		}
		if err := sleepCtx(ctx, s.c.pollInterval); err != nil {
			return v, err
		}
	}
}

// CreateFromOrder places a vServer order, waits for the vServer to exist and
// to be running. It returns the order result even when waiting fails, so the
// caller can resume with Orders.WaitForResource.
func (s *VServerService) CreateFromOrder(ctx context.Context, req OrderRequest, idempotencyKey string) (*VServer, *OrderResult, error) {
	if req.ProductSlug == "" {
		req.ProductSlug = ProductVServer
	}
	res, err := s.c.Orders.Create(ctx, req, idempotencyKey)
	if err != nil {
		return nil, res, err
	}
	id, _, err := s.c.Orders.WaitForResource(ctx, res.OrderID, "vserver")
	if err != nil {
		return nil, res, err
	}
	v, err := s.WaitUntilReady(ctx, id)
	return v, res, err
}

// VServerConfig is the readable configuration of a vServer (GET /vservers/{id}/config).
type VServerConfig struct {
	Hostname  string `json:"hostname"`
	Resources struct {
		Cores         *int `json:"cores"`
		MemoryMB      *int `json:"memoryMb"`
		DiskGB        *int `json:"diskGb"`
		BandwidthMbps *int `json:"bandwidthMbps"`
	} `json:"resources"`
	Template struct {
		DisplayName string `json:"displayName"`
		OSType      string `json:"ostype"`
		IsWindows   bool   `json:"isWindows"`
	} `json:"template"`
	Network struct {
		PrimaryIP string `json:"primaryIp"`
		DNSServer string `json:"dnsServer"`
	} `json:"network"`
	Features struct {
		CloudInitEnabled   bool `json:"cloudInitEnabled"`
		SSHPasswordEnabled bool `json:"sshPasswordEnabled"`
		RescueEnabled      bool `json:"rescueEnabled"`
		BallooningDisabled bool `json:"ballooningDisabled"`
	} `json:"features"`
	BootOrder string `json:"bootOrder"`
}

// Config returns hostname, resources, template and feature flags.
func (s *VServerService) Config(ctx context.Context, id string) (*VServerConfig, error) {
	var out struct {
		Config VServerConfig `json:"config"`
	}
	if _, err := s.c.do(ctx, "GET", "/vservers/"+pathEscape(id)+"/config", nil, &out); err != nil {
		return nil, err
	}
	return &out.Config, nil
}

// VServerConfigPatch holds the changeable settings of PATCH /vservers/{id}/config.
// Nil fields are left unchanged.
type VServerConfigPatch struct {
	Hostname           *string `json:"hostname,omitempty"`
	DNSServer          *string `json:"dnsServer,omitempty"`
	BallooningDisabled *bool   `json:"ballooningDisabled,omitempty"`
	SSHPasswordEnabled *bool   `json:"sshPasswordEnabled,omitempty"`
}

// UpdateConfig changes hostname, DNS servers, ballooning or SSH password login.
// Requires vserver.config.write (sshPasswordEnabled also vserver.access.manage).
// Some changes only take effect with the next start of the VM.
func (s *VServerService) UpdateConfig(ctx context.Context, id string, patch VServerConfigPatch) error {
	_, err := s.c.do(ctx, "PATCH", "/vservers/"+pathEscape(id)+"/config", patch, nil)
	return err
}
