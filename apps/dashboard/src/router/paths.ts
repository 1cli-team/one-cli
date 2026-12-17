export function workspacePath(entryId: string): string {
	return `/workspaces/${encodeURIComponent(entryId)}`;
}

export function workspaceVariablesPath(entryId: string, projectName?: string): string {
	const base = `${workspacePath(entryId)}/environment-variables`;
	return projectName ? `${base}/${encodeURIComponent(projectName)}` : base;
}
