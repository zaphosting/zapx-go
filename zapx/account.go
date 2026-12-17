package zapx

import (
	"context"
	"net/url"
)

// AccountService covers token and account level endpoints.
type AccountService struct{ c *Client }

// Me returns the token used for the request with its grants.
func (s *AccountService) Me(ctx context.Context) (*Me, error) {
	var out Me
	if _, err := s.c.do(ctx, "GET", "/me", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Services lists all services the token may view. serviceType filters by
// product type ("vserver", "gameserver", ...); empty means all.
func (s *AccountService) Services(ctx context.Context, serviceType string) ([]Service, error) {
	var out struct {
		Services []Service `json:"services"`
	}
	var opts []requestOption
	if serviceType != "" {
		opts = append(opts, withQuery(url.Values{"type": {serviceType}}))
	}
	if _, err := s.c.do(ctx, "GET", "/services", nil, &out, opts...); err != nil {
		return nil, err
	}
	return out.Services, nil
}
