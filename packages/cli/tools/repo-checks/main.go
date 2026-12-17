package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func main() {
	if len(os.Args) != 2 {
		fatalf("usage: repo-checks <node-workspace|gofmt|consistency>")
	}
	root, err := findRepoRoot()
	if err != nil {
		fatalf("%v", err)
	}
	switch os.Args[1] {
	case "node-workspace":
		err = checkNodeWorkspace(root)
	case "gofmt":
		err = checkGoFormat(root)
	case "consistency":
		err = checkConsistency(root)
	default:
		fatalf("unknown check %q", os.Args[1])
	}
	if err != nil {
		fatalf("%v", err)
	}
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("repository root not found (go.work is missing)")
		}
		dir = parent
	}
}

func checkNodeWorkspace(root string) error {
	var problems []string
	locks, err := filepath.Glob(filepath.Join(root, "apps", "*", "pnpm-lock.yaml"))
	if err != nil {
		return err
	}
	problems = append(problems, locks...)

	manifests, err := filepath.Glob(filepath.Join(root, "apps", "*", "package.json"))
	if err != nil {
		return err
	}
	for _, path := range manifests {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var manifest map[string]json.RawMessage
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		if _, exists := manifest["packageManager"]; exists {
			problems = append(problems, path)
		}
	}
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return fmt.Errorf("Node workspace metadata must be owned by the repository root:\n%s", displayPaths(root, problems))
}

func checkGoFormat(root string) error {
	var changed []string
	for _, relativeRoot := range []string{"packages/cli", "packages/one-core", "services/dashboard"} {
		base := filepath.Join(root, filepath.FromSlash(relativeRoot))
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if strings.HasPrefix(entry.Name(), "_") {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) != ".go" {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			normalized := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
			formatted, err := format.Source(normalized)
			if err != nil {
				return fmt.Errorf("format %s: %w", relativePath(root, path), err)
			}
			if !bytes.Equal(normalized, formatted) {
				changed = append(changed, path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if len(changed) == 0 {
		return nil
	}
	sort.Strings(changed)
	return fmt.Errorf("files need gofmt — run 'mise run fmt' first:\n%s", displayPaths(root, changed))
}

func displayPaths(root string, paths []string) string {
	display := make([]string, 0, len(paths))
	for _, path := range paths {
		display = append(display, relativePath(root, path))
	}
	return strings.Join(display, "\n")
}

func relativePath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(relative)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

var printfVerbRE = regexp.MustCompile(`%(?:%|(?:\[\d+\])?[-+# 0]*(?:\*|\d+)?(?:\.(?:\*|\d+))?[vTtbcdoOqxXUeEfFgGspw])`)

func checkConsistency(root string) error {
	var problems []string
	problems = append(problems, checkGoLocalesAndTemplates(root)...)
	problems = append(problems, checkOfficialSkillsParity(root)...)
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return fmt.Errorf("consistency check failed:\n  %s", strings.Join(problems, "\n  "))
}

func loadLocaleMap(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func formatVerbs(s string) []string {
	matches := printfVerbRE.FindAllString(s, -1)
	var verbs []string
	for _, m := range matches {
		if m == "%%" {
			continue
		}
		verbs = append(verbs, m)
	}
	return verbs
}

func checkGoLocalesAndTemplates(root string) []string {
	var problems []string
	enPath := filepath.Join(root, "packages/one-core/pkg/platform/i18n/locales/en-US.json")
	zhPath := filepath.Join(root, "packages/one-core/pkg/platform/i18n/locales/zh-CN.json")
	en, err := loadLocaleMap(enPath)
	if err != nil {
		return []string{fmt.Sprintf("read en-US locale: %v", err)}
	}
	zh, err := loadLocaleMap(zhPath)
	if err != nil {
		return []string{fmt.Sprintf("read zh-CN locale: %v", err)}
	}
	for k, ev := range en {
		if strings.TrimSpace(ev) == "" {
			problems = append(problems, fmt.Sprintf("i18n en-US key %q is empty", k))
		}
		zv, ok := zh[k]
		if !ok {
			problems = append(problems, fmt.Sprintf("i18n key %q missing in zh-CN.json", k))
			continue
		}
		if strings.TrimSpace(zv) == "" {
			problems = append(problems, fmt.Sprintf("i18n zh-CN key %q is empty", k))
			continue
		}
		evVerbs, zvVerbs := formatVerbs(ev), formatVerbs(zv)
		if strings.Join(evVerbs, ",") != strings.Join(zvVerbs, ",") {
			problems = append(problems, fmt.Sprintf("i18n key %q format verbs mismatch: en-US=%v zh-CN=%v", k, evVerbs, zvVerbs))
		}
	}
	for k := range zh {
		if _, ok := en[k]; !ok {
			problems = append(problems, fmt.Sprintf("i18n key %q missing in en-US.json", k))
		}
	}

	regPath := filepath.Join(root, "packages/templates/registry.json")
	rawReg, err := os.ReadFile(regPath)
	if err != nil {
		return append(problems, fmt.Sprintf("read template registry: %v", err))
	}
	var reg struct {
		Templates []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"templates"`
	}
	if err := json.Unmarshal(rawReg, &reg); err != nil {
		return append(problems, fmt.Sprintf("parse template registry: %v", err))
	}
	for _, tmpl := range reg.Templates {
		nameKey := "template." + tmpl.ID + ".name"
		if en[nameKey] != tmpl.Name && zh[nameKey] != tmpl.Name {
			problems = append(problems, fmt.Sprintf("registry.json template %q name does not match %s in en-US.json or zh-CN.json", tmpl.ID, nameKey))
		}
		descKey := "template." + tmpl.ID + ".description"
		if en[descKey] != tmpl.Description && zh[descKey] != tmpl.Description {
			problems = append(problems, fmt.Sprintf("registry.json template %q description does not match %s in en-US.json or zh-CN.json", tmpl.ID, descKey))
		}
	}
	return problems
}

func checkOfficialSkillsParity(root string) []string {
	var problems []string
	srcBase := filepath.Join(root, "packages/agent-skills/skills")
	dstBase := filepath.Join(root, ".agents/skills")
	entries, err := os.ReadDir(srcBase)
	if err != nil {
		return []string{fmt.Sprintf("read agent-skills dir: %v", err)}
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillName := entry.Name()
		srcDir := filepath.Join(srcBase, skillName)
		dstDir := filepath.Join(dstBase, skillName)
		srcFiles := map[string][]byte{}
		_ = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			rel, _ := filepath.Rel(srcDir, path)
			b, err := os.ReadFile(path)
			if err != nil {
				problems = append(problems, fmt.Sprintf("read %s: %v", relativePath(root, path), err))
				return nil
			}
			srcFiles[filepath.ToSlash(rel)] = b
			return nil
		})
		dstFiles := map[string][]byte{}
		if _, err := os.Stat(dstDir); err != nil {
			problems = append(problems, fmt.Sprintf("official skill %q missing mirror at .agents/skills/%s", skillName, skillName))
			continue
		}
		_ = filepath.WalkDir(dstDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			rel, _ := filepath.Rel(dstDir, path)
			b, err := os.ReadFile(path)
			if err != nil {
				problems = append(problems, fmt.Sprintf("read %s: %v", relativePath(root, path), err))
				return nil
			}
			dstFiles[filepath.ToSlash(rel)] = b
			return nil
		})
		for rel, sb := range srcFiles {
			db, ok := dstFiles[rel]
			if !ok {
				problems = append(problems, fmt.Sprintf(".agents/skills/%s/%s missing (exists in packages/agent-skills/skills)", skillName, rel))
				continue
			}
			if !bytes.Equal(bytes.ReplaceAll(sb, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(db, []byte("\r\n"), []byte("\n"))) {
				problems = append(problems, fmt.Sprintf(".agents/skills/%s/%s drifted from packages/agent-skills/skills/%s/%s", skillName, rel, skillName, rel))
			}
		}
		for rel := range dstFiles {
			if _, ok := srcFiles[rel]; !ok {
				problems = append(problems, fmt.Sprintf(".agents/skills/%s/%s is stale (absent from packages/agent-skills/skills)", skillName, rel))
			}
		}
	}
	return problems
}
