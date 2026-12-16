import { expect, test } from "@playwright/test";
import { OTHER_STORE } from "./helpers/fake-social-fixtures";

const LOADER_KEY = "hawkr:initial-loader-seen";

test.describe("公開評價頁的共用分頁", { tag: ["@ui"] }, () => {
	test.beforeEach(async ({ page }, testInfo) => {
		test.skip(
			testInfo.project.name !== "chromium",
			"Explicit viewport matrix runs once in the Chromium project.",
		);
		await page.addInitScript((loaderKey) => {
			sessionStorage.setItem(loaderKey, "1");
		}, LOADER_KEY);
	});

	test("320–480px 共用分頁維持單行且只在元件內捲動", async ({ page }) => {
		test.setTimeout(60_000);
		await page.route(
			/\/api\/connect\/hawkr\.review\.v1alpha1\.ReviewPublicService\/ListStoreReviews(?:\?|$)/,
			async (route) => {
				await route.fulfill({
					status: 200,
					contentType: "application/json",
					body: JSON.stringify({ reviews: [], nextPageToken: "page-token" }),
				});
			},
		);

		for (const width of [320, 393, 480, 481, 768, 1440]) {
			await page.setViewportSize({ width, height: 900 });
			await page.goto(`/sellers/${OTHER_STORE.storeCode}/reviews?page=5`);

			const previous = page.getByRole("button", {
				name: "上一頁",
				exact: true,
			});
			await expect(previous).toBeVisible();
			const rail = previous.locator("..");
			const viewport = rail.locator("..");
			await expect(rail.locator(":scope > *")).toHaveCount(9);
			await expect(rail.getByRole("button")).toHaveCount(7);
			await expect(
				rail.getByRole("button", { name: "下一頁", exact: true }),
			).toBeVisible();

			const geometry = await viewport.evaluate((node) => {
				const host = node as HTMLElement;
				const inner = host.firstElementChild as HTMLElement;
				const hostRect = host.getBoundingClientRect();
				const controls = Array.from(inner.children) as HTMLElement[];
				const rects = controls.map((control) =>
					control.getBoundingClientRect(),
				);
				return {
					clientWidth: host.clientWidth,
					scrollWidth: host.scrollWidth,
					firstLeft: rects[0]?.left ?? 0,
					lastRight: rects.at(-1)?.right ?? 0,
					hostLeft: hostRect.left,
					hostRight: hostRect.right,
					lineCounts: controls.map((control) => {
						const range = document.createRange();
						range.selectNodeContents(control);
						return {
							label: control.textContent?.trim() ?? "",
							lines: Array.from(range.getClientRects()).filter(
								(rect) => rect.width > 0 && rect.height > 0,
							).length,
						};
					}),
					documentOverflow: Math.max(
						0,
						document.documentElement.scrollWidth -
							document.documentElement.clientWidth,
					),
				};
			});

			expect(geometry.firstLeft).toBeGreaterThanOrEqual(geometry.hostLeft - 1);
			expect(geometry.documentOverflow).toBe(0);
			for (const label of geometry.lineCounts) {
				expect(label.lines, label.label).toBe(1);
			}

			if (width <= 481) {
				expect(geometry.scrollWidth).toBeGreaterThan(geometry.clientWidth);
			} else {
				expect(geometry.scrollWidth).toBeLessThanOrEqual(
					geometry.clientWidth + 1,
				);
				expect(geometry.lastRight).toBeLessThanOrEqual(geometry.hostRight + 1);
			}

			await viewport.evaluate((node) => {
				const host = node as HTMLElement;
				host.scrollLeft = host.scrollWidth;
			});
			await expect
				.poll(async () => {
					return viewport.evaluate((node) => {
						const host = node as HTMLElement;
						const hostRect = host.getBoundingClientRect();
						const rail = host.firstElementChild as HTMLElement;
						const lastRect = rail.lastElementChild?.getBoundingClientRect();
						return {
							leftInside: (lastRect?.left ?? 0) >= hostRect.left - 1,
							rightInside: (lastRect?.right ?? 0) <= hostRect.right + 1,
						};
					});
				})
				.toEqual({ leftInside: true, rightInside: true });
		}
	});
});
