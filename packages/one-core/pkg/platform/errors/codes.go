// Package errors centralises every CLI error code with its default
// remediation hints. This is the single source of truth — callers pass the
// Code constants from this package rather than raw string literals.
package errors

import "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/output"

// Code is a typed string for error codes so misuse is a compile-time error.
type Code string

// Code constants.
const (
	// Generic / lifecycle.
	ONE_CLI_ERROR         Code = "ONE_CLI_ERROR"
	UNKNOWN_COMMAND       Code = "UNKNOWN_COMMAND"
	PROMPT_CANCELLED      Code = "PROMPT_CANCELLED"
	OUTPUT_MARSHAL_FAILED Code = "OUTPUT_MARSHAL_FAILED"

	// Optional tool runtime.
	RUNTIME_INVALID          Code = "RUNTIME_INVALID"
	MISE_NOT_FOUND           Code = "MISE_NOT_FOUND"
	MISE_VERSION_UNSUPPORTED Code = "MISE_VERSION_UNSUPPORTED"
	MISE_CONFIG_CONFLICT     Code = "MISE_CONFIG_CONFLICT"
	HOOKS_CONFIG_CONFLICT    Code = "HOOKS_CONFIG_CONFLICT"
	MISE_INSTALL_FAILED      Code = "MISE_INSTALL_FAILED"

	// Workspace / project.
	NOT_ONE_PROJECT            Code = "NOT_ONE_PROJECT"
	INVALID_NAME               Code = "INVALID_NAME"
	PROJECT_NAME_REQUIRED      Code = "PROJECT_NAME_REQUIRED"
	EXISTING_TARGET_NOT_EMPTY  Code = "EXISTING_TARGET_NOT_EMPTY"
	TARGET_EXISTS              Code = "TARGET_EXISTS"
	WORKSPACE_NESTED_FORBIDDEN Code = "WORKSPACE_NESTED_FORBIDDEN"

	// Registry / template.
	REGISTRY_INVALID         Code = "REGISTRY_INVALID"
	NO_TEMPLATES             Code = "NO_TEMPLATES"
	TEMPLATE_NOT_FOUND       Code = "TEMPLATE_NOT_FOUND"
	TEMPLATE_REQUIRED        Code = "TEMPLATE_REQUIRED"
	SUBPROJECT_NAME_REQUIRED Code = "SUBPROJECT_NAME_REQUIRED"

	// Manifest.
	MANIFEST_INVALID Code = "MANIFEST_INVALID"

	// Environment backend & workspace selection.
	BACKEND_ID_UNKNOWN         Code = "BACKEND_ID_UNKNOWN"
	SUBPROJECT_NOT_FOUND       Code = "SUBPROJECT_NOT_FOUND"
	BACKEND_VERB_NOT_SUPPORTED Code = "BACKEND_VERB_NOT_SUPPORTED"
	PREFERENCES_FILE_INVALID   Code = "PREFERENCES_FILE_INVALID"
	PREFERENCES_INVALID        Code = "PREFERENCES_INVALID"

	// Env vars — input validation (provider-agnostic).
	ENV_INVALID_ENV_NAME       Code = "ENV_INVALID_ENV_NAME"
	ENV_INVALID_KEY            Code = "ENV_INVALID_KEY"
	ENV_SET_KEY_REQUIRED       Code = "ENV_SET_KEY_REQUIRED"
	ENV_SET_OVERWRITE_REQUIRED Code = "ENV_SET_OVERWRITE_REQUIRED"
	ENV_SET_VALUE_REQUIRED     Code = "ENV_SET_VALUE_REQUIRED"
	ENV_KEY_NOT_FOUND          Code = "ENV_KEY_NOT_FOUND"
	ENV_UNKNOWN_ENVIRONMENT    Code = "ENV_UNKNOWN_ENVIRONMENT"
	ENV_BACKEND_INVALID        Code = "ENV_BACKEND_INVALID"

	// Secrets — Infisical.
	INFISICAL_NOT_CONFIGURED           Code = "INFISICAL_NOT_CONFIGURED"
	INFISICAL_AUTH_MISSING             Code = "INFISICAL_AUTH_MISSING"
	INFISICAL_AUTH_FAILED              Code = "INFISICAL_AUTH_FAILED"
	INFISICAL_PROJECT_NOT_FOUND        Code = "INFISICAL_PROJECT_NOT_FOUND"
	INFISICAL_PROJECT_NAME_TAKEN       Code = "INFISICAL_PROJECT_NAME_TAKEN"
	INFISICAL_PROJECT_CREATE_FORBIDDEN Code = "INFISICAL_PROJECT_CREATE_FORBIDDEN"
	INFISICAL_NETWORK_ERROR            Code = "INFISICAL_NETWORK_ERROR"
	INFISICAL_API_ERROR                Code = "INFISICAL_API_ERROR"
	INFISICAL_FOLDER_NOT_FOUND         Code = "INFISICAL_FOLDER_NOT_FOUND"

	// Exec.
	RUN_COMMAND_NOT_FOUND Code = "RUN_COMMAND_NOT_FOUND"
	RUN_USAGE_INVALID     Code = "RUN_USAGE_INVALID"

	// Local Dashboard HTTP API.
	SERVE_BIND_FORBIDDEN    Code = "SERVE_BIND_FORBIDDEN"
	SERVE_MANIFEST_CONFLICT Code = "SERVE_MANIFEST_CONFLICT"
	SERVE_PAYLOAD_INVALID   Code = "SERVE_PAYLOAD_INVALID"
)

// Definition holds default remediation steps associated with a Code.
type Definition struct {
	Remediation []output.Remediation
}

// Codes maps error codes to their default remediation definitions.
var Codes = map[Code]Definition{
	UNKNOWN_COMMAND:              {Remediation: []output.Remediation{{Action: "show-help", Hint: "查看可用命令", Command: "one --help"}}},
	NOT_ONE_PROJECT:              {Remediation: []output.Remediation{{Action: "create-workspace", Hint: "当前目录缺少 one.manifest.toml；请先创建工作区，或 cd 到已有工作区", Command: "one create <dir>"}}},
	INVALID_NAME:                 {Remediation: []output.Remediation{{Action: "use-valid-name", Hint: "用 kebab-case；空格替换为 -"}}},
	PROJECT_NAME_REQUIRED:        {Remediation: []output.Remediation{{Action: "provide-name", Hint: "把工作区目录作为位置参数", Command: "one create <workspace-directory>"}}},
	EXISTING_TARGET_NOT_EMPTY:    {Remediation: []output.Remediation{{Action: "use-different-dir", Hint: "换一个空的目标目录"}}},
	TARGET_EXISTS:                {Remediation: []output.Remediation{{Action: "use-different-name", Hint: "换一个 --name"}}},
	WORKSPACE_NESTED_FORBIDDEN:   {Remediation: []output.Remediation{{Action: "use-add", Hint: "用 one add 在当前工作区添加模块", Command: "one add <template> --name <module-name>"}, {Action: "create-elsewhere", Hint: "或换到工作区外的目录再 one create"}}},
	TEMPLATE_NOT_FOUND:           {Remediation: []output.Remediation{{Action: "list-templates", Hint: "查看所有可用模板 ID", Command: "one templates -o json"}}},
	TEMPLATE_REQUIRED:            {Remediation: []output.Remediation{{Action: "specify-template", Hint: "把 template ID 作为位置参数", Command: "one add <template-id> --name <module-name>"}}},
	SUBPROJECT_NAME_REQUIRED:     {Remediation: []output.Remediation{{Action: "provide-name", Hint: "传入 --name", Command: "one add <template-id> --name <module-name>"}}},
	SUBPROJECT_NOT_FOUND:         {Remediation: []output.Remediation{{Action: "list-projects", Hint: "Check the module name or switch to its directory."}}},
	ENV_SET_OVERWRITE_REQUIRED:   {Remediation: []output.Remediation{{Action: "confirm-overwrite", Hint: "加 --yes 确认覆盖"}}},
	ENV_UNKNOWN_ENVIRONMENT:      {Remediation: []output.Remediation{{Action: "use-existing-env", Hint: "Choose an available environment with --env.", Command: "one env"}}},
	INFISICAL_NOT_CONFIGURED:     {Remediation: []output.Remediation{{Action: "set-first-variable", Hint: "Explicitly bind an Infisical project with one env bind first.", Command: "one env bind"}}},
	INFISICAL_AUTH_MISSING:       {Remediation: []output.Remediation{{Action: "login", Command: "one login"}}},
	INFISICAL_AUTH_FAILED:        {Remediation: []output.Remediation{{Action: "login", Command: "one login"}}},
	INFISICAL_PROJECT_NAME_TAKEN: {Remediation: []output.Remediation{{Action: "use-explicit-name", Hint: "在 Dashboard 选择已有项目，或修改工作区名称后重试"}}},
	INFISICAL_FOLDER_NOT_FOUND: {Remediation: []output.Remediation{
		{Action: "check-env-name", Hint: "确认 --env 名是否拼对（dev / staging / prod 等）"},
		{Action: "create-folder", Hint: "在该 folder 下写入第一个环境变量值时会自动创建", Command: "one env set --env <env> -p <name|path> KEY value"},
		{Action: "verify-path", Hint: "或在 Infisical UI 里确认 folder 是否存在"},
	}},
	RUN_COMMAND_NOT_FOUND: {Remediation: []output.Remediation{
		{Action: "check-spelling", Hint: "确认命令名拼写正确"},
		{Action: "use-package-runner", Hint: "对于 npm script，使用包管理器调用", Command: "one exec -- npm run <script>"},
	}},
	RUN_USAGE_INVALID:       {Remediation: []output.Remediation{{Action: "use-run-separator", Hint: "用 -- 分隔 One CLI 参数和子进程命令", Command: "one exec [module] -- <cmd> [args...]"}}},
	SERVE_BIND_FORBIDDEN:    {Remediation: []output.Remediation{{Action: "open-dashboard", Hint: "Open the launch link printed by one serve"}}},
	SERVE_MANIFEST_CONFLICT: {Remediation: []output.Remediation{{Action: "reload-manifest", Hint: "重新加载 Workspace 配置，确认磁盘上的新修改后再应用草稿"}}},
}

// Definition returns the metadata for a code, or zero-value if unknown.
func (c Code) Definition() Definition {
	return Codes[c]
}
