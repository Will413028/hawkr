const BIGINT_VALUE_RE = /([:[,]\s*)(-?\d{16,})(\s*[,}\]])/g;

export function preserveBigInts(text: string): string {
	return text.replace(BIGINT_VALUE_RE, '$1"$2"$3');
}

export function parseJsonSafe<T = unknown>(text: string): T {
	return JSON.parse(preserveBigInts(text)) as T;
}

export async function readJsonSafe<T = unknown>(res: Response): Promise<T> {
	const text = await res.text();
	if (!text.trim()) return {} as T;
	return parseJsonSafe<T>(text);
}
