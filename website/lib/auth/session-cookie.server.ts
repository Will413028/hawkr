import { cookies } from "next/headers";
import { SESSION_COOKIE_NAME } from "./session-cookie";

export async function sessionCookieHeader(): Promise<string | null> {
	try {
		const value = (await cookies()).get(SESSION_COOKIE_NAME)?.value;
		return value ? `${SESSION_COOKIE_NAME}=${value}` : null;
	} catch (error) {
		if (error instanceof Error && "digest" in error) throw error;
		return null;
	}
}
