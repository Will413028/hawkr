import { clientIdentityHeaders } from "@hawkr/api/connect/client-identity";

export const APP_VERSION = process.env.NEXT_PUBLIC_APP_VERSION?.trim() || "dev";

export function adminClientHeaders(): Record<string, string> {
	return clientIdentityHeaders("admin", APP_VERSION);
}
