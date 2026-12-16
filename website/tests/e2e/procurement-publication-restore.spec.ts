import { expect, test } from "@playwright/test";
import {
	seedStoredActiveRole,
	setupGatewayMocks,
} from "./helpers/mock-gateway";
import { mockProcurementUnary } from "./helpers/mock-procurement-connect";
import {
	publishedRfqJson,
	snapshotReadyJson,
} from "./helpers/mock-procurement-rfq";
import { gotoStreamed } from "./helpers/streamed-navigation";

const PROCUREMENT_PATH = "/account/messages/assistant/procurement";
const REQUEST_ID = "1234567890123456788";

test.describe("procurement assistant — 已發布成果的重整還原", {
	tag: ["@ui"],
}, () => {
	async function setupRestoredWorkspace(
		page: import("@playwright/test").Page,
		appBaseURL: string,
	) {
		const calls = { candidateSearches: 0, publications: 0 };

		await page.route("**/api/v1/**", (route) =>
			route.fulfill({
				status: 200,
				contentType: "application/json",
				body: JSON.stringify({ code: 0, data: {} }),
			}),
		);
		await seedStoredActiveRole(page, "buyer");
		await setupGatewayMocks(page, {
			identity: {
				accountId: "300",
				roles: ["buyer"],
			},
			session: "identity",
		});
		await page
			.context()
			.addCookies([{ name: "hk_session", value: "opaque", url: appBaseURL }]);

		await mockProcurementUnary(page, "StartCandidateSearch", () => {
			calls.candidateSearches += 1;
			return {};
		});
		await mockProcurementUnary(page, "ExecuteRfqPublication", () => {
			calls.publications += 1;
			return {};
		});
		await mockProcurementUnary(page, "ListConversations", () => ({
			conversations: [],
			nextPageToken: "",
		}));

		await mockProcurementUnary(page, "GetSnapshot", () =>
			snapshotReadyJson({ publishedRfq: publishedRfqJson() }),
		);

		await page.addInitScript(() => {
			sessionStorage.setItem("hawkr:initial-loader-seen", "1");
		});
		return calls;
	}

	test("桌面：重整後只有 publication、沒有候選，仍能開啟成果面板並重複開關", async ({
		page,
		baseURL,
	}) => {
		test.setTimeout(30_000);
		await page.setViewportSize({ width: 1440, height: 900 });
		const calls = await setupRestoredWorkspace(
			page,
			baseURL ?? "http://localhost:3000",
		);

		const response = await gotoStreamed(
			page,
			`${PROCUREMENT_PATH}?requestId=${REQUEST_ID}`,
		);
		expect(response?.status()).toBeLessThan(400);
		await expect(page.locator('[data-assistant-mode="live"]')).toBeVisible();

		const opener = page.getByTestId("agent-panel-open");
		await expect(opener).toBeVisible({ timeout: 10_000 });

		const panel = page.locator("#hawkr-agent-side-panel");
		await opener.click();
		await expect(panel).toBeVisible();

		await page.getByRole("button", { name: "回到對話" }).click();
		await expect(panel).toBeHidden();
		await opener.click();
		await expect(panel).toBeVisible();

		expect(calls.candidateSearches).toBe(0);
		expect(calls.publications).toBe(0);
	});

	test("手機：同一份還原狀態也能開啟成果面板", async ({ page, baseURL }) => {
		test.setTimeout(30_000);
		await page.setViewportSize({ width: 390, height: 844 });
		const calls = await setupRestoredWorkspace(
			page,
			baseURL ?? "http://localhost:3000",
		);

		const response = await gotoStreamed(
			page,
			`${PROCUREMENT_PATH}?requestId=${REQUEST_ID}`,
		);
		expect(response?.status()).toBeLessThan(400);
		await expect(page.locator('[data-assistant-mode="live"]')).toBeVisible();

		const opener = page.getByTestId("agent-panel-open");
		await expect(opener).toBeVisible({ timeout: 10_000 });
		await opener.click();
		await expect(page.locator("#hawkr-agent-side-panel")).toBeVisible();

		expect(calls.candidateSearches).toBe(0);
		expect(calls.publications).toBe(0);
	});
});
