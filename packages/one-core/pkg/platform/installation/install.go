package installation

import (
	"context"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// LockTarget serializes replacements of a CLI binary, including symlink aliases.
func LockTarget(ctx context.Context, target string) (func(), error) {
	dir, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(dir, "."+filepath.Base(target)+".install.lock"))
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 50*time.Millisecond)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, i18n.Errorf("upgrade.install_locked")
	}
	return func() { _ = lock.Unlock() }, nil
}
