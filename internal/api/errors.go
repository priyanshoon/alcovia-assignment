package api

import "net/http"

// The fixed error codes the API may return. Nothing else belongs in error.code.
const (
	CodeForbidden          = "forbidden"
	CodeNotFound           = "not_found"
	CodeInvalidRequest     = "invalid_request"
	CodeNeedsClarification = "needs_clarification"
)

// Caller roles accepted in a tool request.
const (
	RoleTeen   = "teen"
	RoleParent = "parent"
	RoleCoach  = "coach"
)

// ToolError is a refusal or failure a handler returns. The dispatcher turns it
// into the project's error envelope and picks the HTTP status.
type ToolError struct {
	Code    string
	Message string
}

func (e *ToolError) Error() string { return e.Code + ": " + e.Message }

func forbidden(message string) *ToolError {
	return &ToolError{Code: CodeForbidden, Message: message}
}

func notFound(message string) *ToolError {
	return &ToolError{Code: CodeNotFound, Message: message}
}

func invalid(message string) *ToolError {
	return &ToolError{Code: CodeInvalidRequest, Message: message}
}

func clarify(message string) *ToolError {
	return &ToolError{Code: CodeNeedsClarification, Message: message}
}

// httpStatusFor maps a tool error code to the HTTP status sent with it.
func httpStatusFor(code string) int {
	switch code {
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNotFound:
		return http.StatusNotFound
	default:
		return http.StatusBadRequest
	}
}
