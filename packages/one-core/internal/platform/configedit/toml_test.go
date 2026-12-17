package configedit

import (
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestUpdateTOMLHandlesEmptyTable(t *testing.T) {
	before := []byte("version = 2\n\n[workspace]\nid = \"demo\"\n")
	desired := []byte("version = 2\n\n[workspace]\nid = \"demo\"\n\n[environments]\n")

	updated, err := UpdateTOML(before, desired)
	if err != nil {
		t.Fatalf("UpdateTOML failed with empty table: %v", err)
	}
	var parsed map[string]any
	if err := toml.Unmarshal(updated, &parsed); err != nil {
		t.Fatalf("updated TOML invalid: %v\n%s", err, string(updated))
	}
	if _, ok := parsed["environments"].(map[string]any); !ok {
		t.Fatalf("expected empty [environments] table in output, got: %#v\n%s", parsed, string(updated))
	}
}

func TestQuotePathPreservesEqualsInKey(t *testing.T) {
	got := quotePath([]string{"a = b", "plain"})
	var parsed map[string]any
	if err := toml.Unmarshal([]byte(got+" = 1\n"), &parsed); err != nil {
		t.Fatalf("quotePath produced invalid TOML key %q: %v", got, err)
	}
	outer, ok := parsed["a = b"].(map[string]any)
	if !ok || outer["plain"] != int64(1) {
		t.Fatalf("unexpected decoded structure for %q: %#v", got, parsed)
	}
}
