import { expect, type Page, test } from "@playwright/test";
import { gotoStreamed } from "./helpers/streamed-navigation";

const MOBILE_SHELL = {
	offline: false,
	latency: 150,
	downloadThroughput: (1600 * 1024) / 8,
	uploadThroughput: (750 * 1024) / 8,
	connectionType: "cellular3g",
} as const;

const LATE_IMAGE_MS = 6_000;

const OBSERVATION_MS = LATE_IMAGE_MS + 4_000;

const AVATAR_GLOB = "**/i/avatar/**";
const AVATAR_SELECTOR = 'img[src*="/i/avatar/"]';

const ONE_PIXEL_PNG = Buffer.from(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
	"base64",
);

interface AvatarSample {
	t: number;
	n: number;
}

declare global {
	interface Window {
		__hkAvatarSamples?: AvatarSample[];
		__hkResetAvatarSamples?: () => void;
	}
}

async function installAvatarCounter(page: Page, selector: string) {
	await page.evaluate((sel) => {
		let origin = performance.now();
		const samples: { t: number; n: number }[] = [];
		window.__hkAvatarSamples = samples;
		window.__hkResetAvatarSamples = () => {
			origin = performance.now();
			samples.length = 0;
		};
		const sample = () => {
			samples.push({
				t: Math.round(performance.now() - origin),
				n: document.querySelectorAll(sel).length,
			});
		};
		sample();
		new MutationObserver(sample).observe(document.documentElement, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: ["src"],
		});
		setInterval(sample, 100);
	}, selector);
}

test.describe.configure({ timeout: 300_000 });

test.describe("avatar survives a slow image on an SPA navigation (#430 D10)", () => {
	test("the <img> is never unmounted, and a 6s-late image still paints", {
		tag: ["@ui", "@live"],
	}, async ({ page }) => {
		await gotoStreamed(page, "/");
		await expect(page.locator(".initial-loader")).toBeHidden({
			timeout: 60_000,
		});

		const cdp = await page.context().newCDPSession(page);
		await cdp.send("Network.enable");
		await cdp.send("Network.setCacheDisabled", { cacheDisabled: true });
		await cdp.send("Network.emulateNetworkConditions", MOBILE_SHELL);

		let avatarRequests = 0;
		await page.route(AVATAR_GLOB, async (route) => {
			avatarRequests += 1;
			await new Promise((resolve) => setTimeout(resolve, LATE_IMAGE_MS));
			await route.fulfill({
				status: 200,
				contentType: "image/png",
				body: ONE_PIXEL_PNG,
				headers: { "cache-control": "no-store" },
			});
		});

		await installAvatarCounter(page, AVATAR_SELECTOR);

		const marketDocumentRequests: string[] = [];
		page.on("request", (request) => {
			if (
				request.resourceType() === "document" &&
				new URL(request.url()).pathname.startsWith("/market/products")
			) {
				marketDocumentRequests.push(request.url());
			}
		});

		const toMarket = page
			.locator('.home-chip[href="/market/products"]')
			.first();
		await expect(toMarket).toBeVisible({ timeout: 60_000 });
		await toMarket.click();
		await expect(page).toHaveURL(/\/market\/products/, { timeout: 120_000 });

		await expect(
			page.locator('[data-hk-market-products-hydrated="true"]'),
		).toBeAttached({ timeout: 120_000 });
		await expect(page.locator(AVATAR_SELECTOR).first()).toBeAttached({
			timeout: 60_000,
		});

		await page.evaluate(() => window.__hkResetAvatarSamples?.());
		await page.waitForTimeout(OBSERVATION_MS);

		const samples = (await page.evaluate(
			() => window.__hkAvatarSamples ?? [],
		)) as AvatarSample[];

		expect(
			marketDocumentRequests,
			"the click caused a full page load — the soft navigation this condition depends on did not happen, so nothing here was actually tested",
		).toEqual([]);
		expect(
			avatarRequests,
			"no avatar image was requested — the fixture, not the component, is broken",
		).toBeGreaterThan(0);
		expect(
			samples.length,
			"the in-page counter produced no samples",
		).toBeGreaterThan(OBSERVATION_MS / 1000);
		expect(
			samples[0].n,
			"the observation window opened with no avatar in the DOM",
		).toBeGreaterThan(0);

		const collapsed = samples.filter((s) => s.n === 0);
		expect(
			collapsed,
			`avatar <img> count fell to 0 while the requests were still in flight — the element was unmounted mid-request. First collapse at t=${collapsed[0]?.t}ms of a ${OBSERVATION_MS}ms window that opened with ${samples[0].n} avatars`,
		).toEqual([]);

		await expect
			.poll(
				() =>
					page.evaluate((sel) => {
						const imgs = Array.from(
							document.querySelectorAll<HTMLImageElement>(sel),
						);
						return imgs.filter((img) => img.complete && img.naturalWidth > 0)
							.length;
					}, AVATAR_SELECTOR),
				{
					timeout: 60_000,
					message:
						"the 6s-late avatar never painted: the element survived but no image arrived in it",
				},
			)
			.toBeGreaterThan(0);
	});
});
