// types/api.ts mirrors the transport-neutral shapes exposed by the Go
// application layer.

// ──────────────────────────── error envelope ────────────────────────────

export interface RemediationStep {
	action: string;
	hint?: string;
	command?: string;
	destructive?: boolean;
}

export interface ErrorEnvelope {
	schema: "one-cli/error/v1";
	error: {
		code: string;
		message: string;
		context: Record<string, unknown>;
		remediation: RemediationStep[];
	};
}

// HttpError is what http.ts rejects with. status carries the HTTP code so
// callers can branch on 401/403/404 without needing to inspect the
// envelope.
export interface HttpError {
	status: number;
	code: string;
	message: string;
	context: Record<string, unknown>;
	remediation: RemediationStep[];
}

// ──────────────────────────── workspace overview ────────────────────────
//
// Mirrors workspace.Overview in internal/core/workspace/overview.go.
// Returned by registry-scoped Workspace overview routes.

export type OverviewIssueDomain = "env";
export type OverviewIssueSeverity = "missing";
export type OverviewIssueReason = "backend" | "profile";

export interface OverviewIssue {
	domain: OverviewIssueDomain;
	severity: OverviewIssueSeverity;
	message: string;
	reason?: OverviewIssueReason;
	backend?: string;
	profile?: string;
}

export type OverviewProjectKind = "app" | "service" | "package";

export interface OverviewProject {
	name: string;
	relativeDir: string;
	kind: OverviewProjectKind;
	toolchain?: string;
	domains?: Partial<Record<OverviewIssueDomain, string>>;
	issues?: OverviewIssue[];
}

export interface OverviewWorkspaceSummary {
	id?: string;
	name?: string;
	manifestVersion: number;
	defaultEnvironment?: string;
	environments?: string[];
	domains?: Partial<Record<OverviewIssueDomain, string>>;
}

export interface Overview {
	schema: "one-cli/workspace-overview/v1";
	present: boolean;
	root?: string;
	environment?: string;
	workspace?: OverviewWorkspaceSummary;
	projects?: OverviewProject[];
	issues?: OverviewIssue[];
}

// ───────────────────────── workspace registry ──────────────────────────

export type WorkspaceRegistryStatus =
	| "ready"
	| "missing"
	| "invalid"
	| "identity-missing"
	| "identity-conflict"
	| "uninitialized";

export interface WorkspaceRegistryEntry {
	entryId: string;
	id?: string;
	name: string;
	root: string;
	status: WorkspaceRegistryStatus;
	projectCount: number;
	lastSeenAt: string;
}

export interface WorkspacesResponse {
	schema: "one-cli/workspaces/v1";
	currentEntryId?: string;
	workspaces: WorkspaceRegistryEntry[];
}

// ─────────────────────────── project configuration ─────────────────────

export interface ProjectEnvironmentSettings {
	backend?: string;
	path?: string;
	inherits: boolean;
}

export interface ProjectSettings {
	name: string;
	relativeDir: string;
	kind: OverviewProjectKind;
	defaultEnvironment?: string;
	availableEnvironments?: string[];
	environment: ProjectEnvironmentSettings;
}

export interface ProjectSettingsResponse {
	schema: "one-cli/workspace-project/v1";
	root: string;
	environment?: string;
	revision: string;
	project: ProjectSettings;
}

// ─────────────────────────── Infisical secrets ─────────────────────────

export interface SecretListResponse {
	schema: "one-cli/env-list/v1";
	env: string;
	path: string;
	keys: string[];
	total: number;
}

export interface SecretValueResponse {
	schema: "one-cli/env-get/v1";
	env: string;
	path: string;
	key: string;
	value: string;
}

export interface SecretMutationResponse {
	schema: "one-cli/env-set/v1" | "one-cli/env-delete/v1";
	env: string;
	path: string;
	key: string;
	action?: "created" | "updated" | "unchanged";
	status?: "deleted";
}

export interface WorkspaceEnvironmentSettings {
	environments: string[];
	schema: string;
	revision: string;
	backend: string;
	projectId: string;
	siteUrl: string;
}
