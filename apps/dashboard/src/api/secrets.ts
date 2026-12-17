import { workspaceBasePath } from "@/api/workspaces";
import http from "@/lib/http";
import type { SecretMutationResponse, SecretTreeResponse, SecretValueResponse } from "@/types/api";

function secretSearch(environment: string, project?: string): string {
	const search = new URLSearchParams({ env: environment });
	if (project) search.set("project", project);
	return search.toString();
}

function secretsUrl(entryId: string, environment: string, project?: string) {
	return `${workspaceBasePath(entryId)}/secrets?${secretSearch(environment, project)}`;
}

export function secretTreeKey(entryId: string, environment: string) {
	return `${workspaceBasePath(entryId)}/secret-tree?${new URLSearchParams({ env: environment })}`;
}

export async function getSecretTree(entryId: string, environment: string) {
	return http.get<SecretTreeResponse>(secretTreeKey(entryId, environment));
}

function secretPath(
	entryId: string,
	environment: string,
	project: string | undefined,
	key: string,
) {
	return `${workspaceBasePath(entryId)}/secrets/${encodeURIComponent(key)}?${secretSearch(environment, project)}`;
}

export async function revealSecret(
	entryId: string,
	environment: string,
	project: string | undefined,
	key: string,
) {
	return http.get<SecretValueResponse>(secretPath(entryId, environment, project, key));
}

export async function createSecret(
	entryId: string,
	environment: string,
	project: string | undefined,
	key: string,
	value: string,
) {
	return http.post<SecretMutationResponse>(secretsUrl(entryId, environment, project), {
		key,
		value,
	});
}

export async function updateSecret(
	entryId: string,
	environment: string,
	project: string | undefined,
	key: string,
	value: string,
) {
	return http.put<SecretMutationResponse>(secretPath(entryId, environment, project, key), {
		value,
	});
}

export async function deleteSecret(
	entryId: string,
	environment: string,
	project: string | undefined,
	key: string,
) {
	return http.delete<SecretMutationResponse>(secretPath(entryId, environment, project, key));
}
