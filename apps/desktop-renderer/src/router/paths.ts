export function workspacePath(entryId: string): string {
	return `/workspaces/${encodeURIComponent(entryId)}`;
}

export function workspaceVariablesPath(entryId: string, projectName?: string): string {
	const base = `${workspacePath(entryId)}/environment-variables`;
	return projectName ? `${base}/${encodeURIComponent(projectName)}` : base;
}

export function legacyWorkspaceLocation(entryId: string, search: string) {
	const parameters = new URLSearchParams(search);
	const project = parameters.get("project");
	parameters.delete("project");
	parameters.delete("tab");
	return {
		pathname: workspaceVariablesPath(entryId, project || undefined),
		search: parameters.size ? `?${parameters}` : "",
	};
}
