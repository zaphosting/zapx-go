package zapx

import (
	"encoding/json"
	"strconv"
	"strings"
)

// FlexBool decodes true/false, 0/1, "0"/"1" and "true"/"false".
type FlexBool bool

// UnmarshalJSON implements json.Unmarshaler.
func (b *FlexBool) UnmarshalJSON(data []byte) error {
	s := strings.Trim(strings.TrimSpace(string(data)), `"`)
	switch strings.ToLower(s) {
	case "1", "true", "yes", "on":
		*b = true
	case "", "0", "false", "no", "off", "null":
		*b = false
	default:
		v, err := strconv.ParseBool(s)
		if err != nil {
			return err
		}
		*b = FlexBool(v)
	}
	return nil
}

// MarshalJSON implements json.Marshaler.
func (b FlexBool) MarshalJSON() ([]byte, error) { return json.Marshal(bool(b)) }

// Ptr returns a pointer to v. Handy for optional request fields.
func Ptr[T any](v T) *T { return &v }

// Me describes the token used for the request (GET /me).
type Me struct {
	UserID string    `json:"userId"`
	Token  TokenInfo `json:"token"`
}

// TokenInfo is the token part of Me.
type TokenInfo struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	ExpiresAt          *string        `json:"expiresAt,omitempty"`
	AccountPermissions []string       `json:"accountPermissions"`
	ServiceGrants      []ServiceGrant `json:"serviceGrants"`
	TypeGrants         []TypeGrant    `json:"typeGrants"`
}

// ServiceGrant grants permissions on one service.
type ServiceGrant struct {
	ServiceType string   `json:"serviceType"`
	ServiceID   string   `json:"serviceId"`
	Permissions []string `json:"permissions"`
}

// TypeGrant grants permissions on all services of a type (also ones booked later).
type TypeGrant struct {
	ServiceType string   `json:"serviceType"`
	Permissions []string `json:"permissions"`
}

// Service is one entry of GET /services.
type Service struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Name    string         `json:"name"`
	Status  string         `json:"status"`
	Summary map[string]any `json:"summary"`
}

// Product is a purchasable product (GET /products).
type Product struct {
	ProductSlug                string   `json:"productSlug"`
	Name                       string   `json:"name"`
	ProductKind                string   `json:"productKind"`
	AllowCustomConfig          bool     `json:"allowCustomConfig"`
	AllowBillingDurationSwitch bool     `json:"allowBillingDurationSwitch"`
	SupportsBundledDomain      bool     `json:"supportsBundledDomain"`
	SupportsDedicatedIP        bool     `json:"supportsDedicatedIp"`
	SupportsRegionSelection    bool     `json:"supportsRegionSelection"`
	GameSlugs                  []string `json:"gameSlugs"`
	OrderingNote               string   `json:"orderingNote,omitempty"`
}

// PlanCatalog is the plan list of a product (GET /products/{slug}/plans).
type PlanCatalog struct {
	ProductSlug        string            `json:"productSlug"`
	ProductKind        string            `json:"productKind"`
	PriceBasis         string            `json:"priceBasis"`
	Plans              []Plan            `json:"plans"`
	CustomTargetSchema []json.RawMessage `json:"customTargetSchema"`
}

// Plan is a bookable plan.
type Plan struct {
	PlanSlug       string         `json:"planSlug"`
	Name           string         `json:"name"`
	AmountCents    int64          `json:"amountCents"`
	Currency       string         `json:"currency"`
	BillingCycles  []BillingCycle `json:"billingCycles"`
	Resources      PlanResources  `json:"resources"`
	PreviewRequest *OrderRequest  `json:"previewRequest,omitempty"`
}

// BillingCycle of a plan, e.g. slug "monthly" with intervalCount 30 (days).
type BillingCycle struct {
	Slug          string `json:"slug"`
	IntervalCount int    `json:"intervalCount"`
}

// PlanResources describes the resources of a plan.
type PlanResources struct {
	RAMMB         *int `json:"ramMb"`
	CPUCores      *int `json:"cpuCores"`
	DiskGB        *int `json:"diskGb"`
	BandwidthMbps *int `json:"bandwidthMbps"`
	Slots         *int `json:"slots"`
}

// Region is an active location.
type Region struct {
	RegionSlug       string  `json:"regionSlug"`
	Name             string  `json:"name"`
	Country          string  `json:"country"`
	DisplayName      string  `json:"displayName"`
	SecondaryCountry *string `json:"secondaryCountry"`
}

// OSTemplate is a vServer OS template (GET /vservers/reinstall-templates).
type OSTemplate struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	OSType      string `json:"ostype"`
	IsWindows   bool   `json:"isWindows"`
	Language    string `json:"language"`
	MinDiskGB   *int   `json:"minDiskGb"`
	IsEndOfLife bool   `json:"isEndOfLife"`
}

// Operation is an async operation created by a mutating endpoint.
type Operation struct {
	ID          string  `json:"id"`
	Status      string  `json:"status"`
	Action      string  `json:"action"`
	ServiceType string  `json:"serviceType"`
	ServiceID   string  `json:"serviceId"`
	Error       *string `json:"error"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

// Operation states.
const (
	OperationQueued    = "queued"
	OperationRunning   = "running"
	OperationSucceeded = "succeeded"
	OperationFailed    = "failed"
)

// Done reports whether the operation reached a terminal state.
func (o *Operation) Done() bool { return o.Status == OperationSucceeded || o.Status == OperationFailed }

type operationEnvelope struct {
	Operation *Operation `json:"operation"`
}
