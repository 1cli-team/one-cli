package infisicalsession

import (
	"context"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
)

func readSessionSecret() ([]byte, error) { return localdb.Get(context.Background(), "account-session") }
func writeSessionSecret(raw []byte) error {
	return localdb.Set(context.Background(), "account-session", raw)
}
