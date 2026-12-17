package zapx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   string          `json:"error"`
	Code    string          `json:"code"`
	Details json.RawMessage `json:"details"`
}

type requestOptions struct {
	query          url.Values
	idempotencyKey string
}

type requestOption func(*requestOptions)

func withQuery(q url.Values) requestOption { return func(o *requestOptions) { o.query = q } }

func withIdempotencyKey(k string) requestOption {
	return func(o *requestOptions) { o.idempotencyKey = k }
}

// Response holds HTTP metadata of the last response of a call.
type Response struct {
	StatusCode int
	Header     http.Header
}

// do sends a JSON request to path (relative to /api/v1) and decodes the
// "data" member of the success envelope into out (if out is not nil).
func (c *Client) do(ctx context.Context, method, path string, body, out any, opts ...requestOption) (*Response, error) {
	if c.token == "" {
		return nil, ErrNoToken
	}
	ro := &requestOptions{}
	for _, o := range opts {
		o(ro)
	}
	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("zapx: encode request body: %w", err)
		}
		payload = b
	}
	u := c.endpoint + "/api/v1" + path
	if len(ro.query) > 0 {
		u += "?" + ro.query.Encode()
	}
	idempotent := method == http.MethodGet || method == http.MethodHead || ro.idempotencyKey != ""

	rs := retryState{c: c, idempotent: idempotent}
	for {
		req, err := http.NewRequestWithContext(ctx, method, u, bytesReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.userAgent)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if ro.idempotencyKey != "" {
			req.Header.Set("Idempotency-Key", ro.idempotencyKey)
		}
		start := time.Now()
		resp, err := c.httpClient.Do(req)
		if err != nil {
			c.debugf("%s %s -> error after %s", method, path, time.Since(start).Round(time.Millisecond))
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if wait, retry := rs.next(nil); retry {
				if werr := sleepCtx(ctx, wait); werr != nil {
					return nil, werr
				}
				continue
			}
			return nil, fmt.Errorf("zapx: %s %s: %w", method, path, err)
		}
		raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		_ = resp.Body.Close()
		c.debugf("%s %s -> %d (%s)", method, path, resp.StatusCode, time.Since(start).Round(time.Millisecond))
		r := &Response{StatusCode: resp.StatusCode, Header: resp.Header}
		if rerr != nil {
			return r, fmt.Errorf("zapx: read response: %w", rerr)
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if out == nil || len(raw) == 0 {
				return r, nil
			}
			var env envelope
			if err := json.Unmarshal(raw, &env); err != nil {
				return r, fmt.Errorf("zapx: decode response of %s %s: %w", method, path, err)
			}
			if len(env.Data) == 0 || string(env.Data) == "null" {
				return r, nil
			}
			if err := json.Unmarshal(env.Data, out); err != nil {
				return r, fmt.Errorf("zapx: decode data of %s %s: %w", method, path, err)
			}
			return r, nil
		}
		apiErr := parseError(resp, raw)
		if wait, retry := rs.next(apiErr); retry {
			c.debugf("retrying %s %s in %s (%s)", method, path, wait, apiErr.Code)
			if werr := sleepCtx(ctx, wait); werr != nil {
				return r, werr
			}
			continue
		}
		return r, apiErr
	}
}

// retryState decides whether and when one request is sent again.
type retryState struct {
	c           *Client
	idempotent  bool
	attempts    int           // retries after temporary errors
	rateLimited int           // retries after a rate limit answer
	waited      time.Duration // total wait for the rate limit
}

// next returns the wait time before the next try. err is nil for transport errors.
func (s *retryState) next(err *Error) (time.Duration, bool) {
	if err == nil && !s.idempotent || err != nil && !shouldRetry(err, s.idempotent) {
		return 0, false
	}
	var wait time.Duration
	if err != nil {
		wait = err.RetryAfter
	}
	if err != nil && err.StatusCode == http.StatusTooManyRequests && s.c.maxRetries > 0 {
		// The limit is a sliding window: Retry-After names the moment the next
		// single slot is free, and parallel requests compete for it. So the
		// number of tries says little; limit the time and spread the requests.
		s.rateLimited++
		if wait <= 0 {
			wait = s.c.backoff(s.rateLimited)
		} else {
			wait += rand.N(time.Duration(min(s.rateLimited, 10)) * time.Second)
		}
		s.waited += wait
		return wait, s.waited <= s.c.maxRateLimitWait
	}
	if s.attempts >= s.c.maxRetries {
		return 0, false
	}
	s.attempts++
	if wait <= 0 {
		wait = s.c.backoff(s.attempts)
	}
	return wait, true
}

func shouldRetry(e *Error, idempotent bool) bool {
	switch e.StatusCode {
	case http.StatusTooManyRequests:
		// Other 429 codes (e.g. payment_method_setup_paused) do not go away by retrying.
		return e.Code == ErrorCodeRateLimited || e.Code == ""
	case http.StatusServiceUnavailable:
		// The token could not be checked: nothing was executed, safe for every method.
		if e.Code == ErrorCodeAuthUnavailable {
			return true
		}
		return idempotent
	case http.StatusBadGateway, http.StatusGatewayTimeout:
		return idempotent
	}
	return false
}

func parseError(resp *http.Response, raw []byte) *Error {
	e := &Error{StatusCode: resp.StatusCode}
	if ra := resp.Header.Get("Retry-After"); ra != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(ra)); err == nil {
			e.RetryAfter = time.Duration(secs) * time.Second
		} else if t, err := http.ParseTime(ra); err == nil {
			e.RetryAfter = time.Until(t)
		}
	}
	var env envelope
	if json.Unmarshal(raw, &env) == nil && (env.Error != "" || env.Code != "") {
		e.Code = ErrorCode(env.Code)
		e.Message = env.Error
		if len(env.Details) > 0 && string(env.Details) != "null" {
			e.Details = env.Details
		}
		return e
	}
	e.Message = strings.TrimSpace(http.StatusText(resp.StatusCode))
	if len(raw) > 0 && len(raw) < 300 && !bytes.Contains(raw, []byte("<")) {
		e.Message = strings.TrimSpace(string(raw))
	}
	return e
}

func bytesReader(b []byte) io.Reader {
	if b == nil {
		return nil
	}
	return bytes.NewReader(b)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c *Client) debugf(format string, args ...any) {
	if c.debug != nil {
		_, _ = fmt.Fprintf(c.debug, "[zapx] "+format+"\n", args...)
	}
}

// Doer returns an http.Client-compatible object that adds the bearer token,
// the User-Agent and the retry handling of this client. Use it with the
// generated low-level client:
//
//	raw, _ := api.NewClientWithResponses(client.Endpoint(), api.WithHTTPClient(client.Doer()))
func (c *Client) Doer() interface {
	Do(*http.Request) (*http.Response, error)
} {
	return doer{c}
}

type doer struct{ c *Client }

func (d doer) Do(req *http.Request) (*http.Response, error) {
	if d.c.token == "" {
		return nil, ErrNoToken
	}
	var payload []byte
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		payload = b
	}
	idempotent := req.Method == http.MethodGet || req.Method == http.MethodHead || req.Header.Get("Idempotency-Key") != ""
	rs := retryState{c: d.c, idempotent: idempotent}
	for {
		r := req.Clone(req.Context())
		if payload != nil {
			r.Body = io.NopCloser(bytes.NewReader(payload))
			r.ContentLength = int64(len(payload))
		}
		r.Header.Set("Authorization", "Bearer "+d.c.token)
		if r.Header.Get("User-Agent") == "" {
			r.Header.Set("User-Agent", d.c.userAgent)
		}
		resp, err := d.c.httpClient.Do(r)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 400 {
			return resp, nil
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		e := parseError(resp, raw)
		wait, retry := rs.next(e)
		if !retry {
			resp.Body = io.NopCloser(bytes.NewReader(raw))
			return resp, nil
		}
		if err := sleepCtx(req.Context(), wait); err != nil {
			return nil, err
		}
	}
}

// ErrNoToken is returned when the client has no API token.
var ErrNoToken = errors.New("zapx: no API token configured")

func pathEscape(s string) string { return url.PathEscape(s) }
