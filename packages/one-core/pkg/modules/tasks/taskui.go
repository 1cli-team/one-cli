package tasks

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"time"
)

// UIGraph is the transport-neutral task dependency graph handed to a CLI TUI.
type UIGraph struct {
	Entries []string
	Tasks   []UITask
}

// UITask describes one task node in UIGraph.
type UITask struct {
	Name         string
	Dependencies []string
	WaitFor      []string
}

// UIState is an immutable lifecycle snapshot for one running task.
type UIState struct {
	Name, Status       string
	StartedAt, EndedAt time.Time
	ExitCode           int
}

// UIRunner plugs an optional interactive terminal UI into task execution
// without coupling one-core to BubbleTea or terminal libraries.
type UIRunner interface {
	Mode(request string, count int, in io.Reader, out io.Writer) string
	ColorEnvironment(env []string) []string
	Run(ctx context.Context, cancel context.CancelFunc, child *exec.Cmd, graph UIGraph, in io.Reader, out io.Writer, snapshot func() []UIState) error
}

// taskGraph projects an already-selected plan; it never schedules tasks or
// changes the commands. Runtime identities also match Process Compose's emitted labels.
func taskGraph(p *Plan) UIGraph {
	canonical := func(name string) string {
		if strings.HasPrefix(name, "//") {
			return name
		}
		return "//:" + name
	}
	identities := map[string]string{}
	for _, task := range p.Tasks {
		identities[task.Name] = canonical(task.runtimeName())
	}
	graph := UIGraph{}
	for _, entry := range p.Entries {
		if name, ok := identities[entry]; ok {
			graph.Entries = append(graph.Entries, name)
		}
	}
	added := map[string]bool{}
	for _, task := range p.Tasks {
		name := identities[task.Name]
		if added[name] {
			continue
		}
		added[name] = true
		node := UITask{Name: name}
		seen := map[string]bool{}
		for _, pattern := range task.Dependencies {
			if !strings.HasPrefix(pattern, "//") {
				scope, _, _ := strings.Cut(task.Name, ":")
				pattern = scope + ":" + pattern
			}
			for _, candidate := range p.Tasks {
				dep := identities[candidate.Name]
				if candidate.Name == pattern && !seen[dep] {
					node.Dependencies = append(node.Dependencies, dep)
					seen[dep] = true
				}
			}
		}
		for _, wait := range task.waitFor {
			if dep, ok := identities[wait]; ok && !seen[dep] {
				node.WaitFor = append(node.WaitFor, dep)
				seen[dep] = true
			}
		}

		graph.Tasks = append(graph.Tasks, node)
	}
	return graph
}
