package gamedig

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by go-gamedig for common failure categories.
var (
	// ErrInvalidOptions indicates missing or invalid fields in QueryOptions.
	ErrInvalidOptions = errors.New("gamedig: invalid query options")
	// ErrUnknownGame indicates that the requested game Type was not found.
	ErrUnknownGame = errors.New("gamedig: unknown game type")
	// ErrUnknownProtocol indicates that the resolved protocol name is not registered.
	ErrUnknownProtocol = errors.New("gamedig: unknown protocol")
	// ErrTimeout indicates that a socket or attempt deadline elapsed.
	ErrTimeout = errors.New("gamedig: query timed out")
	// ErrInvalidResponse indicates that the server replied with malformed data.
	ErrInvalidResponse = errors.New("gamedig: invalid server response")
	// ErrNotSupported indicates an unsupported operation or configuration.
	ErrNotSupported = errors.New("gamedig: operation not supported")
)

// QueryError provides structured context when a server query fails after one or
// more attempts.
type QueryError struct {
	// GameType is the Type value supplied in QueryOptions.
	GameType string
	// Host is the target hostname or IP address.
	Host string
	// Port is the resolved query port used for the attempt.
	Port uint16
	// Attempts is the number of query attempts performed before failing.
	Attempts int
	// Err is the underlying cause of the failure.
	Err error
}

// Error implements the error interface.
func (e *QueryError) Error() string {
	if e.Port > 0 {
		return fmt.Sprintf("gamedig: query %s (%s:%d) failed after %d attempt(s): %v", e.GameType, e.Host, e.Port, e.Attempts, e.Err)
	}
	return fmt.Sprintf("gamedig: query %s (%s) failed after %d attempt(s): %v", e.GameType, e.Host, e.Attempts, e.Err)
}

// Unwrap returns the underlying error so callers can inspect it with errors.Is
// and errors.As.
func (e *QueryError) Unwrap() error {
	return e.Err
}
