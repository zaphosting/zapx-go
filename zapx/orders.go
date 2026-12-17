package zapx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Billing cycle slugs accepted by orders.
const (
	BillingCycle3Day       = "3-day"
	BillingCycleMonthly    = "monthly"
	BillingCycleQuarterly  = "quarterly"
	BillingCycleSemiAnnual = "semi-annual"
	BillingCycleAnnual     = "annual"
)

// OrderRequest is the body of POST /orders and /orders/preview.
type OrderRequest struct {
	ProductSlug      string             `json:"productSlug"`
	PlanSlug         string             `json:"planSlug,omitempty"`
	BillingCycleSlug string             `json:"billingCycleSlug"`
	GameSlug         string             `json:"gameSlug,omitempty"`
	RegionSlug       string             `json:"regionSlug,omitempty"`
	ResourceConfig   map[string]float64 `json:"resourceConfig,omitempty"`
	PurchaseMode     string             `json:"purchaseMode,omitempty"`
	Options          *OrderOptions      `json:"options,omitempty"`
	// Configuration holds product-specific settings. vServer: "templateId"
	// (required), optional "hostname" and "name".
	Configuration map[string]any  `json:"configuration,omitempty"`
	Domains       json.RawMessage `json:"domains,omitempty"`
	Reseller      *OrderReseller  `json:"reseller,omitempty"`
	// RequestImmediateStart is the customer's declaration ImmediateStartDeclaration.
	// Paid orders of consumers with a right of withdrawal need it; without it
	// Create fails with ErrorCodeImmediateStartRequired and nothing is charged.
	// Only set it when the customer agreed. Preview does not check it.
	RequestImmediateStart bool `json:"requestImmediateStart,omitempty"`
}

// ImmediateStartDeclaration is what OrderRequest.RequestImmediateStart declares
// (right of withdrawal, § 357a (2) BGB).
const ImmediateStartDeclaration = "I expressly request that ZAP-Hosting starts the service right away, and I know that if I withdraw, " +
	"I owe compensation for the days used, unless my one-time money-back guarantee applies."

// OrderOptions are optional order options.
type OrderOptions struct {
	DedicatedIPCount *int            `json:"dedicatedIpCount,omitempty"`
	CouponCode       string          `json:"couponCode,omitempty"`
	DomainAttachment json.RawMessage `json:"domainAttachment,omitempty"`
}

// OrderReseller assigns the ordered service to an end customer (reseller accounts).
type OrderReseller struct {
	CustomerID        string `json:"customerId"`
	ExternalServiceID string `json:"externalServiceId,omitempty"`
}

// VServerOrder builds an OrderRequest for a vServer.
func VServerOrder(planSlug, billingCycle, regionSlug, templateID, name, hostname string) OrderRequest {
	cfg := map[string]any{"templateId": templateID}
	if name != "" {
		cfg["name"] = name
	}
	if hostname != "" {
		cfg["hostname"] = hostname
	}
	return OrderRequest{ProductSlug: ProductVServer, PlanSlug: planSlug, BillingCycleSlug: billingCycle, RegionSlug: regionSlug, Configuration: cfg}
}

// BlockingReason explains why an order cannot be placed.
type BlockingReason struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Extra   map[string]any `json:"-"`
}

// UnmarshalJSON keeps unknown fields in Extra.
func (b *BlockingReason) UnmarshalJSON(data []byte) error {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		var s string
		if json.Unmarshal(data, &s) == nil {
			b.Code = s
			return nil
		}
		return err
	}
	if v, ok := m["code"].(string); ok {
		b.Code = v
	}
	for _, k := range []string{"message", "reason", "error"} {
		if v, ok := m[k].(string); ok && b.Message == "" {
			b.Message = v
		}
	}
	b.Extra = m
	return nil
}

func (b BlockingReason) String() string {
	if b.Message != "" {
		return b.Code + ": " + b.Message
	}
	return b.Code
}

// OrderPreview is the result of POST /orders/preview.
type OrderPreview struct {
	Allowed            bool             `json:"allowed"`
	BlockingReasons    []BlockingReason `json:"blockingReasons"`
	Flow               string           `json:"flow"`
	Currency           string           `json:"currency"`
	SubtotalCents      int64            `json:"subtotalCents"`
	DiscountCents      int64            `json:"discountCents"`
	TotalCents         int64            `json:"totalCents"`
	NetCents           *int64           `json:"netCents"`
	TaxCents           *int64           `json:"taxCents"`
	TaxRatePercent     *float64         `json:"taxRatePercent"`
	TaxCountry         *string          `json:"taxCountry"`
	PriceBasis         *string          `json:"priceBasis"`
	OwedBalanceCents   *int64           `json:"owedBalanceCents"`
	CreditAppliedCents *int64           `json:"creditAppliedCents"`
	Lines              []PreviewLine    `json:"lines"`
	RecurringNote      *string          `json:"recurringNote"`
}

// PreviewLine is one price line of a preview.
type PreviewLine struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	AmountCents int64  `json:"amountCents"`
	Kind        string `json:"kind"`
}

// OrderResult is the response of POST /orders.
type OrderResult struct {
	Flow            string  `json:"flow"`
	OrderID         string  `json:"orderId"`
	ProductOrderID  string  `json:"productOrderId"`
	BatchID         *string `json:"batchId"`
	DomainOrderID   *string `json:"domainOrderId"`
	StripeInvoiceID *string `json:"stripeInvoiceId"`
	Status          string  `json:"status"`
	// ClientSecret is set when the payment needs customer action (SCA) in the
	// browser; the API cannot complete such an order.
	ClientSecret       *string `json:"clientSecret"`
	DomainPaymentError *string `json:"domainPaymentError"`
	// IdempotencyKey is the key that was sent with the request.
	IdempotencyKey string `json:"-"`
}

// Order is the state of an order (GET /orders/{id}).
type Order struct {
	ID             string   `json:"id"`
	OrderNumber    int64    `json:"orderNumber"`
	Status         string   `json:"status"`
	Type           string   `json:"type"`
	TotalCents     int64    `json:"totalCents"`
	SubtotalCents  int64    `json:"subtotalCents"`
	TaxCents       int64    `json:"taxCents"`
	TaxRatePercent *float64 `json:"taxRatePercent"`
	TaxCountry     *string  `json:"taxCountry"`
	PriceBasis     string   `json:"priceBasis"`
	Currency       string   `json:"currency"`
	// BillingCycleSlug is only set in order lists.
	BillingCycleSlug *string     `json:"billingCycleSlug"`
	StripeInvoiceID  *string     `json:"stripeInvoiceId"`
	CreatedAt        string      `json:"createdAt"`
	UpdatedAt        string      `json:"updatedAt"`
	Items            []OrderItem `json:"items"`
}

// OrderItem links an order to the created resource.
type OrderItem struct {
	ID           string  `json:"id"`
	Description  string  `json:"description"`
	ResourceType string  `json:"resourceType"`
	ResourceID   *string `json:"resourceId"`
}

// Failed reports whether the order reached a state it cannot recover from by waiting.
func (o *Order) Failed() bool {
	switch strings.ToLower(o.Status) {
	case "failed", "canceled", "cancelled", "expired", "refunded", "incomplete", "requires_action":
		return true
	}
	return false
}

// ResourceID returns the id of the first item with the given resource type
// ("vserver", "gameserver", ...) or "" when it does not exist yet.
func (o *Order) ResourceID(resourceType string) string {
	for _, it := range o.Items {
		if it.ResourceID != nil && *it.ResourceID != "" && (resourceType == "" || strings.EqualFold(it.ResourceType, resourceType)) {
			return *it.ResourceID
		}
	}
	return ""
}

// OrderService places and tracks orders.
type OrderService struct{ c *Client }

// Preview prices an order and lists blockers without charging anything.
func (s *OrderService) Preview(ctx context.Context, req OrderRequest) (*OrderPreview, error) {
	var out struct {
		Preview OrderPreview `json:"preview"`
	}
	if _, err := s.c.do(ctx, "POST", "/orders/preview", req, &out); err != nil {
		return nil, err
	}
	return &out.Preview, nil
}

// Create places an order and charges the account's default payment method.
// idempotencyKey makes retries safe (a retry returns the first order); when
// empty, a random key is generated and returned in OrderResult.IdempotencyKey.
// Requires orders.create.
func (s *OrderService) Create(ctx context.Context, req OrderRequest, idempotencyKey string) (*OrderResult, error) {
	if idempotencyKey == "" {
		idempotencyKey = NewIdempotencyKey()
	}
	var out struct {
		Order OrderResult `json:"order"`
	}
	if _, err := s.c.do(ctx, "POST", "/orders", req, &out, withIdempotencyKey(idempotencyKey)); err != nil {
		return nil, err
	}
	out.Order.IdempotencyKey = idempotencyKey
	if out.Order.ClientSecret != nil && *out.Order.ClientSecret != "" {
		return &out.Order, fmt.Errorf("zapx: order %s needs payment confirmation in the browser (status %s)", out.Order.OrderID, out.Order.Status)
	}
	return &out.Order, nil
}

// Get returns the payment and provisioning state of an order.
func (s *OrderService) Get(ctx context.Context, orderID string) (*Order, error) {
	var out struct {
		Order Order `json:"order"`
	}
	if _, err := s.c.do(ctx, "GET", "/orders/"+pathEscape(orderID), nil, &out); err != nil {
		return nil, err
	}
	return &out.Order, nil
}

// OrderListOptions select a page of the order list.
type OrderListOptions struct {
	Limit  int    // 1-100; 0 uses the API default (25)
	Cursor string // OrderPage.NextCursor of the previous page
}

// OrderPage is one page of orders, newest first.
type OrderPage struct {
	Orders     []Order `json:"orders"`
	NextCursor *string `json:"nextCursor"` // nil on the last page
}

// List returns one page of the account's orders, newest first. Items are
// listed once their resource exists. Requires orders.view.
func (s *OrderService) List(ctx context.Context, opts *OrderListOptions) (*OrderPage, error) {
	q := url.Values{}
	if opts != nil {
		if opts.Limit != 0 {
			q.Set("limit", strconv.Itoa(opts.Limit))
		}
		if opts.Cursor != "" {
			q.Set("cursor", opts.Cursor)
		}
	}
	var out OrderPage
	if _, err := s.c.do(ctx, "GET", "/orders", nil, &out, withQuery(q)); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListAll follows all pages of List.
func (s *OrderService) ListAll(ctx context.Context) ([]Order, error) {
	var all []Order
	opts := &OrderListOptions{Limit: 100}
	for {
		p, err := s.List(ctx, opts)
		if err != nil {
			return all, err
		}
		all = append(all, p.Orders...)
		if p.NextCursor == nil || *p.NextCursor == "" || *p.NextCursor == opts.Cursor {
			return all, nil
		}
		opts.Cursor = *p.NextCursor
	}
}

// WaitForResource polls the order until an item of resourceType has a
// resource id and returns it. Use a context deadline to limit the wait.
func (s *OrderService) WaitForResource(ctx context.Context, orderID, resourceType string) (string, *Order, error) {
	for {
		o, err := s.Get(ctx, orderID)
		if err != nil {
			return "", o, err
		}
		if id := o.ResourceID(resourceType); id != "" {
			return id, o, nil
		}
		if o.Failed() {
			return "", o, fmt.Errorf("zapx: order %s ended with status %q before a %s was created", orderID, o.Status, resourceType)
		}
		if err := sleepCtx(ctx, s.c.pollInterval); err != nil {
			return "", o, fmt.Errorf("zapx: waiting for order %s (status %q): %w", orderID, o.Status, err)
		}
	}
}

// NewIdempotencyKey returns a random key for Idempotency-Key headers.
func NewIdempotencyKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
