package installation

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// LockTarget serializes replacements of a CLI binary, including symlink aliases.
func LockTarget(ctx context.Context, target string) (func(), error) {
	resolved := target
	if real, err := filepath.EvalSymlinks(target); err == nil {
		resolved = real
	} else {
		dir, dirErr := filepath.EvalSymlinks(filepath.Dir(target))
		if dirErr != nil {
			return nil, dirErr
		}
		resolved = filepath.Join(dir, filepath.Base(target))
	}
	lock := flock.New(filepath.Join(filepath.Dir(resolved), "."+filepath.Base(resolved)+".install.lock"))
	lockCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ok, err := lock.TryLockContext(lockCtx, 50*time.Millisecond)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return nil, i18n.Errorf("upgrade.install_locked")
	}
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, i18n.Errorf("upgrade.install_locked")
	}
	return func() { _ = lock.Unlock() }, nil
}
