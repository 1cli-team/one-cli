package workspace

import "time"

// RegistrySchemaVersion is the current on-disk workspaces.json schema.
const RegistrySchemaVersion = 1

// Registry stores logical workspaces and their checkout locations. Each
// checkout manifest remains the source of truth for projects and configuration.
type Registry struct {
	Version                 int             `json:"version"`
	Workspaces              []RegistryEntry `json:"workspaces"`
	GitRepositoriesImported bool            `json:"gitRepositoriesImported,omitempty"`
}

// RegistryEntry is one durable pointer to a workspace on this machine.
// EntryID is a machine-local opaque identifier, while WorkspaceID comes from
// one.manifest.toml and may be empty for legacy manifests.
type RegistryEntry struct {
	EntryID                string                   `json:"entryId"`
	WorkspaceID            string                   `json:"workspaceId,omitempty"`
	Name                   string                   `json:"name,omitempty"`
	Root                   string                   `json:"root"`
	RegisteredAt           time.Time                `json:"registeredAt"`
	LastSeenAt             time.Time                `json:"lastSeenAt"`
	LastSeenBy             string                   `json:"lastSeenBy,omitempty"`
	GitCommonDir           string                   `json:"gitCommonDir,omitempty"`
	LegacyGitWorkspacePath string                   `json:"gitWorkspacePath,omitempty"`
	LegacyWorktrees        []LegacyRegistryWorktree `json:"worktrees,omitempty"`
	Aliases                []RegistryAlias          `json:"aliases,omitempty"`
}

// Older v1 files cached checkouts under their primary workspace.
type LegacyRegistryWorktree struct {
	ID   string `json:"id"`
	Root string `json:"root"`
}

type RegistryAlias struct {
	EntryID          string `json:"entryId"`
	LegacyWorktreeID string `json:"worktreeId,omitempty"`
}
