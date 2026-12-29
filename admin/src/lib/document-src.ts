const ADMIN_FILES_PREFIX = "/api/files/admin/";

export function documentSrc(viewUri: string): string | undefined {
	if (!viewUri.startsWith(ADMIN_FILES_PREFIX)) return undefined;
	if (viewUri.includes("//") || viewUri.includes("..")) return undefined;
	if (/[\s\\?#]/u.test(viewUri)) return undefined;
	return `/api/bff${viewUri}`;
}
