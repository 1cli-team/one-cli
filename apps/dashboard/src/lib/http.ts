// http.ts wires axios to the Go server in services/dashboard.
//
// Differences from the source template:
//   - No `{ success, code, message, data }` envelope unwrap. The Go server
//     returns the payload directly (or an `one-cli/error/v1` envelope on
//     failures).
//   - Errors reject with HttpError carrying the full envelope so React UI
//     can surface remediation steps.

import axios, { type AxiosInstance, type AxiosRequestConfig, AxiosError } from "axios";
import i18n from "@/lib/i18n";
import type { ErrorEnvelope, HttpError } from "@/types/api";

// Cookies are shared by ports on the same loopback host. Bind requests to
// the browser origin as well; storing the origin-scoped proof in localStorage
// allows opening links in new tabs on the same origin without losing access.
const sessionKey = "one-dashboard-session";
export function setBrowserSession(proof: string) {
	try {
		localStorage.setItem(sessionKey, proof);
	} catch {
		sessionStorage.setItem(sessionKey, proof);
	}
}
function getBrowserSession(): string {
	try {
		return localStorage.getItem(sessionKey) ?? sessionStorage.getItem(sessionKey) ?? "";
	} catch {
		return sessionStorage.getItem(sessionKey) ?? "";
	}
}

class HttpClient {
	private instance: AxiosInstance;

	constructor() {
		this.instance = axios.create({
			baseURL: "/api",
			allowAbsoluteUrls: false,
			timeout: 10000,
			headers: {
				"Content-Type": "application/json",
			},
		});
	}

	private toHttpError(err: unknown): HttpError {
		if (err instanceof AxiosError && err.response) {
			const status = err.response.status;
			const data = err.response.data as Partial<ErrorEnvelope> | undefined;
			if (
				typeof data === "object" &&
				data &&
				"error" in data &&
				typeof data.error === "object" &&
				data.error !== null
			) {
				return {
					status,
					code: data.error.code,
					message: data.error.message,
					context: data.error.context ?? {},
					remediation: data.error.remediation ?? [],
				};
			}
			return {
				status,
				code: "HTTP_" + status,
				message: err.message,
				context: {},
				remediation: [],
			};
		}
		if (err instanceof AxiosError && err.request) {
			return {
				status: 0,
				code: "NETWORK_ERROR",
				message: i18n.t("http.networkError"),
				context: {},
				remediation: [],
			};
		}
		return {
			status: 0,
			code: "INTERNAL_ERROR",
			message: err instanceof Error ? err.message : String(err),
			context: {},
			remediation: [],
		};
	}

	private async request<T>(
		method: string,
		url: string,
		data?: unknown,
		config?: AxiosRequestConfig,
	): Promise<T> {
		try {
			const response = await this.instance.request<T>({
				...config,
				headers: {
					...config?.headers,
					"X-One-Dashboard": getBrowserSession(),
				},
				url,
				method,
				data,
			});
			return response.data;
		} catch (err) {
			throw this.toHttpError(err);
		}
	}
	get<T = unknown>(url: string, config?: AxiosRequestConfig) {
		return this.request<T>("GET", url, undefined, config);
	}
	post<T = unknown>(url: string, body?: unknown, config?: AxiosRequestConfig) {
		return this.request<T>("POST", url, body, config);
	}
	put<T = unknown>(url: string, body?: unknown, config?: AxiosRequestConfig) {
		return this.request<T>("PUT", url, body, config);
	}
	delete<T = unknown>(url: string, config?: AxiosRequestConfig) {
		return this.request<T>("DELETE", url, undefined, config);
	}
}
export const http = new HttpClient();
export default http;
