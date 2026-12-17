// Package template handles the template registry and rendering
// pipeline. registry.go parses + validates registry.json; render.go
// performs the actual template materialisation under a target dir.
package template

import (
	"encoding/json"

	"github.com/torchstellar-team/one-cli/packages/one-core/internal/resources/bundled"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// Toolchain is the runtime adapter family for a template.
type Toolchain string

const (
	ToolchainNode    Toolchain = "node"
	ToolchainBun     Toolchain = "bun"
	ToolchainDeno    Toolchain = "deno"
	ToolchainPython  Toolchain = "python"
	ToolchainFlutter Toolchain = "flutter"
	ToolchainGo      Toolchain = "go"
	// Swift uses the macOS Xcode toolchain; One discovers tasks from Taskfile.
	ToolchainSwift Toolchain = "swift"
	// Empty projects keep an explicit value because legacy manifests default an empty toolchain to Node.
	ToolchainNone Toolchain = "none"
)

// Category groups templates in --help and `templates` output.
type Category string

const (
	CategoryFrontend Category = "frontend"
	CategoryBackend  Category = "backend"
	CategoryLibrary  Category = "library"
)

// Template is one registry entry.
type Template struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Category    Category  `json:"category"`
	Tags        []string  `json:"tags"`
	Repo        string    `json:"repo"`
	Toolchain   Toolchain `json:"toolchain"`
}

// RegistryVersion is the current registry.json schema version.
const RegistryVersion = 1

// Registry is the parsed registry document.
type Registry struct {
	Version   int        `json:"version"`
	Templates []Template `json:"templates"`
}

// Fetch loads the embedded builtin registry.json.
func Fetch() (*Registry, error) {
	return parseAndValidate(bundled.RegistryBytes)
}

func parseAndValidate(raw []byte) (*Registry, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, cliErrors.New(cliErrors.REGISTRY_INVALID, i18n.T("registry.invalid"))
	}
	versionRaw, ok := doc["version"]
	if !ok {
		return nil, cliErrors.New(cliErrors.REGISTRY_INVALID, i18n.T("registry.version_missing"))
	}
	var version int
	if err := json.Unmarshal(versionRaw, &version); err != nil {
		return nil, cliErrors.New(cliErrors.REGISTRY_INVALID, i18n.T("registry.version_missing"))
	}
	if version != RegistryVersion {
		msg := i18n.Tf("registry.version_unsupported", version, RegistryVersion)
		if version == 0 {
			msg += i18n.T("registry.migrate")
		}
		return nil, cliErrors.New(cliErrors.REGISTRY_INVALID, msg)
	}
	templatesRaw, ok := doc["templates"]
	if !ok {
		return nil, cliErrors.New(cliErrors.REGISTRY_INVALID, i18n.T("registry.templates_missing"))
	}
	var rawTemplates []map[string]json.RawMessage
	if err := json.Unmarshal(templatesRaw, &rawTemplates); err != nil {
		return nil, cliErrors.New(cliErrors.REGISTRY_INVALID, i18n.T("registry.templates_missing"))
	}

	templates := make([]Template, 0, len(rawTemplates))
	for i, item := range rawTemplates {
		t, err := validateTemplate(item, i)
		if err != nil {
			return nil, err
		}
		templates = append(templates, t)
	}
	return &Registry{Version: version, Templates: templates}, nil
}

var validCategories = map[Category]struct{}{
	CategoryFrontend: {},
	CategoryBackend:  {},
	CategoryLibrary:  {},
}

var validToolchains = map[Toolchain]struct{}{
	ToolchainNode:    {},
	ToolchainBun:     {},
	ToolchainDeno:    {},
	ToolchainPython:  {},
	ToolchainFlutter: {},
	ToolchainGo:      {},
	ToolchainSwift:   {},
	ToolchainNone:    {},
}

func validateTemplate(raw map[string]json.RawMessage, index int) (Template, error) {
	var t Template
	if err := unmarshalString(raw, "id", &t.ID); err != nil || t.ID == "" {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.id_missing", index))
	}
	if err := unmarshalString(raw, "name", &t.Name); err != nil || t.Name == "" {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.name_missing", t.ID))
	}
	if err := unmarshalString(raw, "description", &t.Description); err != nil {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.description_missing", t.ID))
	}
	var category string
	if err := unmarshalString(raw, "category", &category); err != nil {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.category_invalid", t.ID))
	}
	t.Category = Category(category)
	if _, ok := validCategories[t.Category]; !ok {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.category_invalid", t.ID))
	}
	if tagsRaw, ok := raw["tags"]; ok {
		if err := json.Unmarshal(tagsRaw, &t.Tags); err != nil {
			return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
				i18n.Tf("registry.tags_invalid", t.ID))
		}
	} else {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.tags_invalid", t.ID))
	}
	if err := unmarshalString(raw, "repo", &t.Repo); err != nil || t.Repo == "" {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.repo_missing", t.ID))
	}
	// toolchain is required in the current schema.
	toolchainRaw, ok := raw["toolchain"]
	if !ok {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.toolchain_missing", t.ID))
	}
	var toolchain string
	if err := json.Unmarshal(toolchainRaw, &toolchain); err != nil {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.toolchain_invalid", t.ID))
	}
	t.Toolchain = Toolchain(toolchain)
	if _, ok := validToolchains[t.Toolchain]; !ok {
		return t, cliErrors.New(cliErrors.REGISTRY_INVALID,
			i18n.Tf("registry.toolchain_invalid", t.ID))
	}
	return t, nil
}

func unmarshalString(raw map[string]json.RawMessage, key string, dst *string) error {
	v, ok := raw[key]
	if !ok {
		return i18n.Errorf("registry.field_missing", key)
	}
	return json.Unmarshal(v, dst)
}
