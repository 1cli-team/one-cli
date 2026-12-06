// Package tasks plans workspace tasks for the official Process Compose runtime.
package tasks

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/execution"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/miseconfig"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/fsutil"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/secrets"
)

type Options struct {
	Name         string
	Projects     []string
	Arguments    []string
	Environment  string
	Cache        string
	Force        bool
	Jobs         int
	JobsExplicit bool
	UI           string
}
type Task struct {
	waitFor      []string
	Name         string   `json:"name"`
	Project      string   `json:"project,omitempty"`
	Operation    string   `json:"operation"`
	Directory    string   `json:"directory"`
	Source       string   `json:"source"`
	Description  string   `json:"description,omitempty"`
	Run          any      `json:"run,omitempty"`
	Dependencies []string `json:"depends"`
	Sources      []string `json:"sources,omitempty"`
	Outputs      []string `json:"outputs,omitempty"`
	Cached       bool     `json:"cache_enabled"`
	Interactive  bool     `json:"interactive"`
	Raw          bool     `json:"raw"`
	Managed      bool     `json:"managed"`
	Status       string   `json:"status"`
	File         string   `json:"file,omitempty"`
	nativeName   string
	env          map[string]string
	unsetEnv     []string
	tools        []string
	shell        []string
	aliases      []string
	hidden       bool
	unsupported  string
}
type Plan struct {
	Schema        string              `json:"schema"`
	Runtime       string              `json:"runtime"`
	Environment   string              `json:"environment,omitempty"`
	DryRun        bool                `json:"dry_run"`
	Entries       []string            `json:"entries"`
	Arguments     []string            `json:"arguments,omitempty"`
	Tasks         []Task              `json:"tasks"`
	ConfigChanges []miseconfig.Change `json:"config_changes,omitempty"`
	configuration *miseconfig.Plan
}

func (p *Plan) RenderTTY(w io.Writer) {
	for _, t := range p.Tasks {
		fmt.Fprintf(w, "%s  %s\n", t.Name, t.Source)
	}
	if p.DryRun {
		fmt.Fprintln(w, i18n.T("tasks.preview"))
	}
}

// Project task names are namespaced in the single root configuration.
func taskIdentity(w execution.Workspace, canonical string) (string, string) {
	name := strings.TrimPrefix(canonical, "//:")
	project, operation, found := strings.Cut(name, ":")
	if found {
		for _, entry := range w.Projects() {
			if entry.Name == project {
				return project, operation
			}
		}
	}
	return "", name
}

func stringList(value any) ([]string, error) {
	if values, ok := value.([]string); ok {
		return values, nil
	}
	if s, ok := value.(string); ok {
		return []string{s}, nil
	}
	out := []string{}
	values, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("unsupported task dependencies")
	}
	for _, v := range values {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("unsupported task dependency")
		}
		out = append(out, s)
	}
	return out, nil
}
func NewPlan(w execution.Workspace, opts Options) (*Plan, error) {
	catalog, configuration, err := Catalog(w)
	if err != nil {
		return nil, err
	}
	return planCatalog(w, opts, catalog, configuration)
}

func planCatalog(w execution.Workspace, opts Options, catalog []Task, configuration *miseconfig.Plan) (*Plan, error) {
	environment, _, err := secrets.ResolveEnvName(w.Root(), opts.Environment, false)
	if err != nil {
		return nil, err
	}
	opts.Environment = environment
	p := &Plan{Schema: "one-cli/task-plan/v1", Runtime: "process-compose", Environment: opts.Environment, DryRun: true, Tasks: []Task{}, Arguments: opts.Arguments, configuration: configuration}
	byName := map[string]Task{}
	for _, t := range catalog {
		byName[t.Name] = t
	}
	if len(opts.Projects) == 0 {
		name := opts.Name
		if !strings.HasPrefix(name, "//") {
			name = "//:" + name
		}
		p.Entries = []string{name}
	} else {
		names, err := w.SelectProjects(opts.Projects, "")
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			candidate := "//:" + name + ":" + opts.Name
			if _, ok := byName[candidate]; !ok {
				project, _ := w.Project(name)
				candidate = "//" + filepath.ToSlash(project.RelativeDir) + ":" + opts.Name
			}
			if task, ok := byName[candidate]; ok && task.Project != name {
				return nil, i18n.Errorf("tasks.project_mismatch", candidate, name)
			}
			p.Entries = append(p.Entries, candidate)
		}
	}
	if len(p.Entries) > 1 && len(opts.Arguments) > 0 {
		return nil, i18n.Errorf("tasks.multi_arguments")
	}
	seen := map[string]int{}
	stack := []string{}
	var visit func(string) error
	visit = func(name string) error {
		task, ok := byName[name]
		if !ok {
			return i18n.Errorf("tasks.missing", name)
		}
		name = task.runtimeName()
		task.Name = name
		task.Cached = false
		if seen[name] == 2 {
			return nil
		}
		if seen[name] == 1 {
			return i18n.Errorf("build.dependency_cycle", strings.Join(append(stack, name), " -> "))
		}
		if task.unsupported != "" {
			return i18n.Errorf("tasks.unsupported", task.Source, name, task.unsupported)
		}
		seen[name] = 1
		stack = append(stack, name)
		dependencies := []string{}
		for _, dep := range task.Dependencies {
			if strings.Contains(dep, "{{") || strings.ContainsAny(dep, " \t") {
				return i18n.Errorf("tasks.dynamic_config", name)
			}
			if !strings.HasPrefix(dep, "//") {
				i := strings.Index(name, ":")
				dep = name[:i+1] + dep
			}
			if strings.ContainsAny(dep, "*?[") {
				matched := false
				for _, candidate := range catalog {
					ok, _ := filepath.Match(dep, candidate.Name)
					if ok {
						matched = true
						dependencies = append(dependencies, candidate.runtimeName())
						if err := visit(candidate.Name); err != nil {
							return err
						}
					}
				}
				if !matched {
					return i18n.Errorf("tasks.missing", dep)
				}
			} else {
				if err := visit(dep); err != nil {
					return err
				}
				dependencies = append(dependencies, byName[dep].runtimeName())
			}
		}
		task.Dependencies = uniqueNames(dependencies)
		stack = stack[:len(stack)-1]
		seen[name] = 2
		p.Tasks = append(p.Tasks, task)
		return nil
	}
	for _, entry := range p.Entries {
		if err := visit(entry); err != nil {
			return nil, err
		}
	}
	for i, entry := range p.Entries {
		p.Entries[i] = byName[entry].runtimeName()
	}
	p.Entries = uniqueNames(p.Entries)
	if err := resolveWaits(p, byName); err != nil {
		return nil, err
	}
	boundaries := make([][]string, len(p.Tasks))
	for i, a := range p.Tasks {
		for _, out := range a.Outputs {
			pathA, err := validateTaskOutput(w.Root(), a.Name, a.Directory, out)
			if err != nil {
				return nil, err
			}
			boundaries[i] = append(boundaries[i], pathA)
		}
	}
	for i, pathsA := range boundaries {
		for _, pathA := range pathsA {
			for j := i + 1; j < len(p.Tasks); j++ {
				for _, pathB := range boundaries[j] {
					if pathA == pathB || strings.HasPrefix(pathA, pathB+string(filepath.Separator)) || strings.HasPrefix(pathB, pathA+string(filepath.Separator)) {
						return nil, i18n.Errorf("tasks.output_conflict", p.Tasks[i].Name, p.Tasks[j].Name)
					}
				}
			}
		}
	}
	if err := executionOptions(p, &opts); err != nil {
		return nil, err
	}
	return p, nil
}

// validateTaskOutput ensures a declared task output stays inside the workspace
// root (matching mise cross-module outputs such as ../../services/.../dist) and
// does not traverse symlinks outside the workspace.
func validateTaskOutput(workspaceRoot, taskName, taskDir, out string) (string, error) {
	if filepath.IsAbs(out) {
		return "", i18n.Errorf("tasks.output_escape", taskName, out)
	}
	seenGlob := false
	for _, part := range strings.Split(filepath.ToSlash(out), "/") {
		if seenGlob && part == ".." {
			return "", i18n.Errorf("tasks.output_escape", taskName, out)
		}
		if strings.ContainsAny(part, "*?[") {
			seenGlob = true
		}
	}
	root := filepath.Clean(workspaceRoot)
	resolved := filepath.Clean(filepath.Join(taskDir, filepath.FromSlash(out)))
	boundary := outputBoundary(taskDir, out)
	for _, candidate := range []string{resolved, boundary} {
		rel, err := filepath.Rel(root, candidate)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return "", i18n.Errorf("tasks.output_escape", taskName, out)
		}
	}
	if err := fsutil.SafeWritePath(root, boundary); err != nil {
		return "", err
	}
	return boundary, nil
}

// A glob may match files that do not exist yet. Reserve its fixed directory
// prefix so parallel tasks cannot publish overlapping artifact trees.
func outputBoundary(directory, pattern string) string {
	parts := strings.Split(filepath.ToSlash(pattern), "/")
	for i, part := range parts {
		if strings.ContainsAny(part, "*?[") {
			return filepath.Clean(filepath.Join(directory, filepath.FromSlash(strings.Join(parts[:i], "/"))))
		}
	}
	return filepath.Clean(filepath.Join(directory, filepath.FromSlash(pattern)))
}

// MarshalCatalog keeps an explicit schema and never exposes resolved environment values.
func MarshalCatalog(tasks []Task) any {
	return struct {
		Schema string `json:"schema"`
		Tasks  []Task `json:"tasks"`
	}{"one-cli/tasks/v1", tasks}
}

// Project ownership follows the effective working directory, including nested projects.
func projectForDirectory(w execution.Workspace, directory string) string {
	canonical := func(path string) string {
		clean := filepath.Clean(path)
		if real, err := filepath.EvalSymlinks(clean); err == nil {
			return filepath.Clean(real)
		}
		var tail []string
		current := clean
		for {
			parent := filepath.Dir(current)
			if parent == current {
				return clean
			}
			tail = append(tail, filepath.Base(current))
			current = parent
			if real, err := filepath.EvalSymlinks(current); err == nil {
				parts := make([]string, 0, len(tail)+1)
				parts = append(parts, filepath.Clean(real))
				for i := len(tail) - 1; i >= 0; i-- {
					parts = append(parts, tail[i])
				}
				return filepath.Clean(filepath.Join(parts...))
			}
		}
	}
	directory = canonical(directory)
	best, name := "", ""
	for _, project := range w.Projects() {
		root := canonical(project.TargetDir)
		relative, err := filepath.Rel(root, directory)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative) && len(root) > len(best) {
			best, name = root, project.Name
		}
	}
	return name
}

func (t Task) runtimeName() string {
	if t.nativeName != "" {
		return t.nativeName
	}
	return t.Name
}
