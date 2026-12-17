package zapx

import "context"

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

// Assign adds an account key to a Linux vServer. The key is written to the
// server asynchronously: wait for the returned operation (may be nil when the
// API applied it directly) before relying on it.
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
