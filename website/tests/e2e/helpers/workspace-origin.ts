export function workspaceBaseUrl(baseURL: string | undefined): string {
	const url = new URL(baseURL ?? "http://localhost:3000");
	url.hostname = "127.0.0.1";
	return url.origin;
}
