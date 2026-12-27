import { expect, test } from "@playwright/test";
import { expectNoAxeViolations } from "./helpers/axe";
import {
	connectRequestMessage,
	enforcementJson,
	fulfillConnect,
	GET_MY_ENFORCEMENT_URL,
	LIST_MY_ENFORCEMENTS_URL,
	SUBMIT_ENFORCEMENT_APPEAL_URL,
	seedStoredActiveRole,
	setupGatewayMocks,
} from "./helpers/mock-gateway";

const ID = "0190a000-0000-7000-8000-000000000001";

test("停權帳號從橫幅走到詳情、送出申覆、看到審查中", {
	tag: ["@ui"],
}, async ({ page }) => {
	await setupGatewayMocks(page, {
		identity: { accountId: "1", roles: ["buyer"], suspended: true },
		session: "identity",
	});
	await seedStoredActiveRole(page, "buyer");
	let current = enforcementJson({ id: ID });
	await page.route(LIST_MY_ENFORCEMENTS_URL, (route) => {
		void fulfillConnect(route, { enforcements: [current] });
	});
	await page.route(GET_MY_ENFORCEMENT_URL, (route) => {
		void fulfillConnect(route, { enforcement: current });
	});
	const submitted: Record<string, unknown>[] = [];
	await page.route(SUBMIT_ENFORCEMENT_APPEAL_URL, (route) => {
		submitted.push(connectRequestMessage(route));
		current = enforcementJson({
			id: ID,
			canAppeal: false,
			appeal: {
				state: "MEASURE_REQUEST_STATE_PENDING",
				reason: "這是誤判",
				submitTime: "2026-01-02T00:00:00Z",
			},
		});
		void fulfillConnect(route, { enforcement: current });
	});

	await page.goto("/account/settings");
	await expect(
		page.getByRole("status").filter({ hasText: "帳號已停權" }),
	).toBeVisible();
	await expect(page.getByRole("heading", { name: "帳號受限" })).toHaveCount(0);

	await page
		.getByRole("status")
		.filter({ hasText: "帳號已停權" })
		.getByRole("link", { name: "查看詳情" })
		.click();
	await expect(page).toHaveURL(/\/account\/enforcements$/);
	await page.locator("main").getByRole("link", { name: /停權/ }).click();
	await expect(page).toHaveURL(new RegExp(`/account/enforcements/${ID}$`));
	await expectNoAxeViolations(page, "enforcement detail");

	await page.getByLabel("申覆理由").fill("這是誤判");
	await page.getByRole("button", { name: "送出申覆" }).click();
	await expect(page.getByText("申覆審核中")).toBeVisible();
	await expect(page.getByRole("button", { name: "送出申覆" })).toHaveCount(0);
	expect(submitted).toHaveLength(1);
	expect(submitted[0]).toMatchObject({
		enforcementId: ID,
		reason: "這是誤判",
	});
});

test("受限帳號看到橫幅", { tag: ["@ui"] }, async ({ page }) => {
	await setupGatewayMocks(page, {
		identity: { accountId: "1", roles: ["buyer"], restricted: true },
		session: "identity",
	});
	await seedStoredActiveRole(page, "buyer");

	await page.goto("/account/settings");

	const banner = page.getByRole("status").filter({ hasText: "買家功能受限" });
	await expect(banner).toBeVisible();
	await expect(banner.getByRole("link", { name: "查看詳情" })).toHaveAttribute(
		"href",
		"/account/enforcements",
	);
});
