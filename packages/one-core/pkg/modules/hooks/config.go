// Package hooks owns workspace-wide hk configuration and local Git launchers.
package hooks

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/fsutil"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

const userHooksStub = "// Customize workspace checks and hooks here.\n// One-managed defaults live in .config/hk.one.pkl.\namends \"./hk.one.pkl\"\n"

// PlanFiles is static and participates in creation's workspace transaction.
// Generated checks live in .config/hk.one.pkl; user customizations remain in .config/hk.pkl.
func PlanFiles(p *fsutil.FilePlan, m *workspace.Manifest) error {
	userConfig, err := p.Read(workspace.HooksConfigFilename)
	if err != nil {
		return err
	}
	// A root configuration takes precedence over .config/hk.pkl in hk.
	rootConfig, err := p.Read("hk.pkl")
	if err != nil {
		return err
	}
	if rootConfig != nil {
		return conflict("hk.pkl", i18n.T("hooks.existing_configuration"))
	}
	var b strings.Builder
	b.WriteString("// Managed by One CLI. Run `one init hooks` to refresh.\n")
	b.WriteString("// Customize checks and hooks in .config/hk.pkl.\n")
	fmt.Fprintf(&b, "amends %s\nimport %s\n\n", pklQuote(schemaURL("Config.pkl")), pklQuote(schemaURL("Builtins.pkl")))
	fmt.Fprintf(&b, "min_hk_version = %s\n\n", pklQuote(workspace.HKVersion))
	b.WriteString("local one = read?(\"env:ONE_BINARY_PATH\") ?? \"one\"\n\n")
	b.WriteString("// Shared by local checks, explicit fixes, and the pre-commit hook.\nsteps {\n")
	projects := append([]workspace.ManifestProject(nil), m.Projects...)
	sort.Slice(projects, func(i, j int) bool { return projects[i].Name < projects[j].Name })
	for _, project := range projects {
		dir := filepath.ToSlash(filepath.Clean(project.RelativeDir))
		if !workspace.IsValidProjectName(project.Name) || dir == "." {
			return conflict(project.Name, i18n.T("hooks.project_invalid"))
		}
		if err := fsutil.SafeWritePath(p.Root, filepath.Join(p.Root, dir, "hk.pkl")); err != nil {
			return err
		}
		switch project.Toolchain {
		case "go":
			fmt.Fprintf(&b, "  [%s] {\n    dir = %s\n    glob = \"**/*.go\"\n    exclude = List(\"**/vendor/**\")\n    check = new Command { argv = List(\"mise\", \"exec\", \"--\", one, \"__hook-gofmt\", \"--\", \"{{files}}\") }\n    fix = new Command { argv = List(\"mise\", \"exec\", \"--\", \"gofmt\", \"-w\", \"--\", \"{{files}}\") }\n  }\n", pklQuote(project.Name+":format"), pklQuote(dir))
		case "node", "bun", "deno":
			raw, err := p.Read(dir + "/package.json")
			if err != nil {
				return err
			}
			var pkg struct {
				PackageManager  string            `json:"packageManager"`
				Scripts         map[string]string `json:"scripts"`
				Dependencies    map[string]string `json:"dependencies"`
				DevDependencies map[string]string `json:"devDependencies"`
			}
			if err := json.Unmarshal(raw, &pkg); err != nil {
				return fmt.Errorf("%s/package.json: %w", dir, err)
			}
			pm, _, _ := strings.Cut(pkg.PackageManager, "@")
			if pm == "" {
				rootRaw, err := p.Read("package.json")
				if err != nil {
					return err
				}
				var rootPkg struct {
					PackageManager string `json:"packageManager"`
				}
				if len(rootRaw) > 0 {
					if err = json.Unmarshal(rootRaw, &rootPkg); err != nil {
						return err
					}
				}
				pm, _, _ = strings.Cut(rootPkg.PackageManager, "@")
			}
			if pm == "" {
				pm = "pnpm"
			}
			prefix, err := packageExec(pm)
			if err != nil {
				return err
			}
			for _, tool := range []struct{ name, builtin, operation string }{{"oxlint", "ox_lint", "lint"}, {"oxfmt", "oxfmt", "format"}} {
				if pkg.Dependencies[tool.name] != "" || pkg.DevDependencies[tool.name] != "" {
					fmt.Fprintf(&b, "  [%s] = (Builtins.%s) {\n    dir = %s\n    prefix = %s\n    exclude = List(\"**/.mise/**\", \"**/node_modules/**\", \"**/dist/**\", \"**/pnpm-lock.yaml\", \"**/package-lock.json\")\n", pklQuote(project.Name+":"+tool.operation), tool.builtin, pklQuote(dir), pklList(append([]string{"mise", "exec", "--"}, prefix...)))
					if tool.name == "oxfmt" {
						// hk 2.0 resolves --list-different output against the root,
						// while oxfmt reports paths relative to this step's dir.
						// Use its ordinary read-only check before fixing instead.
						b.WriteString("    check_list_files = null\n")
					}
					b.WriteString("  }\n")
					continue
				}
				// Imported projects may use other tools. Retain their explicit
				// script contract, but never guess that a bare format script is read-only.
				script, fix := "lint", "lint:fix"
				if tool.operation == "format" {
					script, fix = "format:check", "format:fix"
				}
				if pkg.Scripts[script] == "" {
					continue
				}
				fmt.Fprintf(&b, "  [%s] {\n    dir = %s\n    glob = \"**/*\"\n    exclusive = true\n    check = new Command { argv = %s }\n", pklQuote(project.Name+":"+tool.operation), pklQuote(dir), pklList([]string{"mise", "exec", "--", pm, "run", script}))
				if pkg.Scripts[fix] != "" {
					fmt.Fprintf(&b, "    fix = new Command { argv = %s }\n", pklList([]string{"mise", "exec", "--", pm, "run", fix}))
				}
				b.WriteString("  }\n")
			}
		}
	}
	b.WriteString("}\n\nhooks {\n")
	b.WriteString("  [\"pre-commit\"] {\n    fix = false\n    stage = false\n    stash = \"git\"\n  }\n")
	b.WriteString("  [\"commit-msg\"] {\n    steps {\n      [\"conventional-commit\"] {\n        check = new Command { argv = List(\"hk\", \"util\", \"check-conventional-commit\", \"{{commit_msg_file}}\") }\n      }\n    }\n  }\n")
	b.WriteString("}\n")
	if err := p.Set(workspace.ManagedHooksConfigFilename, []byte(b.String()), 0o644); err != nil {
		return err
	}
	if userConfig == nil {
		if err := p.Set(workspace.HooksConfigFilename, []byte(userHooksStub), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func schemaURL(name string) string {
	return "package://github.com/jdx/hk/releases/download/v" + workspace.HKVersion + "/hk@" + workspace.HKVersion + "#/" + name
}

func pklQuote(value string) string { return strconv.Quote(value) }

func pklList(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = pklQuote(value)
	}
	return "List(" + strings.Join(quoted, ", ") + ")"
}

func packageExec(manager string) ([]string, error) {
	if manager != "pnpm" {
		return nil, i18n.Errorf("hooks.package_manager_unsupported", manager)
	}
	return []string{"pnpm", "exec"}, nil
}

func conflict(path, reason string) error {
	return cliErrors.New(cliErrors.HOOKS_CONFIG_CONFLICT, fmt.Sprintf("%s: %s", path, reason)).WithContext(map[string]any{"path": path})
}
