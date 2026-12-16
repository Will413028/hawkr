import type { Page } from "@playwright/test";

const TEST_GATEWAY_ORIGIN = new URL(
	process.env.API_BASE_URL ?? "http://127.0.0.1:9/api/v1",
).origin;

export async function proxyPublicGatewayReads(
	page: Page,
): Promise<() => Promise<void>> {
	await page.route("**/api/v1/public/**", async (route) => {
		if (route.request().method() !== "GET") {
			await route.continue();
			return;
		}
		const requestUrl = new URL(route.request().url());
		const upstreamUrl = new URL(
			`${requestUrl.pathname}${requestUrl.search}`,
			TEST_GATEWAY_ORIGIN,
		);
		const response = await route.fetch({ url: upstreamUrl.href });
		await route.fulfill({ response });
	});

	return async () => {
		if (page.isClosed()) return;
		await page.unrouteAll({ behavior: "ignoreErrors" });
	};
}
