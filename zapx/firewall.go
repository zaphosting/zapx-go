package zapx

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
)

// Firewall is the Proxmox firewall of a vServer.
type Firewall struct {
	Digest                string                     `json:"digest"`
	FirewallEnabledLocked bool                       `json:"firewallEnabledLocked"`
	Options               FirewallOptions            `json:"options"`
	Rules                 []FirewallRule             `json:"rules"`
	IPSets                []json.RawMessage          `json:"ipSets"`
	IPSetEntries          map[string]json.RawMessage `json:"ipSetEntries"`
}

// FirewallOptions are the global firewall settings.
type FirewallOptions struct {
	Enable    bool   `json:"enable"`
	PolicyIn  string `json:"policyIn"`
	PolicyOut string `json:"policyOut"`
	Digest    string `json:"digest,omitempty"`
}

// FirewallRule is a firewall rule. Pos is its position as returned by Get;
// use exactly that value for UpdateRule, DeleteRule and MoveRule.
type FirewallRule struct {
	Pos     *int      `json:"pos,omitempty"`
	Type    string    `json:"type"`             // in | out
	Action  string    `json:"action"`           // ACCEPT | DROP | REJECT
	Enable  *FlexBool `json:"enable,omitempty"` // default true
	Macro   string    `json:"macro,omitempty"`  // SSH, HTTP, ...
	Proto   string    `json:"proto,omitempty"`
	Source  string    `json:"source,omitempty"`
	Dest    string    `json:"dest,omitempty"`
	Sport   string    `json:"sport,omitempty"`
	Dport   string    `json:"dport,omitempty"`
	Comment string    `json:"comment,omitempty"`
	Log     string    `json:"log,omitempty"`
}

// FirewallService manages the vServer firewall.
type FirewallService struct{ c *Client }

func fwPath(id string) string { return "/vservers/" + pathEscape(id) + "/firewall" }

// Get returns rules, options and IP sets.
func (s *FirewallService) Get(ctx context.Context, vserverID string) (*Firewall, error) {
	var out struct {
		Firewall Firewall `json:"firewall"`
	}
	if _, err := s.c.do(ctx, "GET", fwPath(vserverID), nil, &out); err != nil {
		return nil, err
	}
	return &out.Firewall, nil
}

// SetOptions sets enable flag and default policies.
func (s *FirewallService) SetOptions(ctx context.Context, vserverID string, opts FirewallOptions) error {
	_, err := s.c.do(ctx, "PATCH", fwPath(vserverID)+"/options", opts, nil)
	return err
}

// AddRule appends a rule.
func (s *FirewallService) AddRule(ctx context.Context, vserverID string, rule FirewallRule) error {
	rule.Pos = nil
	_, err := s.c.do(ctx, "POST", fwPath(vserverID)+"/rules", rule, nil)
	return err
}

// UpdateRule replaces the rule at pos.
func (s *FirewallService) UpdateRule(ctx context.Context, vserverID string, pos int, rule FirewallRule) error {
	rule.Pos = nil
	_, err := s.c.do(ctx, "PATCH", fwPath(vserverID)+"/rules/"+strconv.Itoa(pos), rule, nil)
	return err
}

// DeleteRule deletes the rule at pos. Positions of later rules shift by one.
func (s *FirewallService) DeleteRule(ctx context.Context, vserverID string, pos int) error {
	_, err := s.c.do(ctx, "DELETE", fwPath(vserverID)+"/rules/"+strconv.Itoa(pos), nil, nil)
	return err
}

// MoveRule moves the rule at pos to newPos.
func (s *FirewallService) MoveRule(ctx context.Context, vserverID string, pos, newPos int) error {
	_, err := s.c.do(ctx, "POST", fwPath(vserverID)+"/rules/"+strconv.Itoa(pos)+"/move", map[string]int{"newPos": newPos}, nil)
	return err
}

// CreateIPSet creates a named IP set.
func (s *FirewallService) CreateIPSet(ctx context.Context, vserverID, name, comment string) error {
	body := map[string]string{"name": name}
	if comment != "" {
		body["comment"] = comment
	}
	_, err := s.c.do(ctx, "POST", fwPath(vserverID)+"/ipsets", body, nil)
	return err
}

// DeleteIPSet deletes an IP set.
func (s *FirewallService) DeleteIPSet(ctx context.Context, vserverID, name string) error {
	_, err := s.c.do(ctx, "DELETE", fwPath(vserverID)+"/ipsets/"+pathEscape(name), nil, nil)
	return err
}

// AddIPSetEntry adds an address or CIDR to an IP set.
func (s *FirewallService) AddIPSetEntry(ctx context.Context, vserverID, name, cidr, comment string) error {
	body := map[string]string{"cidr": cidr}
	if comment != "" {
		body["comment"] = comment
	}
	_, err := s.c.do(ctx, "POST", fwPath(vserverID)+"/ipsets/"+pathEscape(name)+"/entries", body, nil)
	return err
}

// RemoveIPSetEntry removes an address or CIDR from an IP set.
func (s *FirewallService) RemoveIPSetEntry(ctx context.Context, vserverID, name, cidr string) error {
	_, err := s.c.do(ctx, "DELETE", fwPath(vserverID)+"/ipsets/"+pathEscape(name)+"/entries", nil, nil, withQuery(url.Values{"cidr": {cidr}}))
	return err
}
