import assert from "node:assert/strict";
import test from "node:test";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	Code,
	ConnectError,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import { BuyerAdminService } from "@hawkr/api/gen/hawkr/admin/buyer/v1alpha1/buyer_pb";
import { CatalogAdminService } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import { CouponAdminService } from "@hawkr/api/gen/hawkr/admin/coupon/v1alpha1/coupon_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { ImageAiAdminService } from "@hawkr/api/gen/hawkr/admin/imageai/v1alpha1/imageai_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { CatalogPublicService } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	CampaignStatus,
	TargetType,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { Role } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	bodyText,
	buttonByText,
	byId,
	click,
	clickElement,
	dom,
	maybeById,
	mount,
	navigation,
	pressKey,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";
import {
	optionsOf,
	pickOption,
	pressEnter,
	searchAndPick,
	searchFor,
	selectedText,
} from "./fixtures/search-select";

const page = (path: string) => requireFromTest(path).default as unknown;
const h = React.createElement;
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};

const CouponsPage = page("../src/app/admin/coupons/page");
const CouponDetailPage = page("../src/app/admin/coupons/[id]/page");
const CollectionEditor = page("../src/app/admin/collections/CollectionEditor");
const NewAuthorityPage = page("../src/app/admin/authority-orders/new/page");
const MembersPage = page("../src/app/admin/members/page");
const AiStylesPage = page("../src/app/admin/ai-styles/page");

const ACCOUNT_A = "0199aaaa-0000-7000-8000-0000000000a1";
const ACCOUNT_B = "0199aaaa-0000-7000-8000-0000000000b2";
const BUYER_A = "0199cccc-0000-7000-8000-0000000000a1";
const BUYER_B = "0199cccc-0000-7000-8000-0000000000b2";
const STORE_A = "0199bbbb-0000-7000-8000-0000000000a1";
const STORE_B = "0199bbbb-0000-7000-8000-0000000000b2";
const EMAIL = "same@example.com";

const createTime = timestampFromDate(new Date("2026-12-01T02:00:00Z"));
const accounts = [
	{ id: ACCOUNT_A, email: "s***@example.com", roles: [], createTime },
	{
		id: ACCOUNT_B,
		email: "s***@example.com",
		roles: [Role.SELLER],
		createTime,
	},
];
const storeA = {
	id: STORE_A,
	storeName: "甲店",
	storeCode: "1001",
	accountId: ACCOUNT_A,
};
const storeB = {
	id: STORE_B,
	storeName: "乙店",
	storeCode: "1002",
	accountId: ACCOUNT_B,
};

type Req = Record<string, unknown>;
type Log = Record<string, Req[]>;

function transport(
	log: Log,
	overrides: Record<string, (req: Req) => unknown> = {},
): Transport {
	const on =
		(name: string, reply: (req: Req) => unknown) =>
		(req: Req): never => {
			log[name] = [...(log[name] ?? []), req];
			return (overrides[name] ?? reply)(req) as never;
		};
	return createRouterTransport(({ service }) => {
		service(IdentityAdminService, {
			getSession: on("getSession", () => ({
				availableCurrencyCodes: ["TWD"],
			})),
			listAccounts: on("listAccounts", () => ({
				accounts,
				totalSize: 2,
			})),
			getAccount: on("getAccount", (req) => {
				const account = accounts.find((a) => a.id === req.accountId);
				if (!account) throw new ConnectError("missing", Code.NotFound);
				return {
					account,
					buyerId: account.id === ACCOUNT_A ? BUYER_A : BUYER_B,
				};
			}),
		});
		service(SellerAdminService, {
			listStores: on("listStores", (req) => ({
				stores:
					req.status === StoreStatus.CLOSED
						? [{ store: storeB }]
						: req.accountId === ACCOUNT_B
							? []
							: [{ store: storeA }],
			})),
			batchGetStores: on("batchGetStores", () => ({
				stores: [storeA, storeB],
			})),
		});
		service(CouponAdminService, {
			listCampaigns: on("listCampaigns", () => ({ campaigns: [] })),
			listBuyerVouchers: on("listBuyerVouchers", () => ({ vouchers: [] })),
			createCampaign: on("createCampaign", () => ({})),
			getCampaign: on("getCampaign", () => ({
				campaign: {
					issuer: { case: "issuerAdminId", value: "1" },
					campaign: {
						status: CampaignStatus.ACTIVE,
						campaign: {
							id: "c-1",
							title: "指定券",
							targetType: TargetType.DESIGNATED,
							discount: {
								case: "cash",
								value: { amount: { currencyCode: "TWD", units: BigInt(50) } },
							},
							thresholdAmount: { currencyCode: "TWD", units: BigInt(0) },
						},
					},
				},
			})),
			grantVouchers: on("grantVouchers", () => ({})),
		});
		service(CatalogAdminService, {
			getCollection: on("getCollection", () => ({
				collection: {
					id: "col-1",
					name: "精選",
					kind: 1,
					etag: "e",
					ruleSort: 1,
					ruleFilter: { storeIds: [STORE_A] },
				},
			})),
			updateCollection: on("updateCollection", () => ({})),
		});
		service(CatalogPublicService, {
			listCategories: on("listCategories", () => ({ categories: [] })),
		});
		service(ModerationAdminService, {
			createAuthorityOrder: on("createAuthorityOrder", () => ({
				order: { id: "o-1" },
			})),
			listEnforcedBuyers: on("listEnforcedBuyers", () => ({ buyers: [] })),
		});
		service(BuyerAdminService, {
			getBuyerStats: on("getBuyerStats", () => ({})),
		});
		service(ImageAiAdminService, {
			listAiStylesForAdmin: on("listAiStylesForAdmin", () => ({
				aiStyles: [],
			})),
			getAiQuota: on("getAiQuota", (req) => ({
				aiQuota: { storeId: req.storeId, weeklyLimit: 10 },
			})),
		});
	});
}

async function open(
	component: unknown,
	log: Log,
	options: {
		props?: Req;
		params?: Record<string, string>;
		overrides?: Record<string, (req: Req) => unknown>;
	} = {},
) {
	navigation.params = options.params ?? {};
	const view = mount(
		h(ToastProvider, null, h(component, options.props)),
		transport(log, options.overrides),
	);
	await view.render();
	return view;
}

const last = (log: Log, name: string) => log[name]?.at(-1) as Req;
const called = (log: Log, name: string, done: (req: Req) => boolean) =>
	until(() => Boolean(log[name]?.some(done)), name);
const choose = async (id: string, value: string) =>
	React.act(async () => {
		setValue(byId(id), value);
	});
const selectByOption = async (value: string) => {
	const select = [...dom.window.document.querySelectorAll("select")].find((s) =>
		[...s.options].some((o) => o.value === value),
	);
	assert.ok(select, value);
	await React.act(async () => {
		setValue(select, value);
	});
};

test("優惠券活動篩選：以店家名稱搜尋，含已關閉的店，選定後才用店家 ID 查詢", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await selectByOption("store");
	const before = log.listCampaigns.length;
	assert.match(bodyText(), /選擇店家後查詢活動/u);
	await searchFor("coupon-issuer-store", "店");
	assert.equal(optionsOf("coupon-issuer-store").length, 2);
	assert.equal(log.listCampaigns.length, before);
	await pickOption("coupon-issuer-store", "乙店");
	await called(log, "listCampaigns", (r) => {
		const issuer = (r.issuer as { issuer?: { value?: unknown } })?.issuer;
		return issuer?.value === STORE_B;
	});
	assert.match(selectedText("coupon-issuer-store"), /乙店.*1002/u);
	assert.ok(selectedText("coupon-issuer-store").includes(STORE_B));
	assert.ok(
		byId("coupon-issuer-store-selected").querySelector(
			'button[aria-label="複製ID"]',
		),
	);
	await click("清除");
	assert.equal(maybeById("coupon-issuer-store-selected"), null);
});

test("持券查詢：同一個 Email 對到兩個帳號，全部列出、由人選，送出所選帳號的買家 ID", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await click("買家持券查詢");
	await searchFor("coupon-buyer", EMAIL);
	assert.equal(last(log, "listAccounts").email, EMAIL);
	const options = optionsOf("coupon-buyer").map((o) => o.textContent ?? "");
	assert.equal(options.length, 2);
	assert.match(options[0], /建立 2026.*角色 買家ID/u);
	assert.match(options[1], /角色 買家、賣家/u);
	assert.equal(log.listBuyerVouchers, undefined);
	assert.equal(log.getAccount, undefined);
	await pickOption("coupon-buyer", ACCOUNT_B);
	await called(log, "listBuyerVouchers", (r) => r.buyerId === BUYER_B);
	assert.ok(selectedText("coupon-buyer").includes(BUYER_B));
});

test("持券查詢：完整 ID 原樣送出查帳號，不要求是數字；查不到顯示查無結果", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await click("買家持券查詢");
	await searchFor("coupon-buyer", "not-an-account");
	assert.equal(last(log, "getAccount").accountId, "not-an-account");
	assert.match(byId("coupon-buyer-results").textContent ?? "", /查無結果/u);
	assert.equal(log.listAccounts, undefined);
	await searchAndPick("coupon-buyer", ACCOUNT_A);
	await called(log, "listBuyerVouchers", (r) => r.buyerId === BUYER_A);
});

test("搜尋失敗顯示錯誤與重試；方向鍵移到選項、Escape 收起並回到輸入欄", async () => {
	const log: Log = {};
	let fail = true;
	await open(CouponsPage, log, {
		overrides: {
			listAccounts: () => {
				if (fail) throw new ConnectError("down", Code.Unavailable);
				return { accounts };
			},
		},
	});
	await click("買家持券查詢");
	await searchFor("coupon-buyer", EMAIL);
	assert.ok(byId("coupon-buyer-results").querySelector('[role="alert"]'));
	fail = false;
	await click("重試");
	await until(() => optionsOf("coupon-buyer").length === 2, "重試後的結果");
	byId<HTMLInputElement>("coupon-buyer").focus();
	await pressKey("ArrowDown");
	assert.equal(dom.window.document.activeElement, optionsOf("coupon-buyer")[0]);
	await pressKey("ArrowDown");
	assert.equal(dom.window.document.activeElement, optionsOf("coupon-buyer")[1]);
	await pressKey("Escape");
	assert.equal(maybeById("coupon-buyer-results"), null);
	assert.equal(dom.window.document.activeElement, byId("coupon-buyer"));
	await pressEnter("coupon-buyer");
	await until(() => maybeById("coupon-buyer-results") !== null, "Enter 搜尋");
});

test("輸入法選字時按 Enter 不送出搜尋，選完再按才送", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await click("買家持券查詢");
	const input = byId<HTMLInputElement>("coupon-buyer");
	await React.act(async () => {
		setValue(input, EMAIL);
	});
	await React.act(async () => {
		input.dispatchEvent(
			new dom.window.KeyboardEvent("keydown", {
				key: "Enter",
				bubbles: true,
				cancelable: true,
				isComposing: true,
			}),
		);
	});
	assert.equal(maybeById("coupon-buyer-results"), null);
	assert.equal(log.listAccounts, undefined);
	await pressEnter("coupon-buyer");
	await until(() => maybeById("coupon-buyer-results") !== null, "Enter 搜尋");
});

test("建立指定名單活動：逐一搜尋加入買家，送出各自的買家 ID", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await click("建立平台活動");
	const target = [...dom.window.document.querySelectorAll("form select")].find(
		(s) => s.closest("label")?.textContent?.startsWith("活動對象"),
	);
	assert.ok(target);
	await React.act(async () => {
		setValue(target, String(TargetType.DESIGNATED));
	});
	await searchAndPick("coupon-designated-buyers", EMAIL, ACCOUNT_A);
	await searchAndPick("coupon-designated-buyers", EMAIL, ACCOUNT_B);
	const form = dom.window.document.querySelector("form") as HTMLFormElement;
	const inputs = [...form.querySelectorAll("input")];
	const fill = async (match: (i: HTMLInputElement) => boolean, v: string) => {
		const input = inputs.find(match);
		assert.ok(input);
		await React.act(async () => {
			setValue(input, v);
		});
	};
	await fill((i) => i.maxLength === 100, "夏日活動");
	await fill((i) => i.type === "number", "100");
	const times = inputs.filter((i) => i.type === "datetime-local");
	await React.act(async () => {
		setValue(times[0], "2027-02-01T09:00");
		setValue(times[1], "2027-02-28T09:00");
	});
	await React.act(async () => {
		form.requestSubmit();
	});
	await called(log, "createCampaign", () => true);
	const campaign = last(log, "createCampaign").campaign as {
		designatedBuyerIds: string[];
	};
	assert.deepEqual(campaign.designatedBuyerIds, [BUYER_A, BUYER_B]);
});

test("指定發放：多位買家各自搜尋加入，可移除，送出買家 ID", async () => {
	const log: Log = {};
	await open(CouponDetailPage, log, { params: { id: "c-1" } });
	await click("指定發放");
	await searchAndPick("coupon-grant-buyers", EMAIL, ACCOUNT_A);
	await searchAndPick("coupon-grant-buyers", EMAIL, ACCOUNT_B);
	await clickElement(
		byId("coupon-grant-buyers-selected").querySelectorAll(
			"li > button",
		)[0] as Element,
	);
	await click("確認發放");
	await called(log, "grantVouchers", () => true);
	assert.deepEqual(last(log, "grantVouchers").buyerIds, [BUYER_B]);
});

test("集合規則：載入的店家 ID 還原成店名，逐一加入店家，儲存送出 ID", async () => {
	const log: Log = {};
	await open(CollectionEditor, log, { props: { collectionId: "col-1" } });
	await until(
		() => selectedText("collection-stores").includes("甲店"),
		"店名還原",
	);
	assert.deepEqual(last(log, "batchGetStores").ids, [STORE_A]);
	await searchAndPick("collection-stores", "店", "甲店");
	assert.equal(
		byId("collection-stores-selected").querySelectorAll("li").length,
		1,
	);
	await searchFor("collection-stores", "店");
	assert.equal(optionsOf("collection-stores").length, 1);
	assert.equal(
		log.listStores.some((r) => r.status === StoreStatus.CLOSED),
		false,
	);
	await click("儲存變更");
	await called(log, "updateCollection", () => true);
	const collection = last(log, "updateCollection").collection as {
		ruleFilter: { storeIds: string[] };
	};
	assert.deepEqual(collection.ruleFilter.storeIds, [STORE_A]);
});

test("來函登記：以店家指定（含已關閉）帶出帳號與店家，送出兩個 ID", async () => {
	const log: Log = {};
	await open(NewAuthorityPage, log);
	await choose("authority-new-receive-time", "2027-01-01T09:00");
	await searchFor("authority-target-0-store-search", "乙");
	assert.ok(log.listStores.some((r) => r.status === StoreStatus.CLOSED));
	await pickOption("authority-target-0-store-search", "乙店");
	await until(
		() => selectedText("authority-target-0-account").includes("s***@"),
		"帳號名稱",
	);
	assert.ok(selectedText("authority-target-0-account").includes(ACCOUNT_B));
	await click("登記");
	await called(log, "createAuthorityOrder", () => true);
	const [target] = last(log, "createAuthorityOrder").targets as Req[];
	assert.equal(target.accountId, ACCOUNT_B);
	assert.equal(target.storeId, STORE_B);
});

test("會員清單：Email 走 email 篩選、完整 ID 原樣走 query，兩個帳號各自連到自己的頁面", async () => {
	const log: Log = {};
	await open(MembersPage, log);
	const input = dom.window.document.querySelector(
		".search-input input",
	) as HTMLInputElement;
	const run = async (keyword: string) => {
		await React.act(async () => {
			setValue(input, keyword);
		});
		await clickElement(
			dom.window.document.querySelector(".btn-search") as Element,
		);
	};
	await run(EMAIL);
	await called(log, "listAccounts", (r) => r.email === EMAIL);
	await until(() => bodyText().includes(ACCOUNT_B), "兩個帳號");
	assert.deepEqual(
		[...dom.window.document.querySelectorAll("a.merchant-name")].map((a) =>
			a.getAttribute("href"),
		),
		[`/admin/members/${ACCOUNT_A}`, `/admin/members/${ACCOUNT_B}`],
	);
	await run(ACCOUNT_A);
	await called(log, "listAccounts", (r) => r.query === ACCOUNT_A);
});

test("修圖額度：以店家代碼搜尋，選定後用店家 ID 讀額度", async () => {
	const log: Log = {};
	await open(AiStylesPage, log);
	const tab = [...dom.window.document.querySelectorAll("button")].find((b) =>
		b.textContent?.includes("額度"),
	);
	assert.ok(tab);
	await clickElement(tab);
	await searchFor("ai-quota-store", "1001");
	assert.equal(log.getAiQuota, undefined);
	await pickOption("ai-quota-store", "甲店");
	await called(log, "getAiQuota", (r) => r.storeId === STORE_A);
	assert.equal(buttonByText("查詢"), undefined);
});
