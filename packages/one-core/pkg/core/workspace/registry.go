package workspace

import "time"

// RegistrySchemaVersion is the current workspace registry schema version.
const RegistrySchemaVersion = 1

// Registry stores logical workspaces and their checkout locations. Each
// checkout manifest remains the source of truth for projects and configuration.
type Registry struct {
	Version    int             `json:"version"`
	Workspaces []RegistryEntry `json:"workspaces"`
}

// RegistryEntry is one durable pointer to a workspace on this machine.
// EntryID is a machine-local opaque identifier, while WorkspaceID comes from
// one.manifest.toml.
type RegistryEntry struct {
	EntryID      string    `json:"entryId"`
	WorkspaceID  string    `json:"workspaceId,omitempty"`
	Name         string    `json:"name,omitempty"`
	Root         string    `json:"root"`
	RegisteredAt time.Time `json:"registeredAt"`
	LastSeenAt   time.Time `json:"lastSeenAt"`
	LastSeenBy   string    `json:"lastSeenBy,omitempty"`
	GitCommonDir string    `json:"gitCommonDir,omitempty"`
}
