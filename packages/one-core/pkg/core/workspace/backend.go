package workspace

const (
	EnvBackendInfisical = "infisical"
)

// EnvBackend returns infisical when the workspace has an env binding, otherwise empty.
func EnvBackend(m *Manifest) string {
	if m == nil || m.Env == nil {
		return ""
	}
	return EnvBackendInfisical
}

// EnvironmentEnabled reports whether the workspace has an Infisical binding.
func EnvironmentEnabled(m *Manifest, relativeDir string) bool {
	return m != nil && m.Env != nil && m.Env.ProjectID != ""
}
