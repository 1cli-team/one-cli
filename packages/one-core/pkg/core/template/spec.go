package template

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"strings"

	"github.com/torchstellar-team/one-cli/packages/one-core/internal/platform/jsonedit"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// Spec describes a runnable starter. No scripts or expressions are evaluated.
type Spec struct {
	SchemaVersion int           `json:"schemaVersion"`
	Go            *GoSpec       `json:"go,omitempty"`
	Node          *NodeSpec     `json:"node,omitempty"`
	Python        *PythonSpec   `json:"python,omitempty"`
	Text          []TextRule    `json:"text,omitempty"`
	Exclude       []string      `json:"exclude,omitempty"`
	Projects      []ProjectSpec `json:"projects,omitempty"`
	SharedFiles   []string      `json:"sharedFiles,omitempty"`
}

// ProjectSpec maps a component of a composite starter to a top-level One project.
type ProjectSpec struct {
	Source   string   `json:"source"`
	Suffix   string   `json:"suffix"`
	Category Category `json:"category"`
}
type GoSpec struct {
	ModulePrefix string `json:"modulePrefix"`
}
type NodeSpec struct {
	Scope       string   `json:"scope"`
	SourceFiles []string `json:"sourceFiles"`
}
type PythonSpec struct {
	Module string `json:"module"`
}
type TextRule struct {
	Files      []string `json:"files"`
	From       string   `json:"from"`
	Value      string   `json:"value"`
	MinMatches *int     `json:"minMatches,omitempty"`
}

func readSpec(source fs.FS) (Spec, error) {
	raw, err := fs.ReadFile(source, "template.json")
	if errors.Is(err, fs.ErrNotExist) {
		return Spec{}, nil
	}
	if err != nil {
		return Spec{}, err
	}
	if _, err := jsonedit.RewriteStrings(raw, func(_ []string, _ bool, value string) (string, error) { return value, nil }); err != nil {
		return Spec{}, i18n.Errorf("template.spec_parse", err)
	}
	var spec Spec
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&spec); err != nil {
		return spec, i18n.Errorf("template.spec_parse", err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return spec, i18n.Errorf("template.spec_invalid", "template.json")
	}
	if spec.SchemaVersion != 1 {
		return spec, i18n.Errorf("template.spec_version", spec.SchemaVersion)
	}
	if spec.Go != nil && (!strings.HasSuffix(spec.Go.ModulePrefix, "/") || spec.Go.ModulePrefix == "/") {
		return spec, i18n.Errorf("template.spec_invalid", "go.modulePrefix")
	}
	if spec.Go != nil && spec.Node != nil {
		return spec, i18n.Errorf("template.spec_invalid", "go/node")
	}
	if spec.Node != nil {
		if !scopeRE.MatchString(spec.Node.Scope) {
			return spec, i18n.Errorf("template.spec_invalid", "node.scope")
		}
		if err := validatePaths(spec.Node.SourceFiles); err != nil {
			return spec, err
		}
	}
	if spec.Python != nil {
		if spec.Go != nil || spec.Node != nil || !pythonModuleRE.MatchString(spec.Python.Module) {
			return spec, i18n.Errorf("template.spec_invalid", "python.module")
		}
	}
	if err := validatePaths(spec.Exclude); err != nil {
		return spec, err
	}
	if err := validatePaths(spec.SharedFiles); err != nil {
		return spec, err
	}
	if len(spec.SharedFiles) > 0 && len(spec.Projects) == 0 {
		return spec, i18n.Errorf("template.spec_invalid", "sharedFiles")
	}
	seenSources, seenSuffixes := map[string]bool{}, map[string]bool{}
	for _, project := range spec.Projects {
		if err := validatePaths([]string{project.Source}); err != nil {
			return spec, err
		}
		if !projectSuffixRE.MatchString(project.Suffix) || seenSources[project.Source] || seenSuffixes[project.Suffix] {
			return spec, i18n.Errorf("template.spec_invalid", "projects")
		}
		if _, ok := validCategories[project.Category]; !ok {
			return spec, i18n.Errorf("template.spec_invalid", "projects.category")
		}
		for source := range seenSources {
			if strings.HasPrefix(source, project.Source+"/") || strings.HasPrefix(project.Source, source+"/") {
				return spec, i18n.Errorf("template.spec_invalid", "projects.source")
			}
		}
		seenSources[project.Source], seenSuffixes[project.Suffix] = true, true
	}
	if len(spec.Projects) > 0 && spec.Go != nil {
		return spec, i18n.Errorf("template.spec_invalid", "projects/go")
	}
	for _, rule := range spec.Text {
		if rule.From == "" || len(rule.Files) == 0 || (rule.Value != "projectName" && rule.Value != "projectNameKebabCase" && rule.Value != "projectNameSnakeCase") || (rule.MinMatches != nil && *rule.MinMatches < 1) {
			return spec, i18n.Errorf("template.spec_invalid", "text")
		}
		if err := validatePaths(rule.Files); err != nil {
			return spec, err
		}
	}
	return spec, nil
}
func validatePaths(paths []string) error {
	seen := map[string]bool{}
	for _, name := range paths {
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:*?") || seen[name] {
			return i18n.Errorf("template.spec_path", name)
		}
		seen[name] = true
	}
	return nil
}
func (s Spec) excluded(name string) bool {
	for _, excluded := range s.Exclude {
		if name == excluded || strings.HasPrefix(name, excluded+"/") {
			return true
		}
	}
	return false
}
