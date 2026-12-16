export function getVisitorIp(request: { headers: Headers }): string | null {
	return request.headers.get("x-real-ip")?.trim() || null;
}
