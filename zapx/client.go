// Package zapx is a Go client for the ZapX customer API (/api/v1) of ZAP-Hosting.
//
// The package offers a typed, hand-written layer for the most used resources
// (account, catalog, orders, operations, vServers, snapshots, SSH keys,
// firewall). Every other endpoint of the API is available through the generated
// low-level client in package github.com/zaphosting/zapx-go/api, which can share
// this client's authentication and retry handling via (*Client).Doer.
package zapx

import (
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultEndpoint is the production base URL of the ZapX API.
	DefaultEndpoint = "https://zap-hosting.com"

	// Version is the version of this library, sent in the User-Agent header.
	Version = "1.0.0"
)

// Client talks to the ZapX customer API. Create it with NewClient.
type Client struct {
	endpoint         string
	token            string
	httpClient       *http.Client
	userAgent        string
	maxRetries       int
	maxRateLimitWait time.Duration
	pollInterval     time.Duration
	backoff          func(attempt int) time.Duration
	debug            io.Writer

	Account   *AccountService
	Catalog   *CatalogService
	Orders    *OrderService
	Jobs      *JobService
	VServers  *VServerService
	Snapshots *SnapshotService
	SSHKeys   *SSHKeyService
	Firewall  *FirewallService
}

// ClientOption configures a Client.
type ClientOption func(*Client)

// WithToken sets the API token (starts with "zapx_"). Create it in the
// dashboard under Settings → API Access.
func WithToken(token string) ClientOption {
	return func(c *Client) { c.token = strings.TrimSpace(token) }
}

// WithEndpoint sets the base URL (default DefaultEndpoint). A trailing "/api/v1" is
// accepted and stripped.
func WithEndpoint(endpoint string) ClientOption {
	return func(c *Client) {
		e := strings.TrimRight(strings.TrimSpace(endpoint), "/")
		e = strings.TrimSuffix(e, "/api/v1")
		c.endpoint = e
	}
}

// WithHTTPClient sets the underlying HTTP client.
func WithHTTPClient(hc *http.Client) ClientOption { return func(c *Client) { c.httpClient = hc } }

// WithApplication adds "name/version" to the User-Agent header.
func WithApplication(name, version string) ClientOption {
	return func(c *Client) {
		app := name
		if version != "" {
			app += "/" + version
		}
		c.userAgent = app + " " + c.userAgent
	}
}

// WithMaxRetries sets how often a request is retried after a temporary server
// error (default 5). Zero disables all retries, also those after a rate limit.
func WithMaxRetries(n int) ClientOption { return func(c *Client) { c.maxRetries = n } }

// WithPollInterval sets the interval used when waiting for operations,
// orders and server states (default 3s).
func WithPollInterval(d time.Duration) ClientOption { return func(c *Client) { c.pollInterval = d } }

// WithMaxRateLimitWait sets how long a request may wait in total when the API
// rate limit is reached (default 5 minutes). The context still ends the wait.
func WithMaxRateLimitWait(d time.Duration) ClientOption {
	return func(c *Client) { c.maxRateLimitWait = d }
}

// WithBackoff sets the wait time before retry number attempt (1-based) when the
// server sends no Retry-After header.
func WithBackoff(f func(attempt int) time.Duration) ClientOption {
	return func(c *Client) { c.backoff = f }
}

// WithDebugWriter writes one line per HTTP request (method, path, status,
// duration) to w. The token is never written.
func WithDebugWriter(w io.Writer) ClientOption { return func(c *Client) { c.debug = w } }

// NewClient creates a new client. Without WithEndpoint it talks to production.
func NewClient(opts ...ClientOption) *Client {
	c := &Client{
		endpoint:         DefaultEndpoint,
		httpClient:       &http.Client{Timeout: 90 * time.Second},
		userAgent:        "zapx-go/" + Version,
		maxRetries:       5,
		maxRateLimitWait: 5 * time.Minute,
		pollInterval:     3 * time.Second,
		backoff:          ExponentialBackoff(time.Second, 30*time.Second),
	}
	for _, o := range opts {
		o(c)
	}
	c.Account = &AccountService{c}
	c.Catalog = &CatalogService{c}
	c.Orders = &OrderService{c}
	c.Jobs = &JobService{c}
	c.VServers = &VServerService{c}
	c.Snapshots = &SnapshotService{c}
	c.SSHKeys = &SSHKeyService{c}
	c.Firewall = &FirewallService{c}
	return c
}

// Endpoint returns the configured base URL (without /api/v1).
func (c *Client) Endpoint() string { return c.endpoint }

// ExponentialBackoff returns a backoff function doubling base up to max.
func ExponentialBackoff(base, max time.Duration) func(int) time.Duration {
	return func(attempt int) time.Duration {
		d := base
		for i := 1; i < attempt && d < max; i++ {
			d *= 2
		}
		if d > max {
			d = max
		}
		return d
	}
}
