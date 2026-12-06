import type { To } from "react-router-dom";

export const DASHBOARD_ENVIRONMENTS = ["dev", "staging", "prod"] as const;

export type DashboardEnvironment = string;

export function isDashboardEnvironment(value: string | null): value is DashboardEnvironment {
	return value !== null && /^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$/.test(value);
}

export function environmentFromSearch(search: string): DashboardEnvironment {
	const requested = new URLSearchParams(search).get("env");
	return isDashboardEnvironment(requested) ? requested : "dev";
}

/** Keep the selected environment when navigating between workspace pages. */
export function preserveEnvironment(to: To, currentSearch: string): To {
	const requested = new URLSearchParams(currentSearch).get("env");
	if (!isDashboardEnvironment(requested)) return to;
	const target = typeof to === "string" ? new URL(to, "http://one.local") : to;
	const parameters = new URLSearchParams(target.search);
	parameters.set("env", requested);
	const search = `?${parameters}`;
	return typeof to === "string"
		? `${target.pathname}${search}${target.hash ?? ""}`
		: { ...to, search };
}
