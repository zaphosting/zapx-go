package zapx

import (
	"context"
	"errors"
	"fmt"
)

// SSHKey is an SSH public key stored on the account.
type SSHKey struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PublicKey   string `json:"publicKey"`
	Fingerprint string `json:"fingerprint"`
	Comment     string `json:"comment"`
	KeyType     string `json:"keyType"`
	IsDefault   bool   `json:"isDefault"`
	CreatedAt   string `json:"createdAt"`
}

// SSHKeyAssignment is a key assigned to a vServer.
type SSHKeyAssignment struct {
	AssignmentID string `json:"assignmentId"`
	SSHKeyID     string `json:"sshKeyId"`
	ID           string `json:"id"`
	Name         string `json:"name"`
	Fingerprint  string `json:"fingerprint"`
	KeyType      string `json:"keyType"`
	CreatedAt    string `json:"createdAt"`
	// DeployState tells whether the key is on the server already. Empty means
	// unknown (assigned before ZapX tracked the state).
	DeployState SSHKeyDeployState `json:"deployState"`
	// DeployErrorKind is the rough cause when DeployState is SSHKeyFailed.
	DeployErrorKind string `json:"deployErrorKind"`
	// DeployedAt is the time the key was last written to the server.
	DeployedAt string `json:"deployedAt"`
}

// SSHKeyDeployState is the transfer state of an assigned key.
type SSHKeyDeployState string

// Transfer states of an assigned key. A new assignment starts as pending.
const (
	SSHKeyPending SSHKeyDeployState = "pending"
	SSHKeyApplied SSHKeyDeployState = "applied"
	SSHKeyFailed  SSHKeyDeployState = "failed"
)

// SSHKeyErrorGuestUnreachable is the DeployErrorKind of a vServer that did not
// answer, for example because it is stopped.
const SSHKeyErrorGuestUnreachable = "guest_unreachable"

// ErrSSHKeyServerStopped is returned by WaitUntilApplied when a key is still
// pending and the vServer is stopped: the key cannot be written until it runs.
var ErrSSHKeyServerStopped = errors.New("zapx: the vServer is stopped, the SSH key is installed once it runs")

// SSHKeyDeployError is returned by WaitUntilApplied when ZapX gave up writing a
// key to the vServer. Start the vServer if needed and call Assign again.
type SSHKeyDeployError struct {
	VServerID  string
	Assignment SSHKeyAssignment
}

func (e *SSHKeyDeployError) Error() string {
	kind := e.Assignment.DeployErrorKind
	if kind == "" {
		kind = "unknown cause"
	}
	return fmt.Sprintf("zapx: SSH key %s is assigned but could not be installed on vServer %s (%s)", e.Assignment.SSHKeyID, e.VServerID, kind)
}

// SSHKeyService manages account SSH keys and their assignment to vServers.
// Account-level calls need a type-wide vserver grant on the token.
type SSHKeyService struct{ c *Client }

// List returns the SSH keys of the account.
func (s *SSHKeyService) List(ctx context.Context) ([]SSHKey, error) {
	var out struct {
		SSHKeys []SSHKey `json:"sshKeys"`
	}
	if _, err := s.c.do(ctx, "GET", "/vservers/ssh-keys", nil, &out); err != nil {
		return nil, err
	}
	return out.SSHKeys, nil
}

// Get returns one SSH key of the account (looked up in List).
func (s *SSHKeyService) Get(ctx context.Context, id string) (*SSHKey, error) {
	keys, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		if k.ID == id {
			return &k, nil
		}
	}
	return nil, &Error{StatusCode: 404, Code: ErrorCodeNotFound, Message: "SSH key " + id + " not found"}
}

// Create stores a public key on the account.
func (s *SSHKeyService) Create(ctx context.Context, name, publicKey string) (*SSHKey, error) {
	var out struct {
		SSHKey SSHKey `json:"sshKey"`
	}
	if _, err := s.c.do(ctx, "POST", "/vservers/ssh-keys", map[string]string{"name": name, "publicKey": publicKey}, &out); err != nil {
		return nil, err
	}
	return &out.SSHKey, nil
}

// Update changes name and/or public key.
func (s *SSHKeyService) Update(ctx context.Context, id, name, publicKey string) (*SSHKey, error) {
	body := map[string]string{}
	if name != "" {
		body["name"] = name
	}
	if publicKey != "" {
		body["publicKey"] = publicKey
	}
	var out struct {
		SSHKey SSHKey `json:"sshKey"`
	}
	if _, err := s.c.do(ctx, "PATCH", "/vservers/ssh-keys/"+pathEscape(id), body, &out); err != nil {
		return nil, err
	}
	return &out.SSHKey, nil
}

// Delete removes a key from the account.
func (s *SSHKeyService) Delete(ctx context.Context, id string) error {
	_, err := s.c.do(ctx, "DELETE", "/vservers/ssh-keys/"+pathEscape(id), nil, nil)
	return err
}

// ListAssigned returns the keys assigned to a vServer.
func (s *SSHKeyService) ListAssigned(ctx context.Context, vserverID string) ([]SSHKeyAssignment, error) {
	var out struct {
		SSHKeys []SSHKeyAssignment `json:"sshKeys"`
	}
	if _, err := s.c.do(ctx, "GET", "/vservers/"+pathEscape(vserverID)+"/ssh-keys", nil, &out); err != nil {
		return nil, err
	}
	return out.SSHKeys, nil
}

// Assign adds an account key to a Linux vServer. ZapX writes the key to the
// server in the background, usually within a few seconds: call WaitUntilApplied
// before you rely on it. The returned operation may be nil. Assigning a key
// again writes it again.
func (s *SSHKeyService) Assign(ctx context.Context, vserverID, sshKeyID string) (*Operation, error) {
	var out operationEnvelope
	_, err := s.c.do(ctx, "POST", "/vservers/"+pathEscape(vserverID)+"/ssh-keys", map[string]string{"sshKeyId": sshKeyID}, &out)
	return out.Operation, err
}

// Unassign removes a key from a vServer. Like Assign it may return an operation.
func (s *SSHKeyService) Unassign(ctx context.Context, vserverID, sshKeyID string) (*Operation, error) {
	var out operationEnvelope
	_, err := s.c.do(ctx, "DELETE", "/vservers/"+pathEscape(vserverID)+"/ssh-keys/"+pathEscape(sshKeyID), nil, &out)
	return out.Operation, err
}

// WaitUntilApplied waits until the given assigned keys (all assigned keys if
// none is given) are on the vServer, so that a login works. It returns the
// assignments together with an *SSHKeyDeployError if ZapX could not install a
// key, or ErrSSHKeyServerStopped if a key is pending on a stopped vServer. Keys
// with an unknown state are not waited for. Use a context deadline to limit the
// wait.
func (s *SSHKeyService) WaitUntilApplied(ctx context.Context, vserverID string, sshKeyIDs ...string) ([]SSHKeyAssignment, error) {
	for {
		list, err := s.ListAssigned(ctx, vserverID)
		if err != nil {
			return nil, err
		}
		keys, err := selectAssignments(list, vserverID, sshKeyIDs)
		if err != nil {
			return nil, err
		}
		pending := 0
		var failed error
		for _, k := range keys {
			switch k.DeployState {
			case SSHKeyPending:
				pending++
			case SSHKeyFailed:
				failed = errors.Join(failed, &SSHKeyDeployError{VServerID: vserverID, Assignment: k})
			}
		}
		if pending == 0 {
			return keys, failed
		}
		// A missing permission to read the vServer must not break the wait.
		if v, err := s.c.VServers.Get(ctx, vserverID); err == nil && v.Status == VServerStopped {
			return keys, errors.Join(failed, ErrSSHKeyServerStopped)
		}
		if err := sleepCtx(ctx, s.c.pollInterval); err != nil {
			return keys, errors.Join(failed, fmt.Errorf("zapx: waiting for SSH keys on vServer %s: %w", vserverID, err))
		}
	}
}

func selectAssignments(list []SSHKeyAssignment, vserverID string, ids []string) ([]SSHKeyAssignment, error) {
	if len(ids) == 0 {
		return list, nil
	}
	out := make([]SSHKeyAssignment, 0, len(ids))
	for _, id := range ids {
		found := false
		for _, k := range list {
			if k.SSHKeyID == id || k.ID == id {
				out = append(out, k)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("zapx: SSH key %s is not assigned to vServer %s", id, vserverID)
		}
	}
	return out, nil
}
