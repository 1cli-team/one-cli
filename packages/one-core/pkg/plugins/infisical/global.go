package infisical

import (
	"context"

	remote "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/internal/remote"
)

// Global variables are independent of workspace resolution. Both transports
// use these operations, which verify the active session and saved location.
type GlobalLocation = remote.GlobalLocation
type GlobalListing = remote.GlobalListing
type GlobalSecretValue = remote.GlobalSecretValue
type GlobalSecretMutation = remote.GlobalSecretMutation
type RemoteEnvironment = remote.RemoteEnvironment
type RemoteProject = remote.RemoteProject

func Projects(ctx context.Context) ([]RemoteProject, error)          { return remote.Projects(ctx) }
func Project(ctx context.Context, id string) (*RemoteProject, error) { return remote.Project(ctx, id) }
func LoadGlobalLocation() (*GlobalLocation, error)                   { return remote.LoadGlobalLocation() }
func BindGlobal(ctx context.Context, id, env string) (*GlobalLocation, error) {
	return remote.BindGlobal(ctx, id, env)
}
func ListGlobal(ctx context.Context, env, path string) (*GlobalListing, error) {
	return remote.ListGlobal(ctx, env, path)
}
func GetGlobalSecret(ctx context.Context, env, path, key string) (*GlobalSecretValue, error) {
	return remote.GetGlobalSecret(ctx, env, path, key)
}
func CreateGlobalSecret(ctx context.Context, env, path, key, value string) (*GlobalSecretMutation, error) {
	return remote.CreateGlobalSecret(ctx, env, path, key, value)
}
func UpdateGlobalSecret(ctx context.Context, env, path, key, value string) (*GlobalSecretMutation, error) {
	return remote.UpdateGlobalSecret(ctx, env, path, key, value)
}
func DeleteGlobalSecret(ctx context.Context, env, path, key string) (*GlobalSecretMutation, error) {
	return remote.DeleteGlobalSecret(ctx, env, path, key)
}
func CreateGlobalFolder(ctx context.Context, env, path, name string) error {
	return remote.CreateGlobalFolder(ctx, env, path, name)
}

func GlobalSummary(ctx context.Context) (*GlobalLocation, []RemoteEnvironment, error) {
	return remote.GlobalSummary(ctx)
}

func CreateRemoteProject(ctx context.Context, name string) (*RemoteProject, error) {
	return remote.CreateRemoteProject(ctx, name)
}
func BindDefaultGlobal(ctx context.Context, env string) (*GlobalLocation, error) {
	return remote.BindDefaultGlobal(ctx, env)
}
