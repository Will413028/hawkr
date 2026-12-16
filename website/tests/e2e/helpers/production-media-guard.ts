export const DEFAULT_TEST_MEDIA_HOSTNAME = "test-media.example.com";

export function testMediaHostname(
	env: Record<string, string | undefined> = process.env,
): string {
	const base = env.NEXT_PUBLIC_MEDIA_BASE_URL?.trim();
	if (base) {
		try {
			return new URL(base).hostname.toLowerCase().replace(/\.+$/, "");
		} catch {}
	}
	return DEFAULT_TEST_MEDIA_HOSTNAME;
}

export const TEST_MEDIA_HOSTNAME = testMediaHostname();

function normalizedHostname(url: string, baseUrl?: string): string | null {
	try {
		return new URL(url, baseUrl).hostname.toLowerCase().replace(/\.+$/, "");
	} catch {
		return null;
	}
}

export function isProductionArtifact(flavor: string | undefined): boolean {
	return flavor?.trim().toLowerCase() === "prod";
}

export function isForbiddenProductionMediaReference(
	flavor: string | undefined,
	url: string,
	baseUrl?: string,
): boolean {
	return (
		isProductionArtifact(flavor) &&
		normalizedHostname(url, baseUrl) === TEST_MEDIA_HOSTNAME
	);
}
