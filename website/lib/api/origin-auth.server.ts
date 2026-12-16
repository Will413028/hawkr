const VERSION = 1;

const DOMAIN = "hkorigin1:";

const HEADER_NAME = "X-HK-Origin-Auth";

function resolveSigner(): { secret: string; ci: boolean } | null {
	const ci = process.env.ORIGIN_AUTH_CI_SECRET?.trim();
	if (ci) return { secret: ci, ci: true };
	const main = process.env.ORIGIN_AUTH_SECRET?.trim();
	if (main) return { secret: main, ci: false };
	return null;
}

const keyCache = new Map<string, Promise<CryptoKey>>();

function hmacKey(secret: string): Promise<CryptoKey> {
	const cached = keyCache.get(secret);
	if (cached) return cached;
	const imported = crypto.subtle.importKey(
		"raw",
		new TextEncoder().encode(secret),
		{ name: "HMAC", hash: "SHA-256" },
		false,
		["sign"],
	);
	keyCache.set(secret, imported);
	return imported;
}

function base64url(bytes: Uint8Array): string {
	let binary = "";
	for (const byte of bytes) binary += String.fromCharCode(byte);
	return btoa(binary)
		.replace(/\+/g, "-")
		.replace(/\//g, "_")
		.replace(/=+$/, "");
}

export interface OriginAuthInput {
	method: string;

	url: string;

	visitorIp?: string | null;
}

function pathOf(url: string): string {
	try {
		return new URL(url, "https://origin-auth.invalid").pathname;
	} catch {
		return url;
	}
}

export async function signOriginAuth(
	input: OriginAuthInput,
): Promise<string | null> {
	const signer = resolveSigner();
	if (!signer) return null;
	const visitorIp = input.visitorIp?.trim();
	try {
		const payload: Record<string, unknown> = {
			v: VERSION,
			p: signer.ci ? "ci" : visitorIp ? "visitor" : "ssr",
			ts: Math.floor(Date.now() / 1000),
			m: input.method.toUpperCase(),
			u: pathOf(input.url),
		};
		if (!signer.ci && visitorIp) payload.ip = visitorIp;
		const body = base64url(new TextEncoder().encode(JSON.stringify(payload)));
		const mac = await crypto.subtle.sign(
			"HMAC",
			await hmacKey(signer.secret),
			new TextEncoder().encode(DOMAIN + body),
		);
		return `${body}.${base64url(new Uint8Array(mac))}`;
	} catch {
		return null;
	}
}

export const ORIGIN_AUTH_HEADER = HEADER_NAME;
