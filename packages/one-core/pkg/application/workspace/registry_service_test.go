package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegistryRootDefinitelyMissingPreservesUnmountedExternalVolumes(t *testing.T) {
	tests := []struct {
		name     string
		root     string
		existing map[string]bool
		want     bool
	}{
		{
			name:     "macOS unmounted /Volumes drive is not pruned",
			root:     "/Volumes/ExternalSSD/projects/my-ws",
			existing: map[string]bool{"/": true},
			want:     false,
		},
		{
			name:     "macOS mounted /Volumes drive with deleted workspace is pruned",
			root:     "/Volumes/ExternalSSD/projects/my-ws",
			existing: map[string]bool{"/": true, "/Volumes/ExternalSSD": true},
			want:     true,
		},
		{
			name:     "Linux unmounted /mnt share is not pruned",
			root:     "/mnt/nas/repos/ws",
			existing: map[string]bool{"/": true},
			want:     false,
		},
		{
			name:     "Linux unmounted /run/media removable drive is not pruned",
			root:     "/run/media/alice/usb/ws",
			existing: map[string]bool{"/": true, "/run/media/alice": true},
			want:     false,
		},
		{
			name:     "local missing workspace on root volume is pruned",
			root:     "/Users/alice/work/deleted-ws",
			existing: map[string]bool{"/": true},
			want:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stat := func(path string) error {
				if tc.existing[filepath.ToSlash(filepath.Clean(path))] {
					return nil
				}
				return os.ErrNotExist
			}
			got := registryRootDefinitelyMissingWithStat(tc.root, stat)
			if got != tc.want {
				t.Fatalf("registryRootDefinitelyMissingWithStat(%q) = %v, want %v", tc.root, got, tc.want)
			}
		})
	}
}
