"use client";

import { AdminError, adminErrorText } from "@/lib/error-text";
import { ApiClientError } from "./api-error";
import { AuthService } from "./auth";
import { environmentService } from "./environment";

interface RequestOptions extends RequestInit {
	headers?: HeadersInit;

	timeoutMs?: number;
}

const DEFAULT_TIMEOUT_MS = 10000;

export async function request<T>(
	endpoint: string,
	options: RequestOptions = {},
): Promise<T | null> {
	const headers: HeadersInit = {
		"Content-Type": "application/json",
		...(options.headers || {}),
	};

	const { timeoutMs = DEFAULT_TIMEOUT_MS, ...init } = options;
	const config: RequestInit = {
		...init,
		headers,
	};

	const controller = new AbortController();
	const timeoutId = setTimeout(() => controller.abort(), timeoutMs);
	config.signal = controller.signal;

	try {
		const baseUrl = environmentService.getGatewayUrl();
		const response = await fetch(`${baseUrl}${endpoint}`, config);
		clearTimeout(timeoutId);

		if (response.status === 401) {
			console.warn("API returned 401 for:", endpoint);
			AuthService.sessionExpired();
			throw new AdminError("session.denied");
		}

		if (response.status === 404) {
			console.warn("API returned 404 for:", endpoint);
			const data = await response.json().catch(() => null);
			throw new ApiClientError(
				data?.message || adminErrorText("api.endpointMissing"),
				data?.code,
				data?.traceId,
				data?.data,
			);
		}

		const data = await response.json();

		if (data && typeof data.code === "number") {
			if (data.code === 401) {
				console.warn("API returned code 401 for:", endpoint);
				throw new AdminError("session.denied");
			}
			if (data.code !== 0) {
				throw new ApiClientError(
					data.message || `API Error Code: ${data.code}`,
					data.code,
					data.traceId,
					data.data,
				);
			}
		}

		if (!response.ok) {
			throw new ApiClientError(
				data.message || "API Request Failed",
				data.code,
				data.traceId,
				data.data,
			);
		}

		return data as T;
	} catch (error: unknown) {
		clearTimeout(timeoutId);
		if (error instanceof Error && error.name === "AbortError") {
			console.error("API Request Timed Out");
			throw new AdminError("api.timeout");
		}
		console.error("API Error:", error);
		throw error;
	}
}

export const api = {
	get: <T>(url: string) => request<T>(url, { method: "GET" }),
	post: <T>(url: string, body: unknown) =>
		request<T>(url, { method: "POST", body: JSON.stringify(body) }),
	put: <T>(url: string, body: unknown) =>
		request<T>(url, { method: "PUT", body: JSON.stringify(body) }),
	patch: <T>(url: string, body: unknown) =>
		request<T>(url, { method: "PATCH", body: JSON.stringify(body) }),
	delete: <T>(url: string) => request<T>(url, { method: "DELETE" }),
};
