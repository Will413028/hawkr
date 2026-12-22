export interface WorkspaceEnv {
	NODE_ENV?: string;
	WORKSPACE_ORIGIN?: string;
}

function workspaceUrl(env: WorkspaceEnv): URL | null {
	const raw = env.WORKSPACE_ORIGIN?.trim();
	if (!raw) return null;
	try {
		const url = new URL(raw);
		return url.protocol === "https:" || url.protocol === "http:" ? url : null;
	} catch {
		return null;
	}
}

export function workspaceOrigin(
	env: WorkspaceEnv = process.env,
): string | null {
	return workspaceUrl(env)?.origin ?? null;
}

export function workspaceHostname(
	env: WorkspaceEnv = process.env,
): string | null {
	return workspaceUrl(env)?.hostname ?? null;
}

export function requestHost(request: Request): string {
	return (
		request.headers.get("host") ?? new URL(request.url).host
	).toLowerCase();
}

export function isDedicatedWorkspaceHost(
	host: string | null,
	env: WorkspaceEnv = process.env,
): boolean {
	const url = workspaceUrl(env);
	return url !== null && host !== null && host.toLowerCase() === url.host;
}

export function servesWorkspace(
	host: string | null,
	env: WorkspaceEnv = process.env,
): boolean {
	if (!env.WORKSPACE_ORIGIN?.trim()) return env.NODE_ENV !== "production";
	return isDedicatedWorkspaceHost(host, env);
}

export function assertWorkspaceConfigured(
	flavor: string,
	env: WorkspaceEnv = process.env,
): void {
	if (flavor === "prod" && !workspaceOrigin(env)) {
		throw new Error(
			"WORKSPACE_ORIGIN is required for the production flavor: set it to the delegated workspace origin",
		);
	}
}

export function workspaceHostRewrites(env: WorkspaceEnv = process.env): {
	source: string;
	destination: string;
	has: { type: "host"; value: string }[];
}[] {
	const hostname = workspaceHostname(env);
	if (!hostname) return [];
	return [
		{
			source: "/api/:path((?!csp-report$|connect/[^/]+PublicService/[^/]+$).*)",
			destination: "/api/workspace-denied",
			has: [{ type: "host", value: hostname.replaceAll(".", "\\.") }],
		},
	];
}
