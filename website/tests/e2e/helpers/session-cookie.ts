import type { Page } from "@playwright/test";
import { SESSION_COOKIE_NAME } from "../../../lib/auth/session-cookie";
import {
	encodeSessionValue,
	type SessionIdentity,
} from "./fake-session-upstream";

export async function signInWithSessionCookie(
	page: Page,
	identity: SessionIdentity,
): Promise<void> {
	const origin = `http://localhost:${process.env.PLAYWRIGHT_PORT || "3000"}`;
	const url = `${origin}/__e2e/session`;
	await page.route(url, (route) =>
		route.fulfill({
			status: 200,
			contentType: "text/html",
			headers: {
				"set-cookie": `${SESSION_COOKIE_NAME}=${encodeSessionValue(identity)}; Path=/; Secure; HttpOnly; SameSite=Lax`,
			},
			body: "<!doctype html><title>e2e session</title>",
		}),
	);
	try {
		await page.goto(url);
	} finally {
		await page.unroute(url);
	}
	const cookies = await page.context().cookies(origin);
	if (!cookies.some((c) => c.name === SESSION_COOKIE_NAME)) {
		throw new Error(
			`signInWithSessionCookie: ${SESSION_COOKIE_NAME} was not stored after the Set-Cookie response from ${url}`,
		);
	}
}
