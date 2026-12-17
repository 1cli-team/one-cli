package workspace

// HooksConfigFilename is the user-owned hk configuration discovered by hk from
// the workspace root. ManagedHooksConfigFilename stores One's generated defaults,
// which .config/hk.pkl amends by default.
// Pin the executable and its embedded Pkl schema together.
const (
	HooksConfigFilename        = ".config/hk.pkl"
	ManagedHooksConfigFilename = ".config/hk.one.pkl"
	HKVersion                  = "2.0.0"
	HKTool                     = "aqua:jdx/hk"
)
