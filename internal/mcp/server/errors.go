package server

import (
	"encoding/json"
	"errors"
)

// Structured MCP tool error codes returned inside CallToolResult (isError=true).
const (
	ErrCodeValidation        = "validation_error"
	ErrCodeNotFound          = "not_found"
	ErrCodeConflict          = "conflict"
	ErrCodeReferenced        = "referenced"
	ErrCodeRevisionMismatch  = "revision_mismatch"
	ErrCodePanelIncompatible = "panel_incompatible"
	ErrCodePanelUnreachable  = "panel_unreachable"
	ErrCodePartialFailure    = "partial_failure"
	ErrCodeForbidden         = "forbidden"
	ErrCodeInternal          = "internal_error"
)

// ToolError is a structured domain error surfaced to MCP clients as a JSON object in a
// tool error result (isError: true). go-sdk wraps any non-JSON-RPC error returned by a
// ToolHandlerFor using err.Error() and skips output-schema validation.
type ToolError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Error marshals the ToolError into a compact JSON string for the MCP text content.
func (e *ToolError) Error() string {
	b, err := json.Marshal(e)
	if err != nil {
		return `{"code":"internal_error","message":"failed to encode tool error"}`
	}

	return string(b)
}

// NewToolError creates a ToolError with optional structured details.
func NewToolError(code, message string, details map[string]any) *ToolError {
	return &ToolError{Code: code, Message: message, Details: details}
}

func ValidationError(msg string, details map[string]any) *ToolError {
	return NewToolError(ErrCodeValidation, msg, details)
}

func NotFoundError(msg string) *ToolError {
	return NewToolError(ErrCodeNotFound, msg, nil)
}

func ConflictError(msg string) *ToolError {
	return NewToolError(ErrCodeConflict, msg, nil)
}

func ReferencedError(msg string) *ToolError {
	return NewToolError(ErrCodeReferenced, msg, nil)
}

func RevisionMismatchError(msg string, details map[string]any) *ToolError {
	return NewToolError(ErrCodeRevisionMismatch, msg, details)
}

func PanelIncompatibleError(msg string) *ToolError {
	return NewToolError(ErrCodePanelIncompatible, msg, nil)
}

func PanelUnreachableError(msg string) *ToolError {
	return NewToolError(ErrCodePanelUnreachable, msg, nil)
}

func PartialFailureError(msg string, details map[string]any) *ToolError {
	return NewToolError(ErrCodePartialFailure, msg, details)
}

func ForbiddenError(msg string) *ToolError {
	return NewToolError(ErrCodeForbidden, msg, nil)
}

func InternalError(msg string) *ToolError {
	return NewToolError(ErrCodeInternal, msg, nil)
}

func asToolError(err error) (*ToolError, bool) {
	var te *ToolError
	if errors.As(err, &te) {
		return te, true
	}

	return nil, false
}
