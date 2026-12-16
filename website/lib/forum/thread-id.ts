const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

export function canonicalThreadId(raw: string): string | null {
	const id = raw.toLowerCase();
	return UUID.test(id) ? id : null;
}
