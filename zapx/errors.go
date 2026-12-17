package zapx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// ErrorCode is the stable machine-readable error code of the API. New codes
// can appear over time: treat unknown codes like ErrorCodeOperationFailed and
// branch on the HTTP status.
type ErrorCode string

// Error codes of the shared error layer (selection).
const (
	ErrorCodeAccessDenied         ErrorCode = "api_access_denied"
	ErrorCodeTokenInvalid         ErrorCode = "api_token_invalid"
	ErrorCodePermissionDenied     ErrorCode = "api_permission_denied"
	ErrorCodeServiceGrantDenied   ErrorCode = "api_service_grant_denied"
	ErrorCodeServiceNotFound      ErrorCode = "service_not_found"
	ErrorCodeOperationNotFound    ErrorCode = "operation_not_found"
	ErrorCodeNotFound             ErrorCode = "not_found"
	ErrorCodeConflict             ErrorCode = "conflict"
	ErrorCodeOperationFailed      ErrorCode = "operation_failed"
	ErrorCodeRateLimited          ErrorCode = "api_rate_limited"
	ErrorCodeAuthUnavailable      ErrorCode = "api_auth_unavailable"
	ErrorCodeServicePaused        ErrorCode = "service_paused"
	ErrorCodeServiceSuspended     ErrorCode = "service_suspended"
	ErrorCodeServiceLifetimeLock  ErrorCode = "service_lifetime_locked"
	ErrorCodeServiceBusy          ErrorCode = "service_busy"
	ErrorCodeOrderNotFound        ErrorCode = "order_not_found"
	ErrorCodeOrderBlocked         ErrorCode = "order_blocked"
	ErrorCodeOrderInProgress      ErrorCode = "order_in_progress"
	ErrorCodeInvalidIdempotency   ErrorCode = "invalid_idempotency_key"
	ErrorCodeIdempotencyKeyReused ErrorCode = "idempotency_key_reused"
	ErrorCodeOrderOutcomeUnknown  ErrorCode = "order_outcome_unknown"
	ErrorCodeInvalidCursor        ErrorCode = "invalid_cursor"
	ErrorCodeInvalidLimit         ErrorCode = "invalid_limit"
	ErrorCodeSnapshotNotFound     ErrorCode = "snapshot_not_found"
	ErrorCodeBackupNotFound       ErrorCode = "backup_not_found"
	ErrorCodeBackupLimitReached   ErrorCode = "backup_limit_reached"
	ErrorCodeBackupStorageLimit   ErrorCode = "backup_storage_limit_reached"
	ErrorCodeBillingProfile       ErrorCode = "BILLING_PROFILE_INCOMPLETE"
	// ErrorCodeImmediateStartRequired: see OrderRequest.RequestImmediateStart.
	ErrorCodeImmediateStartRequired ErrorCode = "WITHDRAWAL_EARLY_START_REQUIRED"
	ErrorCodeNoPaymentMethod        ErrorCode = "NO_PAYMENT_METHOD"
)

// Error is an error response of the API.
type Error struct {
	StatusCode int
	Code       ErrorCode
	Message    string
	// Details holds the optional "details" object (e.g. blockingReasons of
	// order_blocked, missingFields of BILLING_PROFILE_INCOMPLETE).
	Details    json.RawMessage
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	if e.Code != "" {
		return fmt.Sprintf("zapx: %s (%s, HTTP %d)", msg, e.Code, e.StatusCode)
	}
	return fmt.Sprintf("zapx: %s (HTTP %d)", msg, e.StatusCode)
}

// BlockingReasons returns details.blockingReasons of an order_blocked error.
func (e *Error) BlockingReasons() []BlockingReason {
	var d struct {
		BlockingReasons []BlockingReason `json:"blockingReasons"`
	}
	if len(e.Details) > 0 {
		_ = json.Unmarshal(e.Details, &d)
	}
	return d.BlockingReasons
}

// AsError returns the *Error inside err, if any.
func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// IsErrorCode reports whether err is an API error with one of the codes.
func IsErrorCode(err error, codes ...ErrorCode) bool {
	e, ok := AsError(err)
	if !ok {
		return false
	}
	for _, c := range codes {
		if e.Code == c {
			return true
		}
	}
	return false
}

// IsNotFound reports whether err is a 404 of the API.
func IsNotFound(err error) bool {
	e, ok := AsError(err)
	return ok && e.StatusCode == http.StatusNotFound
}

// OperationError is returned by waiting helpers when an async operation failed.
type OperationError struct {
	Operation *Operation
}

func (e *OperationError) Error() string {
	msg := "operation failed"
	if e.Operation.Error != nil && *e.Operation.Error != "" {
		msg = *e.Operation.Error
	}
	return fmt.Sprintf("zapx: %s %s on %s %s: %s", e.Operation.Action, e.Operation.ID, e.Operation.ServiceType, e.Operation.ServiceID, msg)
}
