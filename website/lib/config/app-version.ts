import { clientIdentityHeaders } from "@hawkr/api/connect/client-identity";

export const APP_VERSION = process.env.NEXT_PUBLIC_APP_VERSION?.trim() || "dev";

export function webClientHeaders(
	isBrowser = typeof window !== "undefined",
): Record<string, string> {
	return clientIdentityHeaders(isBrowser ? "web" : "web-server", APP_VERSION);
}
