// Package configedit updates TOML configuration documents while retaining user comments and layout.
package configedit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

func fingerprint(v any, present bool) string {
	if !present {
		return "missing"
	}
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func pathKey(path []string) string {
	if len(path) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(path)
	return string(b)
}
func flatten(path []string, value any, out map[string]any) {
	if table, ok := value.(map[string]any); ok {
		if len(table) == 0 && len(path) > 0 {
			out[pathKey(path)] = map[string]any{}
			return
		}
		for k, v := range table {
			flatten(append(append([]string{}, path...), k), v, out)
		}
		return
	}
	out[pathKey(path)] = value
}
func lookup(doc map[string]any, path []string) (any, bool) {
	var value any = doc
	for _, part := range path {
		m, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}
		value, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return value, true
}

type span struct{ start, end int }
type tomlEntry struct {
	span
	valueStart   int
	inline       bool
	parentInline *span
}
type tomlTable struct {
	path []string
	span
	bodyEnd int
}
type tomlDocument struct {
	entries map[string]tomlEntry
	tables  []tomlTable
}

func nodeKey(node *unstable.Node) []string {
	out := []string{}
	it := node.Key()
	for it.Next() {
		out = append(out, string(it.Node().Data))
	}
	return out
}
func parseTOML(raw []byte) (tomlDocument, error) {
	d := tomlDocument{entries: map[string]tomlEntry{}, tables: []tomlTable{{bodyEnd: len(raw)}}}
	parser := unstable.Parser{KeepComments: true}
	parser.Reset(raw)
	var table []string
	var walk func(*unstable.Node, []string, *span)
	walk = func(node *unstable.Node, prefix []string, parentInline *span) {
		path := append(append([]string{}, prefix...), nodeKey(node)...)
		start, end := int(node.Raw.Offset), int(node.Raw.Offset+node.Raw.Length)
		it := node.Key()
		valueStart := start
		for it.Next() {
			n := it.Node()
			valueStart = int(n.Raw.Offset + n.Raw.Length)
		}
		for valueStart < end && raw[valueStart] != '=' {
			valueStart++
		}
		valueStart++
		for valueStart < end && (raw[valueStart] == ' ' || raw[valueStart] == '\t') {
			valueStart++
		}
		inline := node.Value().Kind == unstable.InlineTable
		d.entries[pathKey(path)] = tomlEntry{span{start, end}, valueStart, inline, parentInline}
		if inline {
			container := span{valueStart, end}
			children := node.Value().Children()
			for children.Next() {
				child := children.Node()
				if child.Kind == unstable.KeyValue {
					walk(child, path, &container)
				}
			}
		}
	}
	for parser.NextExpression() {
		node := parser.Expression()
		switch node.Kind {
		case unstable.Table, unstable.ArrayTable:
			keys := node.Key()
			start, end := 0, 0
			for keys.Next() {
				n := keys.Node()
				if end == 0 {
					start = int(n.Raw.Offset)
				}
				end = int(n.Raw.Offset + n.Raw.Length)
			}
			for start > 0 && raw[start] != '[' {
				start--
			}
			if node.Kind == unstable.ArrayTable && start > 0 {
				start--
			}
			for end < len(raw) && raw[end] != ']' {
				end++
			}
			end++
			if node.Kind == unstable.ArrayTable {
				end++
			}
			d.tables[len(d.tables)-1].bodyEnd = start
			table = nodeKey(node)
			d.tables = append(d.tables, tomlTable{table, span{start, end}, len(raw)})
			if node.Kind == unstable.ArrayTable {
				table = append(table, "\x00array")
			}
		case unstable.KeyValue:
			walk(node, table, nil)
		}
	}
	return d, parser.Error()
}
func splice(raw []byte, start, end int, with []byte) []byte {
	out := append([]byte{}, raw[:start]...)
	out = append(out, with...)
	return append(out, raw[end:]...)
}
func encodeValue(v any) ([]byte, error) {
	var b bytes.Buffer
	err := toml.NewEncoder(&b).SetTablesInline(true).Encode(map[string]any{"v": v})
	if err != nil {
		return nil, err
	}
	_, value, _ := bytes.Cut(b.Bytes(), []byte(" = "))
	return bytes.TrimSpace(value), nil
}
func quotePath(path []string) string {
	out := make([]string, len(path))
	for i, key := range path {
		b, _ := toml.Marshal(map[string]any{key: 0})
		out[i] = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(string(b)), "= 0"))
	}
	return strings.Join(out, ".")
}
func editTOML(raw []byte, path []string, value any, present bool) ([]byte, error) {
	d, err := parseTOML(raw)
	if err != nil {
		return nil, err
	}
	encoded, err := encodeValue(value)
	if present && err != nil {
		return nil, err
	}
	if entry, ok := d.entries[pathKey(path)]; ok {
		if present {
			// Preserve comments inside multiline arrays, too. Place them immediately
			// above the updated assignment rather than dropping them during encoding.
			comments := tomlComments(raw[entry.valueStart:entry.end])
			if len(comments) > 0 && entry.parentInline == nil {
				replacement := append(comments, raw[entry.start:entry.valueStart]...)
				replacement = append(replacement, encoded...)
				return splice(raw, entry.start, entry.end, replacement), nil
			}
			return splice(raw, entry.valueStart, entry.end, encoded), nil
		}
		if entry.parentInline != nil {
			// Remove one adjacent comma, retaining whitespace and comments.
			for i := entry.end; i < entry.parentInline.end-1; i++ {
				if raw[i] == ',' {
					raw = splice(raw, i, i+1, nil)
					return splice(raw, entry.start, entry.end, nil), nil
				}
				if raw[i] != ' ' && raw[i] != '\t' && raw[i] != '\r' && raw[i] != '\n' {
					break
				}
			}
			for i := entry.start - 1; i > entry.parentInline.start; i-- {
				if raw[i] == ',' {
					raw = splice(raw, entry.start, entry.end, nil)
					return splice(raw, i, i+1, nil), nil
				}
				if raw[i] != ' ' && raw[i] != '\t' && raw[i] != '\r' && raw[i] != '\n' {
					break
				}
			}
		}
		return splice(raw, entry.start, entry.end, tomlComments(raw[entry.valueStart:entry.end])), nil
	}
	if !present {
		return raw, nil
	}
	if emptyTable, ok := value.(map[string]any); ok && len(emptyTable) == 0 {
		for _, table := range d.tables {
			if pathKey(table.path) == pathKey(path) {
				return raw, nil
			}
		}
	}
	// Add a field to an existing inline table without reformatting its contents.
	for n := len(path) - 1; n > 0; n-- {
		if ancestor, ok := d.entries[pathKey(path[:n])]; ok {
			if !ancestor.inline {
				return nil, i18n.Errorf("config.entry_conflict", strings.Join(path[:n], "."))
			}
			content := quotePath(path[n:]) + " = " + string(encoded)
			if len(bytes.TrimSpace(raw[ancestor.valueStart+1:ancestor.end-1])) > 0 {
				content += ", "
			}
			return splice(raw, ancestor.valueStart+1, ancestor.valueStart+1, []byte(content)), nil
		}
	}
	parent := path[:len(path)-1]
	for _, table := range d.tables {
		if pathKey(table.path) == pathKey(parent) {
			line := "\n" + quotePath(path[len(path)-1:]) + " = " + string(encoded) + "\n"
			return splice(raw, table.bodyEnd, table.bodyEnd, []byte(line)), nil
		}
	}
	// Implicit parents can be made explicit; dotted-key parents must remain in
	// their existing table. Try the direct table first and validate the result.
	line := "\n[" + quotePath(parent) + "]\n" + quotePath(path[len(path)-1:]) + " = " + string(encoded) + "\n"
	candidate := append(bytes.Clone(raw), []byte(line)...)
	var check map[string]any
	if toml.Unmarshal(candidate, &check) == nil {
		return candidate, nil
	}
	for n := len(parent) - 1; n >= 0; n-- {
		for _, table := range d.tables {
			if pathKey(table.path) == pathKey(parent[:n]) {
				line = "\n" + quotePath(path[n:]) + " = " + string(encoded) + "\n"
				candidate = splice(raw, table.bodyEnd, table.bodyEnd, []byte(line))
				if toml.Unmarshal(candidate, &check) == nil {
					return candidate, nil
				}
			}
		}
	}
	return nil, i18n.Errorf("config.entry_conflict", strings.Join(path, "."))
}
func tomlComments(raw []byte) []byte {
	p := unstable.Parser{KeepComments: true}
	p.Reset(append([]byte("v = "), raw...))
	var out []byte
	var visit func(*unstable.Node)
	visit = func(n *unstable.Node) {
		if n.Kind == unstable.Comment {
			out = append(out, n.Data...)
			out = append(out, '\n')
		}
		it := n.Children()
		for it.Next() {
			visit(it.Node())
		}
	}
	for p.NextExpression() {
		visit(p.Expression())
	}
	return out
}

// UpdateTOML applies an explicit complete document update without ownership markers.
// Only changed leaves are edited; user comments, table order and untouched text survive.
func UpdateTOML(before, desired []byte) ([]byte, error) {
	var current, target map[string]any
	if err := toml.Unmarshal(before, &current); err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(desired, &target); err != nil {
		return nil, err
	}
	old, next := map[string]any{}, map[string]any{}
	flatten(nil, current, old)
	flatten(nil, target, next)
	keys := map[string]bool{}
	for k := range old {
		keys[k] = true
	}
	for k := range next {
		keys[k] = true
	}
	ordered := make([]string, 0, len(keys))
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)
	raw := bytes.Clone(before)
	// Remove an obsolete inline table as a whole, including empty containers.
	// Removing only its leaves would leave an unwanted `env = {}` behind.
	doc, err := parseTOML(before)
	if err != nil {
		return nil, err
	}
	entries := make([]string, 0, len(doc.entries))
	for key := range doc.entries {
		entries = append(entries, key)
	}
	sort.Strings(entries)
	for _, key := range entries {
		var path []string
		_ = json.Unmarshal([]byte(key), &path)
		if _, exists := lookup(target, path); !exists {
			raw, err = editTOML(raw, path, nil, false)
			if err != nil {
				return nil, err
			}
		}
	}
	for _, k := range ordered {
		a, hasA := old[k]
		b, hasB := next[k]
		if fingerprint(a, hasA) == fingerprint(b, hasB) {
			continue
		}
		var path []string
		_ = json.Unmarshal([]byte(k), &path)
		var err error
		raw, err = editTOML(raw, path, b, hasB)
		if err != nil {
			return nil, err
		}
	}
	// Remove obsolete headers as well as values, retaining adjacent user comments.
	doc, err = parseTOML(raw)
	if err != nil {
		return nil, err
	}
	for i := len(doc.tables) - 1; i > 0; i-- {
		t := doc.tables[i]
		if _, exists := lookup(target, t.path); !exists {
			raw = splice(raw, t.start, t.end, nil)
		}
	}
	var verify map[string]any
	if err := toml.Unmarshal(raw, &verify); err != nil {
		return nil, err
	}
	if fingerprint(verify, true) != fingerprint(target, true) {
		return nil, i18n.Errorf("config.entry_conflict", "manifest")
	}
	return raw, nil
}
