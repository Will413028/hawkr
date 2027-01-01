import type { DescMethodUnary } from "@bufbuild/protobuf";
import { CouponAdminService } from "@hawkr/api/gen/hawkr/admin/coupon/v1alpha1/coupon_pb";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import {
	test as base,
	expect,
	type Page,
	type TestInfo,
} from "@playwright/test";
import {
	ADMIN_EMAIL,
	accounts,
	admins,
	SHARED_EMAIL,
	serveDirectory,
	stores,
} from "./helpers/directory";
import { FakeBff } from "./helpers/fake-bff";

const test = base.extend<{ bff: FakeBff }>({
	bff: async ({ page }, use) => {
		const bff = new FakeBff();
		serveDirectory(bff);
		await bff.install(page);
		await use(bff);
		expect(bff.unhandled).toEqual([]);
	},
});

interface Picker {
	kind: string;
	path: string;
	prepare?: (page: Page) => Promise<void>;
	label: string | RegExp;
	keyword: string;
	missingKeyword: string;
	lookup: DescMethodUnary;
	options: readonly string[];
	chosenText: string;
	chosenId: string;
	expectSent: (page: Page, bff: FakeBff) => Promise<void>;
}

async function applySessionFilters(page: Page) {
	await page.getByRole("button", { name: "套用篩選" }).click();
}

const pickers: readonly Picker[] = [
	{
		kind: "store",
		path: "/admin/delegated-operations",
		label: "店家",
		keyword: SHARED_EMAIL,
		missingKeyword: "nobody@example.com",
		lookup: IdentityAdminService.method.listAccounts,
		options: [stores[0].storeCode, stores[1].storeCode],
		chosenText: stores[1].storeName,
		chosenId: stores[1].id,
		expectSent: async (page, bff) => {
			await applySessionFilters(page);
			await expect
				.poll(
					() =>
						bff.lastRequest(DelegationAdminService.method.listSessions)
							?.storeId,
				)
				.toBe(stores[1].id);
		},
	},
	{
		kind: "admin",
		path: "/admin/delegated-operations",
		label: "操作者",
		keyword: ADMIN_EMAIL,
		missingKeyword: "nobody@hawkr.example",
		lookup: IdentityAdminService.method.listAdmins,
		options: [ADMIN_EMAIL, ADMIN_EMAIL],
		chosenText: ADMIN_EMAIL,
		chosenId: admins[1].id,
		expectSent: async (page, bff) => {
			await applySessionFilters(page);
			await expect
				.poll(
					() =>
						bff.lastRequest(DelegationAdminService.method.listSessions)
							?.adminId,
				)
				.toBe(admins[1].id);
		},
	},
	{
		kind: "buyer",
		path: "/admin/coupons",
		prepare: async (page) => {
			await page.getByRole("tab", { name: "買家持券查詢" }).click();
		},
		label: "買家",
		keyword: SHARED_EMAIL,
		missingKeyword: "nobody@example.com",
		lookup: IdentityAdminService.method.listAccounts,
		options: [SHARED_EMAIL, SHARED_EMAIL],
		chosenText: SHARED_EMAIL,
		chosenId: accounts[1].buyerId,
		expectSent: async (_page, bff) => {
			await expect
				.poll(
					() =>
						bff.lastRequest(CouponAdminService.method.listBuyerVouchers)
							?.buyerId,
				)
				.toBe(accounts[1].buyerId);
		},
	},
	{
		kind: "authority-account",
		path: "/admin/authority-orders/new",
		label: /^賣家帳號/,
		keyword: SHARED_EMAIL,
		missingKeyword: "nobody@example.com",
		lookup: IdentityAdminService.method.listAccounts,
		options: [SHARED_EMAIL, SHARED_EMAIL],
		chosenText: SHARED_EMAIL,
		chosenId: accounts[1].id,
		expectSent: async (_page, bff) => {
			await expect
				.poll(
					() =>
						bff.lastRequest(SellerAdminService.method.listStores)?.accountId,
				)
				.toBe(accounts[1].id);
		},
	},
];

async function openPicker(page: Page, picker: Picker) {
	await page.goto(picker.path);
	await picker.prepare?.(page);
	const input = page.getByLabel(picker.label, { exact: true });
	const root = page.locator(".search-select").filter({ has: input });
	return {
		input,
		root,
		search: root.getByRole("button", { name: "搜尋", exact: true }),
		options: root
			.getByRole("list", { name: /的搜尋結果$/ })
			.locator(".search-select__option"),
		selected: root.locator(".search-select__selected li"),
	};
}

async function inputOffset(view: Awaited<ReturnType<typeof openPicker>>) {
	const [input, root] = await Promise.all([
		view.input.boundingBox(),
		view.root.boundingBox(),
	]);
	if (!input || !root) throw new Error("the picker is not visible");
	return input.y - root.y;
}

async function capture(page: Page, testInfo: TestInfo, name: string) {
	await page.screenshot({
		path: `screenshots/${testInfo.project.name}/${name}.png`,
		fullPage: true,
	});
}

for (const picker of pickers) {
	test.describe(`${picker.kind} picker`, () => {
		test("lists every match and sends the chosen one", async ({
			page,
			bff,
		}, testInfo) => {
			const view = await openPicker(page, picker);
			const offset = await inputOffset(view);
			await view.input.fill(picker.keyword);
			await view.input.press("Enter");
			await expect(view.options).toHaveCount(picker.options.length);
			for (const [index, text] of picker.options.entries())
				await expect(view.options.nth(index)).toContainText(text);
			await expect(view.root).not.toContainText(picker.chosenId);
			await capture(page, testInfo, `${picker.kind}-results`);

			await view.options.nth(1).click();
			await expect(view.selected).toHaveCount(1);
			await expect(view.selected).toContainText(picker.chosenText);
			await expect(view.selected).not.toContainText(picker.chosenId);
			await expect(
				view.selected.getByRole("button", { name: /^複製/ }),
			).toBeVisible();
			await expect(view.input).toHaveValue("");
			expect(await inputOffset(view)).toBeCloseTo(offset, 0);
			await picker.expectSent(page, bff);
			await capture(page, testInfo, `${picker.kind}-selected`);
		});

		test("says when nothing matches", async ({ page, bff }, testInfo) => {
			const view = await openPicker(page, picker);
			await view.input.fill(picker.missingKeyword);
			await view.search.click();
			await expect(view.root.getByText("查無結果")).toBeVisible();
			await expect(view.options).toHaveCount(0);
			expect(bff.lastRequest(picker.lookup)).toBeDefined();
			await capture(page, testInfo, `${picker.kind}-empty`);
		});

		test("shows a read failure and recovers on retry", async ({
			page,
			bff,
		}, testInfo) => {
			bff.fail(picker.lookup);
			const view = await openPicker(page, picker);
			await view.input.fill(picker.keyword);
			await view.search.click();
			const alert = view.root.getByRole("alert");
			await expect(alert).toBeVisible();
			await expect(view.root.getByText("查無結果")).toHaveCount(0);
			await capture(page, testInfo, `${picker.kind}-failed`);

			bff.recover(picker.lookup);
			await alert.getByRole("button", { name: "重試" }).click();
			await expect(view.options).toHaveCount(picker.options.length);
			await expect(alert).toHaveCount(0);
		});
	});
}
