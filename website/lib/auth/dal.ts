import "server-only";

import { cache } from "react";
import { fetchSession, SESSION_UNAVAILABLE } from "@/lib/api/auth";
import { defaultLocale } from "@/lib/intl/locales";
import { sessionCookieHeader } from "./session-cookie.server";
import type { SessionState } from "./session-state";

export const SESSION_READ_TIMEOUT_MS = 5_000;

export const verifySession = cache(async (): Promise<SessionState> => {
	let cookie: string | null;
	try {
		cookie = await sessionCookieHeader();
	} catch (error) {
		if (error instanceof Error && "digest" in error) throw error;
		return { status: "unavailable" };
	}
	if (!cookie) return { status: "guest" };
	return classifySession(() =>
		fetchSession({
			cookie,
			locale: defaultLocale,
			signal: AbortSignal.timeout(SESSION_READ_TIMEOUT_MS),
		}),
	);
});

export async function classifySession(
	read: () => Promise<Awaited<ReturnType<typeof fetchSession>>>,
): Promise<SessionState> {
	try {
		const result = await read();
		if (result === SESSION_UNAVAILABLE) return { status: "unavailable" };
		if (result === null) return { status: "guest" };
		return { status: "signedIn", identity: result };
	} catch {
		return { status: "unavailable" };
	}
}
