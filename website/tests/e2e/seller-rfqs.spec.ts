import { expect, type Page, type Route, test } from "@playwright/test";
import {
	connectRequestMessage,
	fulfillConnect,
	fulfillConnectError,
	type MockStore,
	mockMyKyc,
	mockMyStore,
	setupGatewayMocks,
} from "./helpers/mock-gateway";

const SELLER_ID = "200";
const STORE: MockStore = { id: SELLER_ID, storeName: "詢價測試商店" };
const PUBLICATION_ID = "0190a000-0000-7000-8000-000000000004";
const money = (units: number) => ({
	currencyCode: "TWD",
	units: String(units),
});

function method(name: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.procurement\\.v1alpha1\\.SellerProcurementAppService/${name}(?:\\?|$)`,
	);
}

const summary = {
	publicationId: PUBLICATION_ID,
	publicationVersion: "2",
	sellerFacingPayloadHash: "h".repeat(64),
};
const payload = {
	item: "帆布袋",
	spec: "米白 40×35cm",
	quantity: 50,
	unit: "UNIT_PIECE",
	deliveryArea: {
		regionCode: "TW",
		administrativeArea: "68000",
		locality: "68000020",
	},
	responseDeadline: { year: 2099, month: 1, day: 22 },
};

function quoted(version: number, status = "SELLER_RESPONSE_STATUS_ACTIVE") {
	return {
		sellerResponseId: "0190a000-0000-7000-8000-000000000009",
		sellerResponseVersion: String(version),
		status,
		quote: {
			responseType: "SELLER_RESPONSE_TYPE_MANUAL_QUOTE",
			offeredQuantity: 50,
			goodsAmount: money(9000),
			shippingAmount: money(200),
			totalAmount: money(9200),
			handlingDays: 5,
			validUntilTime: "2099-01-15T10:00:00Z",
		},
	};
}

interface Scene {
	latestResponse?: ReturnType<typeof quoted>;
	writeClosedReason?: string;
	acceptance?: { orderNo: string; sellerResponseVersion: string };
}

async function setup(page: Page, scene: Scene, store: MockStore = STORE) {
	await page.route("**/api/connect/**", (route) => {
		void fulfillConnect(route, {});
	});
	await setupGatewayMocks(page, {
		identity: { accountId: SELLER_ID, roles: ["seller"] },
		session: "identity",
	});
	await mockMyStore(page, store);
	await mockMyKyc(page, { status: "APPROVED" });
	const calls: string[] = [];
	page.on("request", (request) => {
		if (request.url().includes("SellerProcurementAppService")) {
			calls.push(request.url());
		}
	});
	await page.route(method("ListSellerPublications"), (route) => {
		void fulfillConnect(route, {
			publications: [
				{
					publication: summary,
					sellerFacingPayload: payload,
					...(scene.latestResponse
						? { latestResponseStatus: scene.latestResponse.status }
						: {}),
					writeClosedReason: scene.writeClosedReason,
					acceptance: scene.acceptance,
				},
			],
		});
	});
	await page.route(method("GetSellerPublication"), (route) => {
		void fulfillConnect(route, {
			publication: summary,
			sellerFacingPayload: payload,
			...scene,
		});
	});
	return { calls };
}

async function capture(
	page: Page,
	name: string,
	respond: (route: Route, attempt: number) => void,
) {
	const sent: Record<string, unknown>[] = [];
	await page.route(method(name), (route) => {
		sent.push(connectRequestMessage(route));
		respond(route, sent.length);
	});
	return sent;
}

async function fill(page: Page) {
	await page.getByLabel("貨款").fill("9000");
	await page.getByLabel("運費").fill("200");
	await page.getByLabel("付款後幾個工作日內出貨").fill("5");
}

async function confirmQuote(page: Page, button = "送出報價") {
	await page.getByRole("button", { name: button }).click();
	await page.getByRole("button", { name: "確認送出" }).click();
}

function errorInfo(reason: string) {
	const field = (number: number, text: string) =>
		Buffer.concat([
			Buffer.from([(number << 3) | 2, Buffer.byteLength(text)]),
			Buffer.from(text),
		]);
	return [
		{
			type: "google.rpc.ErrorInfo",
			value: Buffer.concat([field(1, reason), field(2, "hawkr")]).toString(
				"base64",
			),
		},
	];
}

test.describe("seller quotes", { tag: ["@ui"] }, () => {
	test("list to detail to a sent quote", async ({ page, isMobile }) => {
		const scene: Scene = {};
		await setup(page, scene);
		const sent = await capture(page, "SubmitSellerResponse", (route) => {
			scene.latestResponse = quoted(1);
			void fulfillConnect(route, { sellerResponse: scene.latestResponse });
		});

		await page.goto("/seller-center/rfqs");
		if (isMobile) {
			await page.getByRole("button", { name: payload.item }).click();
		}
		await page.getByRole("link", { name: "查看" }).first().click();
		await fill(page);
		await expect(page.getByTestId("quote-total")).toHaveText("NT$ 9,200");
		await confirmQuote(page);

		await expect(page.getByRole("button", { name: "修訂報價" })).toBeVisible();
		expect(sent).toHaveLength(1);
		expect(sent[0]).toMatchObject({
			publicationId: PUBLICATION_ID,
			expectedPublicationVersion: "2",
			quote: {
				offeredQuantity: 50,
				goodsAmount: money(9000),
				shippingAmount: money(200),
				totalAmount: money(9200),
				handlingDays: 5,
				validDays: 14,
			},
		});
	});

	test("revise then withdraw", async ({ page }) => {
		const scene: Scene = { latestResponse: quoted(1) };
		await setup(page, scene);
		const revised = await capture(page, "SubmitSellerResponse", (route) => {
			scene.latestResponse = quoted(2);
			void fulfillConnect(route, { sellerResponse: scene.latestResponse });
		});
		const withdrawn = await capture(page, "WithdrawSellerResponse", (route) => {
			scene.latestResponse = quoted(2, "SELLER_RESPONSE_STATUS_WITHDRAWN");
			void fulfillConnect(route, { closure: {} });
		});

		await page.goto(`/seller-center/rfqs/${PUBLICATION_ID}`);
		await page.getByRole("button", { name: "修訂報價" }).click();
		await page.getByLabel("貨款").fill("9500");
		await confirmQuote(page, "修訂報價");
		await expect(page.getByText("第 2 版")).toBeVisible();
		expect(revised[0]).toMatchObject({ expectedSellerResponseVersion: "1" });

		await page.getByRole("button", { name: "撤回報價" }).click();
		await page
			.getByRole("dialog")
			.getByRole("button", { name: "撤回報價" })
			.click();
		await expect(page.getByRole("button", { name: "重新報價" })).toBeVisible();
		expect(withdrawn[0]).toMatchObject({ expectedSellerResponseVersion: "2" });
	});

	test("an unconfirmed send is repeated with the same request id", async ({
		page,
	}) => {
		const scene: Scene = {};
		await setup(page, scene);
		const sent = await capture(
			page,
			"SubmitSellerResponse",
			(route, attempt) => {
				if (attempt === 1) {
					void route.abort("connectionreset");
					return;
				}
				scene.latestResponse = quoted(1);
				void fulfillConnect(route, { sellerResponse: scene.latestResponse });
			},
		);

		await page.goto(`/seller-center/rfqs/${PUBLICATION_ID}`);
		await fill(page);
		await confirmQuote(page);
		await page.getByRole("button", { name: "重新送出" }).click();

		await expect(page.getByRole("button", { name: "修訂報價" })).toBeVisible();
		expect(sent).toHaveLength(2);
		expect(sent[1]).toEqual(sent[0]);
	});

	test("a version conflict keeps the input and waits for the seller", async ({
		page,
	}) => {
		const scene: Scene = { latestResponse: quoted(1) };
		await setup(page, scene);
		const sent = await capture(page, "SubmitSellerResponse", (route) => {
			scene.latestResponse = quoted(2);
			void fulfillConnectError(
				route,
				"aborted",
				"conflict",
				undefined,
				errorInfo("VERSION_CONFLICT"),
			);
		});

		await page.goto(`/seller-center/rfqs/${PUBLICATION_ID}`);
		await page.getByRole("button", { name: "修訂報價" }).click();
		await page.getByLabel("貨款").fill("9500");
		await confirmQuote(page, "修訂報價");

		await expect(page.getByText(/已在其他地方更新/)).toBeVisible();
		await expect(page.getByLabel("貨款")).toHaveValue("9500");
		expect(sent).toHaveLength(1);
	});

	for (const [reason, label, buttons] of [
		["DECLINED", "已婉拒", []],
		["REQUESTER_DELETED", "買家已結束", []],
		["REQUEST_CLOSED", "買家已結束", []],
		["ACTIVE_ACCEPTANCE", "已由其他報價成交", []],
		["DEADLINE_PASSED", "已報價", ["撤回報價"]],
		["REQUEST_CHANGED", "需求已變更", ["撤回報價", "婉拒詢價"]],
	] as const) {
		test(`closed by ${reason} shows its banner and buttons`, async ({
			page,
		}) => {
			await setup(page, {
				latestResponse: quoted(1),
				writeClosedReason: `WRITE_CLOSED_REASON_${reason}`,
			});

			await page.goto(`/seller-center/rfqs/${PUBLICATION_ID}`);
			await expect(page.getByTestId("rfq-status")).toHaveText(label);
			await expect(page.getByTestId("rfq-banner")).toBeVisible();
			await expect(page.getByRole("button", { name: "修訂報價" })).toHaveCount(
				0,
			);
			for (const name of ["撤回報價", "婉拒詢價"]) {
				await expect(page.getByRole("button", { name })).toHaveCount(
					(buttons as readonly string[]).includes(name) ? 1 : 0,
				);
			}
		});
	}

	test("an accepted quote links to its order", async ({ page }) => {
		await setup(page, {
			latestResponse: quoted(1),
			writeClosedReason: "WRITE_CLOSED_REASON_DEADLINE_PASSED",
			acceptance: { orderNo: "O7K1", sellerResponseVersion: "1" },
		});

		await page.goto(`/seller-center/rfqs/${PUBLICATION_ID}`);

		await expect(page.getByTestId("rfq-status")).toHaveText("已成交");
		await expect(page.getByRole("link", { name: "查看訂單" })).toHaveAttribute(
			"href",
			"/seller-center/orders?focus=O7K1",
		);
		await expect(page.getByRole("button", { name: "撤回報價" })).toHaveCount(0);
	});

	test("a suspended store sees the notice and calls no quote API", async ({
		page,
	}) => {
		const { calls } = await setup(
			page,
			{},
			{ ...STORE, suspended: true, capabilities: [] },
		);

		await page.goto("/seller-center/rfqs");

		await expect(page).toHaveURL(/\/seller-center\/suspended/);
		expect(calls).toEqual([]);
	});
});
