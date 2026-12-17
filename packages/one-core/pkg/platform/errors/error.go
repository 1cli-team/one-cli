package errors

import (
	"fmt"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// Remediation is one suggested recovery step for an error. Shape is
// part of the public JSON error envelope.
type Remediation struct {
	// Action is a machine-readable identifier (e.g. "use-different-name").
	Action string `json:"action"`
	// Hint is a human-readable suggestion in the active display language.
	Hint string `json:"hint,omitempty"`
	// Command is an optional concrete command the user/agent can run.
	Command string `json:"command,omitempty"`
}

// Error is the structured One error type. The public envelope is
// `{ schema: "one-cli/error/v1", error: {...} }`.
type Error struct {
	Cause       error          `json:"-"`
	Code        string         `json:"-"`
	Message     string         `json:"-"`
	Context     map[string]any `json:"-"`
	Remediation []Remediation  `json:"-"`
	// Exit0 marks a quiet, successful early exit. It is used for user-
	// cancelled prompts and "configure later" choices: no error-styled TTY
	// text or structured error envelope is emitted. Defaults to false.
	Exit0 bool `json:"-"`
}

// Envelope is the machine-readable JSON/YAML error wire representation.
type Envelope struct {
	Schema string    `json:"schema"`
	Error  ErrorBody `json:"error"`
}

// ErrorBody carries the structured error fields inside Envelope.
type ErrorBody struct {
	Code        string         `json:"code"`
	Message     string         `json:"message"`
	Context     map[string]any `json:"context"`
	Remediation []Remediation  `json:"remediation"`
}

// NewError constructs an error with no default remediation. Most callers should
// use New which fills in localized default remediation from the code registry.
func NewError(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// New constructs an *Error pre-populated with the registered localized default
// remediation for the given code. Callers can extend it with WithContext /
// WithRemediation; the defaults are not destructive — they're only suggestions.
func New(code Code, message string) *Error {
	def := Codes[code]
	err := NewError(string(code), message)
	if len(def.Remediation) > 0 {
		steps := append([]Remediation(nil), def.Remediation...)
		for i := range steps {
			if steps[i].Hint != "" {
				key := fmt.Sprintf("error.%s.hint.%d", code, i)
				if hint := i18n.T(key); hint != key {
					steps[i].Hint = hint
				}
			}
		}
		err = err.WithRemediation(steps...)
	}
	return err
}

// WithContext returns a new error with structured context attached.
func (e *Error) WithContext(ctx map[string]any) *Error {
	out := *e
	out.Context = ctx
	return &out
}

// WithRemediation returns a new error with remediation steps attached.
func (e *Error) WithRemediation(steps ...Remediation) *Error {
	out := *e
	out.Remediation = append([]Remediation{}, steps...)
	return &out
}

// WithExit0 marks the error as a quiet graceful-exit signal. main.go returns
// exit code 0 and EmitError suppresses it in every output mode. Reserved for
// cooperatively-cancelled flows (Ctrl-C, "cancel", "configure later", etc.).
func (e *Error) WithExit0() *Error {
	out := *e
	out.Exit0 = true
	return &out
}

// WithCause keeps diagnostics available to errors.Is/As without changing the wire shape.
func (e *Error) WithCause(cause error) *Error {
	out := *e
	out.Cause = cause
	return &out
}

// Error implements the error interface so *Error can flow through the usual
// error-handling channels.
func (e *Error) Error() string { return e.Message }

// ErrorCode exposes the machine-readable code for callers that want to
// branch on it without depending on the *Error concrete type.
func (e *Error) ErrorCode() string { return e.Code }

func (e *Error) Unwrap() error { return e.Cause }

// Envelope produces the wire-shape envelope:
// context defaults to {}, remediation defaults to []. Both fields are always
// present (no omitempty) because agents pattern-match on shape stability.
func (e *Error) Envelope() Envelope {
	ctx := e.Context
	if ctx == nil {
		ctx = map[string]any{}
	}
	rem := e.Remediation
	if rem == nil {
		rem = []Remediation{}
	}
	return Envelope{
		Schema: "one-cli/error/v1",
		Error: ErrorBody{
			Code:        e.Code,
			Message:     e.Message,
			Context:     ctx,
			Remediation: rem,
		},
	}
}
