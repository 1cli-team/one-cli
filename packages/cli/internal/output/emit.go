package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/torchstellar-team/one-cli/packages/cli/internal/terminalui"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// TTYRenderer is implemented by result payloads that want a
// human-friendly rendering when stdout is a terminal. Emit dispatches
// to RenderTTY in TTY mode; payloads that don't implement it produce
// no TTY output (silent — back-compat with pre-rendering era).
//
// Implementations should write idiomatic short-form output: tabular
// for lists (text/tabwriter is enough), key-value for single objects.
// Use terminalui for styled text so redirected output stays free of ANSI codes.
type TTYRenderer interface {
	RenderTTY(w io.Writer)
}

// Emit writes a result payload to stdout in the active output mode.
//
// JSON mode → indented JSON (2-space). YAML mode → YAML. TTY mode →
// calls RenderTTY if the payload implements TTYRenderer, else silent.
//
// The payload MUST already include `schema: "one-cli/<cmd>/v1"`. We don't
// inject it because the schema is part of the type identity, not a runtime
// decoration.
func Emit(payload any) {
	switch resolve() {
	case resolvedJSON:
		emitJSON(os.Stdout, payload)
	case resolvedYAML:
		emitYAML(os.Stdout, payload)
	default:
		if r, ok := payload.(TTYRenderer); ok {
			r.RenderTTY(os.Stdout)
		}
	}
}

// EmitError writes the error envelope on stderr. Structured modes (JSON / YAML)
// emit the corresponding format; TTY mode presents the cause and recovery steps.
func EmitError(err *cliErrors.Error) {
	emitErrorTo(os.Stderr, err)
}

func emitErrorTo(w io.Writer, err *cliErrors.Error) {
	// Cooperative cancellation is a valid user choice. Keep the stable error
	// code internally for control flow, but do not paint it as a failure or
	// emit a machine error envelope.
	if err == nil || err.Exit0 {
		return
	}
	switch resolve() {
	case resolvedJSON:
		emitJSON(w, err.Envelope())
	case resolvedYAML:
		emitYAML(w, err.Envelope())
	default:
		ui := terminalui.New(w)
		ui.Blank()
		ui.Error(err.Error())
		printedHeader := false
		for _, step := range err.Remediation {
			if step.Hint == "" && step.Command == "" {
				continue
			}
			if !printedHeader {
				ui.Section(i18n.T("error.try_label"))
				printedHeader = true
			}
			if step.Hint != "" {
				ui.Text(step.Hint)
			}
			if step.Command != "" {
				ui.Command(step.Command)
			}
		}
		// Keep support metadata secondary to the problem and recovery.
		ui.Blank()
		ui.Note(i18n.T("error.code_label") + err.Code)
		ui.Blank()
	}
}

func emitJSON(w io.Writer, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		emitFallback(w, err)
		return
	}
	_, _ = w.Write(b)
	_, _ = w.Write([]byte{'\n'})
}

// emitYAML round-trips through JSON so the existing `json:"..."` field tags
// drive the wire keys (yaml.v3 doesn't honour json tags). Every payload type
// in this package is JSON-clean by construction, so the round-trip is safe.
func emitYAML(w io.Writer, v any) {
	jsonBytes, err := json.Marshal(v)
	if err != nil {
		emitFallback(w, err)
		return
	}
	dec := json.NewDecoder(bytes.NewReader(jsonBytes))
	dec.UseNumber()
	var generic any
	if err := dec.Decode(&generic); err != nil {
		emitFallback(w, err)
		return
	}
	generic = normalizeYAMLNumbers(generic)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(generic); err != nil {
		emitFallback(w, err)
		return
	}
	_ = enc.Close()
	_, _ = w.Write(buf.Bytes())
}

func normalizeYAMLNumbers(value any) any {
	switch v := value.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}
		if f, err := v.Float64(); err == nil {
			return f
		}
		return v.String()
	case map[string]any:
		for k, item := range v {
			v[k] = normalizeYAMLNumbers(item)
		}
		return v
	case []any:
		for i, item := range v {
			v[i] = normalizeYAMLNumbers(item)
		}
		return v
	default:
		return value
	}
}

// emitFallback writes a synthetic JSON error envelope so the caller never
// sees a silent drop. This branch should never fire in practice — every
// payload type in this package is JSON-clean by construction.
func emitFallback(w io.Writer, err error) {
	fmt.Fprintf(w, `{"schema":"one-cli/error/v1","error":{"code":"OUTPUT_MARSHAL_FAILED","message":%q,"context":{},"remediation":[]}}`+"\n", err.Error())
}
