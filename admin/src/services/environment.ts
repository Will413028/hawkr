"use client";

import { APP_ENV } from "./app-env";

export type Environment = "local" | "dev" | "prod";

function buildMediaUrl(path: string | undefined): string {
	if (!path) return "";
	if (path.startsWith("http")) return path;
	return path.startsWith("/") ? path : `/${path}`;
}

export const environmentService = {
	getEnvironment: (): Environment => APP_ENV,
	buildMediaUrl,
};

export function useEnvironment() {
	return {
		environment: APP_ENV,
		buildMediaUrl: (path: string | undefined) => buildMediaUrl(path),
	};
}
