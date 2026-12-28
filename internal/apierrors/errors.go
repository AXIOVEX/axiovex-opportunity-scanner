// Package apierrors is the shared scanner error type. Every failure in
// the suite carries one of the error codes the specs name, and surfaces
// to callers as the JSON object {"error": <code>, "message": <text>}
// from the MCP tools, or as exit code 2 with the same text on stderr
// from the CLIs.
package apierrors

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Error is a scanner failure with a stable machine-readable code.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// MarshalJSON renders the spec's error object shape.
func (e *Error) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}{Error: e.Code, Message: e.Message})
}

// New builds an *Error.
func New(code, message string) *Error { return &Error{Code: code, Message: message} }

// As extracts the *Error from an error chain, if one is present.
func As(err error) (*Error, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}
