package zapx

import "context"

// Snapshot is a VM snapshot of a vServer.
type Snapshot struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	IncludesRAM bool    `json:"includesRam"`
	Status      string  `json:"status"`
	Error       *string `json:"error"`
	CreatedAt   string  `json:"createdAt"`
}

// Slots tells how many snapshots a vServer may have.
type Slots struct {
	Limit     int  `json:"limit"`
	Used      int  `json:"used"`
	Remaining int  `json:"remaining"`
	CanCreate bool `json:"canCreate"`
}

// SnapshotCreateOptions describe a new snapshot.
type SnapshotCreateOptions struct {
	Name        string `json:"name"` // alphanumeric, max 40 characters
	Description string `json:"description,omitempty"`
	IncludeRAM  bool   `json:"includeRam,omitempty"`
}

// SnapshotService manages vServer snapshots.
type SnapshotService struct{ c *Client }

// List returns the snapshots of a vServer.
func (s *SnapshotService) List(ctx context.Context, vserverID string) ([]Snapshot, error) {
	snaps, _, err := s.ListWithSlots(ctx, vserverID)
	return snaps, err
}

// ListWithSlots returns the snapshots and the snapshot limit of a vServer.
// The slots are nil when the API does not report a limit.
func (s *SnapshotService) ListWithSlots(ctx context.Context, vserverID string) ([]Snapshot, *Slots, error) {
	var out struct {
		Snapshots []Snapshot `json:"snapshots"`
		Slots     *Slots     `json:"slots"`
	}
	if _, err := s.c.do(ctx, "GET", "/vservers/"+pathEscape(vserverID)+"/snapshots", nil, &out); err != nil {
		return nil, nil, err
	}
	return out.Snapshots, out.Slots, nil
}

// Create takes a snapshot.
func (s *SnapshotService) Create(ctx context.Context, vserverID string, opts SnapshotCreateOptions) (*Snapshot, *Operation, error) {
	var out struct {
		Operation *Operation `json:"operation"`
		Snapshot  *Snapshot  `json:"snapshot"`
	}
	if _, err := s.c.do(ctx, "POST", "/vservers/"+pathEscape(vserverID)+"/snapshots", opts, &out); err != nil {
		return nil, nil, err
	}
	return out.Snapshot, out.Operation, nil
}

// Rollback restores the vServer to the snapshot. Changes since then are lost.
// A snapshot without RAM leaves the vServer stopped; start it afterwards.
func (s *SnapshotService) Rollback(ctx context.Context, vserverID, name string) (*Operation, error) {
	var out operationEnvelope
	if _, err := s.c.do(ctx, "POST", "/vservers/"+pathEscape(vserverID)+"/snapshots/"+pathEscape(name)+"/rollback", map[string]any{"confirm": true}, &out); err != nil {
		return nil, err
	}
	return out.Operation, nil
}

// Delete removes a snapshot.
func (s *SnapshotService) Delete(ctx context.Context, vserverID, name string) (*Operation, error) {
	var out operationEnvelope
	if _, err := s.c.do(ctx, "DELETE", "/vservers/"+pathEscape(vserverID)+"/snapshots/"+pathEscape(name), nil, &out); err != nil {
		return nil, err
	}
	return out.Operation, nil
}
