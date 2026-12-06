//go:build windows

package process

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func commandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	resolved := name
	if path, err := exec.LookPath(name); err == nil {
		resolved = path
	}
	if strings.EqualFold(filepath.Base(resolved), "cmd.exe") && len(args) >= 2 {
		switch strings.ToLower(args[len(args)-2]) {
		case "/c", "/k":
			// cmd.exe parses the final argument as shell source, rather than
			// CommandLineToArgvW argv. Go's default escaping turns quotes in
			// that source into \" and breaks quoted executable paths. /s strips
			// the outer quote pair; preserve every quote inside the command.
			cmd := exec.CommandContext(ctx, name)
			line := syscall.EscapeArg(cmd.Path)
			for _, arg := range args[:len(args)-1] {
				line += " " + syscall.EscapeArg(arg)
			}
			cmd.SysProcAttr = &syscall.SysProcAttr{
				CmdLine: line + ` "` + args[len(args)-1] + `"`,
			}
			return cmd
		}
	}
	ext := strings.ToLower(filepath.Ext(resolved))
	if ext != ".cmd" && ext != ".bat" {
		return exec.CommandContext(ctx, name, args...)
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	line := quoteCmdToken(resolved)
	for _, arg := range args {
		line += " " + quoteCmdToken(arg)
	}
	cmd := exec.CommandContext(ctx, comspec)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: quoteCmdToken(comspec) + ` /d /s /c "` + line + `"`,
	}
	return cmd
}

func quoteCmdToken(value string) string {
	// Inside double quotes, cmd.exe treats &, |, <, >, (, ), ^, and spaces as
	// literal characters; caret-escaping them inside quotes injects literal '^'
	// into paths such as "C:\Program Files (x86)\..." and semver ranges like "^1.0.0".
	// Format for CommandLineToArgvW first, then neutralize '%' and only caret-escape
	// cmd.exe metacharacters when outside cmd.exe's quote state.
	var argv strings.Builder
	argv.WriteByte('"')
	backslashes := 0
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			backslashes++
		case '"':
			for range backslashes*2 + 1 {
				argv.WriteByte('\\')
			}
			argv.WriteByte('"')
			backslashes = 0
		default:
			for range backslashes {
				argv.WriteByte('\\')
			}
			backslashes = 0
			argv.WriteByte(value[i])
		}
	}
	for range backslashes * 2 {
		argv.WriteByte('\\')
	}
	argv.WriteByte('"')

	quoted := argv.String()
	var out strings.Builder
	out.Grow(len(quoted))
	inQuotes := false
	for i := 0; i < len(quoted); i++ {
		ch := quoted[i]
		switch ch {
		case '"':
			inQuotes = !inQuotes
			out.WriteByte('"')
		case '%':
			if inQuotes {
				out.WriteString(`"^%"`)
			} else {
				out.WriteString(`^%`)
			}
		case '^', '&', '|', '<', '>', '(', ')', ' ', '\t':
			if !inQuotes {
				out.WriteByte('^')
			}
			out.WriteByte(ch)
		default:
			out.WriteByte(ch)
		}
	}
	return out.String()
}
