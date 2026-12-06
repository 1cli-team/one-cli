package workspace

import (
	"context"

	core "github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	registryport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/workspaceregistry"
)

// load upgrades legacy registration records under the same lock used to register local directories.
func (s *RegistryService) load(ctx context.Context) (core.Registry, error) {
	registry, err := s.repository.Load(ctx)
	if err != nil || !s.needsRegistryUpgrade(registry) {
		return registry, err
	}
	err = s.repository.Update(ctx, func(current *core.Registry) error {
		if err := s.upgradeRegistry(current); err != nil {
			return err
		}
		registry = cloneWorkspaceRegistry(*current)
		return nil
	})
	return registry, err
}

func (s *RegistryService) needsRegistryUpgrade(registry core.Registry) bool {
	if !registry.GitRepositoriesImported && s.legacyGit != nil {
		return true
	}
	for _, entry := range registry.Workspaces {
		if entry.LegacyWorktrees != nil || entry.LegacyGitWorkspacePath != "" {
			return true
		}
	}
	return false
}

func (s *RegistryService) upgradeRegistry(registry *core.Registry) error {
	var entries []registryport.LegacyRepository
	if !registry.GitRepositoriesImported && s.legacyGit != nil {
		var err error
		entries, err = s.legacyGit()
		if err != nil {
			return err
		}
	}
	return UpgradeLegacyRegistry(registry, entries)
}

// UpgradeLegacyRegistry restores individually registered checkout identities before publishing a flat registry.
func UpgradeLegacyRegistry(registry *core.Registry, repositories []registryport.LegacyRepository) error {
	if !registry.GitRepositoriesImported {
		for _, entry := range repositories {
			known := false
			for index, current := range registry.Workspaces {
				if current.EntryID == entry.ID || current.GitCommonDir == entry.CommonDir {
					addRegistryAlias(&registry.Workspaces[index], core.RegistryAlias{EntryID: entry.ID})
					known = true
					break
				}
			}
			if !known {
				registry.Workspaces = append(registry.Workspaces, core.RegistryEntry{
					EntryID: entry.ID, Name: entry.Name, Root: entry.Path, GitCommonDir: entry.CommonDir,
					RegisteredAt: entry.RegisteredAt, LastSeenAt: entry.LastOpenedAt, LastSeenBy: "git-migration",
				})
			}
		}
		registry.GitRepositoriesImported = true
	}
	// An alias with a checkout ID was an explicitly registered directory before
	// the previous version combined it with the primary workspace. Restore its
	// path and ID. Other cached checkouts were discovered automatically.
	original := registry.Workspaces
	entries := make([]core.RegistryEntry, len(original))
	byRoot := make(map[string]int, len(original))
	byID := make(map[string]bool, len(original))
	for index, entry := range original {
		if len(entry.LegacyWorktrees) > 0 && registryRootDefinitelyMissing(entry.Root) {
			for _, checkout := range entry.LegacyWorktrees {
				state := inspectWorkspaceRoot(checkout.Root)
				if state.status == WorkspaceStatusReady && (entry.WorkspaceID == "" || state.id == entry.WorkspaceID) {
					entry.Root = checkout.Root
					break
				}
			}
		}
		entry.LegacyWorktrees = nil
		entry.LegacyGitWorkspacePath = ""
		entry.Aliases = nil
		entries[index] = entry
		byRoot[entry.Root] = index
		byID[entry.EntryID] = true
	}
	for index, entry := range original {
		roots := make(map[string]string, len(entry.LegacyWorktrees))
		for _, checkout := range entry.LegacyWorktrees {
			roots[checkout.ID] = checkout.Root
		}
		for _, alias := range entry.Aliases {
			if byID[alias.EntryID] || alias.EntryID == "" {
				continue
			}
			byID[alias.EntryID] = true
			root := roots[alias.LegacyWorktreeID]
			// Keep an alias to a vanished directory unavailable for writes.
			if root == "" && alias.LegacyWorktreeID != "" {
				addRegistryAlias(&entries[index], alias)
				continue
			}
			if root == "" {
				root = entries[index].Root
			}
			if existing, ok := byRoot[root]; ok {
				addRegistryAlias(&entries[existing], core.RegistryAlias{EntryID: alias.EntryID})
				continue
			}
			restored := entries[index]
			restored.EntryID, restored.Root, restored.Aliases = alias.EntryID, root, nil
			byRoot[root] = len(entries)
			entries = append(entries, restored)
		}
	}
	registry.Workspaces = entries
	return nil
}

func addRegistryAlias(entry *core.RegistryEntry, alias core.RegistryAlias) {
	if alias.EntryID == entry.EntryID {
		return
	}
	for _, existing := range entry.Aliases {
		if existing.EntryID == alias.EntryID {
			return
		}
	}
	entry.Aliases = append(entry.Aliases, alias)
}

func findRegistryEntry(registry core.Registry, id string) (*core.RegistryEntry, bool) {
	for index := range registry.Workspaces {
		entry := &registry.Workspaces[index]
		if entry.EntryID == id {
			return entry, true
		}
		for _, alias := range entry.Aliases {
			if alias.EntryID == id && alias.LegacyWorktreeID == "" {
				return entry, true
			}
		}
	}
	return nil, false
}
