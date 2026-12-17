// api/workspace.ts exposes Manifest projections, environment binding, and
// workspace-scoped settings. Remote secret operations live in api/secrets.ts.

import { workspaceBasePath } from "@/api/workspaces";
import http from "@/lib/http";
import type { Overview, WorkspaceEnvironmentSettings } from "@/types/api";

function withEnvironment(path: string, environment?: string): string {
	const selected = environment?.trim();
	if (!selected) return path;
	const search = new URLSearchParams({ env: selected });
	return `${path}?${search.toString()}`;
}

export function overviewKeyFor(entryId: string, environment?: string): string {
	return withEnvironment(`${workspaceBasePath(entryId)}/overview`, environment);
}

export async function getOverview(entryId: string, environment?: string): Promise<Overview> {
	return http.get<Overview>(overviewKeyFor(entryId, environment));
}

export function workspaceEnvironmentKey(entryId: string, environment?: string): string {
	return withEnvironment(`${workspaceBasePath(entryId)}/environment`, environment);
}

export async function getWorkspaceEnvironment(
	entryId: string,
	environment?: string,
): Promise<WorkspaceEnvironmentSettings> {
	return http.get<WorkspaceEnvironmentSettings>(workspaceEnvironmentKey(entryId, environment));
}

interface WorkspaceBinding {
	project_id: string;
	project_name?: string;
	created: boolean;
	requested_name?: string;
	environments: string[];
}

export function bindWorkspaceEnvironment(
	entryId: string,
	input: { revision: string; create: boolean; projectId?: string },
): Promise<WorkspaceBinding> {
	return http.post<WorkspaceBinding>(`${workspaceBasePath(entryId)}/environment/bind`, input, {
		timeout: 120000,
	});
}
