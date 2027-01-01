import assert from "node:assert/strict";
import test from "node:test";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	Code,
	ConnectError,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import { BuyerAdminService } from "@hawkr/api/gen/hawkr/admin/buyer/v1/buyer_pb";
import {
	CatalogAdminService,
	CollectionKind,
} from "@hawkr/api/gen/hawkr/admin/catalog/v1/catalog_pb";
import { CouponAdminService } from "@hawkr/api/gen/hawkr/admin/coupon/v1/coupon_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1/identity_pb";
import { ImageAiAdminService } from "@hawkr/api/gen/hawkr/admin/imageai/v1/imageai_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1/moderation_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1/seller_pb";
import { CatalogPublicService } from "@hawkr/api/gen/hawkr/catalog/v1/catalog_pb";
import {
	CampaignStatus,
	TargetType,
} from "@hawkr/api/gen/hawkr/coupon/v1/coupon_pb";
import { Role } from "@hawkr/api/gen/hawkr/identity/v1/identity_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1/seller_pb";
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
	{
		id: ACCOUNT_A,
		buyerId: BUYER_A,
		email: "s***@example.com",
		roles: [],
		createTime,
	},
	{
		id: ACCOUNT_B,
		buyerId: BUYER_B,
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
			batchGetAccountReferences: on("batchGetAccountReferences", (req) => ({
				references: accounts
					.filter(
						(a) =>
							(req.accountIds as string[]).includes(a.id) ||
							(req.buyerIds as string[]).includes(a.buyerId),
					)
					.map((a) => ({
						accountId: a.id,
						buyerId: a.buyerId,
						maskedEmail: a.email,
					})),
			})),
			listAccounts: on("listAccounts", (req) => ({
				accounts: accounts.filter(
					(a) => !req.buyerId || a.buyerId === req.buyerId,
				),
				totalSize: 2,
			})),
			getAccount: on("getAccount", (req) => {
				const account = accounts.find((a) => a.id === req.accountId);
				if (!account) throw new ConnectError("missing", Code.NotFound);
				return { account };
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
			batchGetStores: on("batchGetStores", (req) => ({
				stores: [storeA, storeB].filter((s) =>
					(req.ids as string[]).includes(s.id),
				),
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
			createCollection: on("createCollection", () => ({})),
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
			updateAiQuota: on("updateAiQuota", () => ({})),
			deleteAiQuota: on("deleteAiQuota", () => ({})),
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
const assertPending = (id: string) => {
	assert.equal(
		byId(`${id}-error`).textContent,
		"請先從搜尋結果選擇，或清空搜尋文字",
	);
	assert.ok(dom.window.document.activeElement === byId(id));
};
const optionTexts = (id: string) =>
	optionsOf(id).map((o) => o.textContent ?? "");
const deferred = () => {
	let resolve = () => {};
	const promise = new Promise<void>((done) => {
		resolve = done;
	});
	return { promise, resolve };
};
const openQuotaTab = async () => {
	const tab = [...dom.window.document.querySelectorAll("button")].find((b) =>
		b.textContent?.includes("額度"),
	);
	assert.ok(tab);
	await clickElement(tab);
};
const clearSelected = (id: string) =>
	byId(`${id}-selected`).querySelector("li > button") as HTMLButtonElement;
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
	assert.ok(!selectedText("coupon-issuer-store").includes(STORE_B));
	assert.ok(
		byId("coupon-issuer-store-selected").querySelector(
			'button[aria-label="複製「乙店」的 ID"]',
		),
	);
	await click("清除");
	assert.ok(maybeById("coupon-issuer-store-selected") === null);
});

test("持券查詢：同一個 Email 對到兩個帳號，全部列出、由人選，送出所選帳號的買家 ID", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await click("買家持券查詢");
	await searchFor("coupon-buyer", EMAIL);
	assert.equal(last(log, "listAccounts").email, EMAIL);
	const options = optionsOf("coupon-buyer").map((o) => o.textContent ?? "");
	assert.equal(options.length, 2);
	assert.match(options[0], /建立 2026.*角色 買家$/u);
	assert.match(options[1], /角色 買家、賣家/u);
	assert.equal(log.listBuyerVouchers, undefined);
	assert.equal(log.getAccount, undefined);
	await pickOption("coupon-buyer", BUYER_B);
	await called(log, "listBuyerVouchers", (r) => r.buyerId === BUYER_B);
	assert.ok(!selectedText("coupon-buyer").includes(BUYER_B));
	assert.ok(
		byId("coupon-buyer-selected").querySelector(
			'button[aria-label="複製「s***@example.com」的 ID"]',
		),
	);
});

test("持券查詢：完整 ID 原樣送出查帳號，不要求是數字；查不到顯示查無結果", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await click("買家持券查詢");
	await searchFor("coupon-buyer", "not-an-account");
	assert.equal(last(log, "getAccount").accountId, "not-an-account");
	assert.match(byId("coupon-buyer-results").textContent ?? "", /查無結果/u);
	assert.equal(last(log, "listAccounts").buyerId, "not-an-account");
	await searchAndPick("coupon-buyer", ACCOUNT_A, BUYER_A);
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
	assert.ok(dom.window.document.activeElement === optionsOf("coupon-buyer")[0]);
	await pressKey("ArrowDown");
	assert.ok(dom.window.document.activeElement === optionsOf("coupon-buyer")[1]);
	await pressKey("Escape");
	assert.ok(maybeById("coupon-buyer-results") === null);
	assert.ok(dom.window.document.activeElement === byId("coupon-buyer"));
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
	assert.ok(maybeById("coupon-buyer-results") === null);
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
	await searchAndPick("coupon-designated-buyers", EMAIL, BUYER_A);
	await searchAndPick("coupon-designated-buyers", EMAIL, BUYER_B);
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
	const submitForm = () =>
		React.act(async () => {
			form.requestSubmit();
		});
	await choose("coupon-designated-buyers", "漏選的人");
	await submitForm();
	assertPending("coupon-designated-buyers");
	assert.equal(log.createCampaign, undefined);
	await choose("coupon-designated-buyers", "");
	await submitForm();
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
	await searchAndPick("coupon-grant-buyers", EMAIL, BUYER_A);
	await searchFor("coupon-grant-buyers", EMAIL);
	await pickOption("coupon-grant-buyers", BUYER_B);
	await clickElement(
		byId("coupon-grant-buyers-selected").querySelectorAll(
			"li > button",
		)[0] as Element,
	);
	assert.ok(!selectedText("coupon-grant-buyers").includes(BUYER_A));
	assert.equal(log.getAccount, undefined);
	await choose("coupon-grant-buyers", "還沒選");
	await click("確認發放");
	assertPending("coupon-grant-buyers");
	assert.equal(log.grantVouchers, undefined);
	await choose("coupon-grant-buyers", "");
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
	assertPending("collection-stores");
	assert.equal(log.updateCollection, undefined);
	await choose("collection-stores", "");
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
	assert.ok(!selectedText("authority-target-0-account").includes(ACCOUNT_B));
	await choose("authority-target-0-account", "另一個帳號");
	await click("登記");
	assertPending("authority-target-0-account");
	assert.equal(log.createAuthorityOrder, undefined);
	await choose("authority-target-0-account", "");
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
	await until(
		() => bodyText().split("s***@example.com").length > 2,
		"兩個帳號",
	);
	assert.deepEqual(
		[...dom.window.document.querySelectorAll(".merchant-name a")].map((a) =>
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

test("修圖額度：重設期間不能換店；晚到的回應不會蓋到另一家店，儲存用畫面上那份的店家與 etag", async () => {
	const log: Log = {};
	const slowA = deferred();
	const slowDelete = deferred();
	let holdA = false;
	globalThis.confirm = () => true;
	globalThis.alert = () => {};
	await open(AiStylesPage, log, {
		overrides: {
			listStores: () => ({ stores: [{ store: storeA }, { store: storeB }] }),
			getAiQuota: async (req) => {
				if (holdA && req.storeId === STORE_A) await slowA.promise;
				return {
					aiQuota: {
						storeId: req.storeId,
						weeklyLimit: req.storeId === STORE_A ? 11 : 22,
						custom: true,
						etag: `etag-${req.storeId}`,
					},
				};
			},
			deleteAiQuota: async () => {
				await slowDelete.promise;
				return {};
			},
		},
	});
	await openQuotaTab();
	await searchAndPick("ai-quota-store", "店", "甲店");
	await until(() => maybeById("quota-weekly-limit") !== null, "甲店額度");

	await click("恢復預設");
	assert.equal(byId<HTMLInputElement>("ai-quota-store").disabled, true);
	assert.equal(clearSelected("ai-quota-store").disabled, true);
	assert.deepEqual(
		[last(log, "deleteAiQuota").storeId, last(log, "deleteAiQuota").etag],
		[STORE_A, `etag-${STORE_A}`],
	);
	await React.act(async () => {
		slowDelete.resolve();
	});
	await until(
		() => !byId<HTMLInputElement>("ai-quota-store").disabled,
		"重設完成",
	);

	await clickElement(clearSelected("ai-quota-store"));
	holdA = true;
	await searchAndPick("ai-quota-store", "店", "甲店");
	await clickElement(clearSelected("ai-quota-store"));
	await searchAndPick("ai-quota-store", "店", "乙店");
	await until(
		() =>
			(maybeById("quota-weekly-limit") as HTMLInputElement | null)?.value ===
			"22",
		"乙店額度",
	);
	await React.act(async () => {
		slowA.resolve();
	});
	assert.equal(byId<HTMLInputElement>("quota-weekly-limit").value, "22");
	await click("儲存");
	await called(log, "updateAiQuota", () => true);
	const quota = last(log, "updateAiQuota").aiQuota as Req;
	assert.deepEqual(
		[quota.storeId, quota.weeklyLimit, quota.etag],
		[STORE_B, 22, `etag-${STORE_B}`],
	);
});

test("修圖額度：切到風格分頁再回來，還沒存的輸入仍在", async () => {
	const log: Log = {};
	await open(AiStylesPage, log);
	await openQuotaTab();
	await searchAndPick("ai-quota-store", "1001", "甲店");
	await until(() => maybeById("quota-weekly-limit") !== null, "甲店額度");
	await choose("quota-weekly-limit", "50");
	await click("風格 Prompt 管理");
	await openQuotaTab();
	assert.equal(byId<HTMLInputElement>("quota-weekly-limit").value, "50");
});

test("修圖額度：重新選同一家店會重讀，用新的 etag", async () => {
	const log: Log = {};
	let etag = "first";
	await open(AiStylesPage, log, {
		overrides: {
			getAiQuota: (req) => ({
				aiQuota: { storeId: req.storeId, weeklyLimit: 11, etag },
			}),
		},
	});
	globalThis.alert = () => {};
	await openQuotaTab();
	await searchAndPick("ai-quota-store", "1001", "甲店");
	await until(() => maybeById("quota-weekly-limit") !== null, "甲店額度");
	etag = "second";
	await clickElement(clearSelected("ai-quota-store"));
	await searchAndPick("ai-quota-store", "1001", "甲店");
	await until(() => maybeById("quota-weekly-limit") !== null, "重讀額度");
	await click("儲存");
	await called(log, "updateAiQuota", () => true);
	assert.equal((last(log, "updateAiQuota").aiQuota as Req).etag, "second");
});

test("集合：規則店家打了字沒選就改成手動集合，儲存不被看不見的欄位擋住", async () => {
	const log: Log = {};
	await open(CollectionEditor, log);
	const name = [...dom.window.document.querySelectorAll("label")]
		.find((l) => l.textContent?.startsWith("集合名稱"))
		?.querySelector("input");
	assert.ok(name);
	await React.act(async () => {
		setValue(name, "手動集合");
	});
	await choose("collection-stores", "梨山");
	await selectByOption(String(CollectionKind.MANUAL));
	assert.ok(maybeById("collection-stores") === null);
	await click("建立集合");
	await called(log, "createCollection", () => true);
});

test("貼上店家 ID：以 ID 精確查到並標明，用該 ID 查詢活動", async () => {
	const log: Log = {};
	await open(CouponsPage, log, {
		overrides: { listStores: () => ({ stores: [] }) },
	});
	await selectByOption("store");
	await searchFor("coupon-issuer-store", STORE_B);
	assert.deepEqual(last(log, "batchGetStores").ids, [STORE_B]);
	assert.equal(optionsOf("coupon-issuer-store").length, 1);
	assert.match(optionTexts("coupon-issuer-store")[0], /乙店.*ID 相符/u);
	await pickOption("coupon-issuer-store", "乙店");
	await called(log, "listCampaigns", (r) => {
		const issuer = (r.issuer as { issuer?: { value?: unknown } })?.issuer;
		return issuer?.value === STORE_B;
	});
});

test("貼上買家 ID：用 buyer_id 查帳號並標明，送出該買家 ID", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await click("買家持券查詢");
	await searchFor("coupon-buyer", BUYER_B);
	assert.equal(last(log, "listAccounts").buyerId, BUYER_B);
	assert.equal(optionsOf("coupon-buyer").length, 1);
	assert.match(optionTexts("coupon-buyer")[0], /買家 ID 相符/u);
	assert.ok(!optionTexts("coupon-buyer")[0].includes("使用帳號 ID"));
	await pickOption("coupon-buyer", BUYER_B);
	await called(log, "listBuyerVouchers", (r) => r.buyerId === BUYER_B);
});

test("同一個 Email 對到的帳號超過一頁：只列第一頁並說明還有更多", async () => {
	const log: Log = {};
	await open(CouponsPage, log, {
		overrides: {
			listAccounts: () => ({ accounts, nextPageToken: "more" }),
		},
	});
	await click("買家持券查詢");
	await searchFor("coupon-buyer", EMAIL);
	assert.equal(log.listAccounts?.length, 1);
	assert.equal(optionsOf("coupon-buyer").length, accounts.length);
	assert.match(
		byId("coupon-buyer-results").textContent ?? "",
		/只列出前 2 筆，較早建立的帳號請改用帳號 ID 或買家 ID 搜尋。/u,
	);
});

test("同一串字既是帳號 ID 也是另一人的買家 ID：兩筆都列、各標明，由人選", async () => {
	const log: Log = {};
	await open(CouponsPage, log, {
		overrides: { listAccounts: () => ({ accounts: [accounts[1]] }) },
	});
	await click("買家持券查詢");
	await searchFor("coupon-buyer", ACCOUNT_A);
	const texts = optionTexts("coupon-buyer");
	assert.equal(texts.length, 2);
	assert.match(texts[0], /帳號 ID 相符/u);
	assert.match(texts[1], /買家 ID 相符/u);
	assert.equal(log.listBuyerVouchers, undefined);
	await pickOption("coupon-buyer", BUYER_B);
	await called(log, "listBuyerVouchers", (r) => r.buyerId === BUYER_B);
});

test("沒有買家身分的帳號不能選", async () => {
	const log: Log = {};
	const noBuyer = { ...accounts[0], buyerId: "" };
	await open(CouponsPage, log, {
		overrides: { listAccounts: () => ({ accounts: [noBuyer] }) },
	});
	await click("買家持券查詢");
	await searchFor("coupon-buyer", EMAIL);
	assert.equal(optionsOf("coupon-buyer")[0].disabled, true);
});

test("來函登記：查不到現存帳號的完整 ID 要明確選了才採用；含 @ 不提供", async () => {
	const log: Log = {};
	const gone = "0199aaaa-0000-7000-8000-00000000dead";
	await open(NewAuthorityPage, log, {
		overrides: {
			listAccounts: () => ({ accounts: [] }),
		},
	});
	await choose("authority-new-receive-time", "2027-01-01T09:00");
	await searchFor("authority-target-0-account", "nobody@example.com");
	assert.equal(optionsOf("authority-target-0-account").length, 0);
	await searchFor("authority-target-0-account", gone);
	assert.ok(maybeById("authority-target-0-account-selected") === null);
	await click("登記");
	assertPending("authority-target-0-account");
	await searchFor("authority-target-0-account", gone);
	assert.match(
		optionTexts("authority-target-0-account")[0],
		/使用輸入的帳號 ID（查不到現存帳號，可能已刪除）/u,
	);
	await pickOption("authority-target-0-account", gone);
	await click("登記");
	await called(log, "createAuthorityOrder", () => true);
	const [target] = last(log, "createAuthorityOrder").targets as Req[];
	assert.equal(target.accountId, gone);
});

test("其他畫面查不到帳號時沒有「使用帳號 ID」的選項", async () => {
	const log: Log = {};
	await open(CouponsPage, log);
	await click("買家持券查詢");
	await searchFor("coupon-buyer", "0199aaaa-0000-7000-8000-00000000dead");
	assert.equal(optionsOf("coupon-buyer").length, 0);
	assert.match(byId("coupon-buyer-results").textContent ?? "", /查無結果/u);
});
