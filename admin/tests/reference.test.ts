import assert from "node:assert/strict";
import test from "node:test";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { AuditResourceType } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	bodyText,
	click,
	dom,
	mount,
	React,
	requireFromTest,
	until,
} from "./fixtures/dom-harness";

const references = requireFromTest(
	"../src/components/reference/Reference",
) as Record<string, unknown>;
const { StoreReference, AdminReference, AccountReference, BuyerReference } =
	references;
const h = React.createElement;

interface Ids {
	ids: string[];
}
interface PersonIds {
	accountIds: string[];
	buyerIds: string[];
}

function transport(
	log: { stores: string[][]; admins: string[][]; people: PersonIds[] },
	fail: { admins?: boolean; storesHeld?: Promise<void> } = {},
) {
	return createRouterTransport(({ service }) => {
		service(SellerAdminService, {
			batchGetStores: async ({ ids }: Ids) => {
				await fail.storesHeld;
				log.stores.push([...ids]);
				return {
					stores: ids
						.filter((id) => id !== "gone")
						.map((id) => ({
							id,
							storeName: id === "purged" ? "" : `店名${id}`,
							storeCode: `code-${id}`,
							status: id === "purged" ? StoreStatus.CLOSED : StoreStatus.ACTIVE,
						})),
				};
			},
		} as never);
		service(IdentityAdminService, {
			batchGetAdmins: ({ ids }: Ids) => {
				log.admins.push([...ids]);
				if (fail.admins) throw new ConnectError("down", Code.Unavailable);
				return {
					admins: ids
						.filter((id) => id !== "nobody")
						.map((id) => ({ id, email: `${id}@example.com` })),
				};
			},
			batchGetAccountReferences: ({ accountIds, buyerIds }: PersonIds) => {
				log.people.push({
					accountIds: [...accountIds],
					buyerIds: [...buyerIds],
				});
				return {
					references: [
						...accountIds.map((id) => ({
							accountId: id,
							buyerId: `b-${id}`,
							maskedEmail: "a***@example.com",
						})),
						...buyerIds.map((id) => ({
							accountId: `a-${id}`,
							buyerId: id,
							deleted: id === "erased",
							displayName: id === "erased" ? "" : "王小明",
						})),
					],
				};
			},
		} as never);
	});
}

const newLog = () => ({
	stores: [] as string[][],
	admins: [] as string[][],
	people: [] as PersonIds[],
});

const copyLabels = () =>
	[...dom.window.document.querySelectorAll("button")]
		.map((b) => b.getAttribute("aria-label"))
		.filter((label) => label?.startsWith("複製"));

test("同一頁不同元件的 ID 合併成批次：重複只查一次、每批最多 100 個", async () => {
	const log = newLog();
	const ids = Array.from({ length: 150 }, (_, i) => `s${i}`);
	const m = mount(
		h(
			"div",
			null,
			...ids.map((id) => h(StoreReference, { key: id, id })),
			h(StoreReference, { key: "again", id: "s0" }),
			h(BuyerReference, { key: "b", id: "b1" }),
			h(AccountReference, { key: "a", id: "a1" }),
		),
		transport(log),
	);
	await m.render({ settle: false });
	await until(() => !bodyText().includes("載入中"), "名稱");
	assert.deepEqual(
		log.stores.map((batch) => batch.length),
		[100, 50],
	);
	assert.deepEqual(log.people, [{ accountIds: ["a1"], buyerIds: ["b1"] }]);
});

test("店家：店名連到店家頁、帶店家代碼，複製按鈕的名稱帶店名", async () => {
	const held = Promise.withResolvers<void>();
	const m = mount(
		h(StoreReference, { id: "s1" }),
		transport(newLog(), { storesHeld: held.promise }),
	);
	await m.render({ settle: false });
	assert.ok(bodyText().includes("店家名稱載入中…"));
	assert.deepEqual(copyLabels(), ["複製店家 ID"]);
	held.resolve();
	await until(() => bodyText().includes("店名s1"), "店名");
	assert.equal(
		dom.window.document.querySelector("a")?.getAttribute("href"),
		"/admin/merchants/s1",
	);
	assert.ok(bodyText().includes("code-s1"));
	assert.deepEqual(copyLabels(), ["複製店家「店名s1」的 ID"]);
});

test("回應已帶名稱時不再查詢", async () => {
	const log = newLog();
	const m = mount(
		h(StoreReference, { id: "s1", name: "甲店" }),
		transport(log),
	);
	await m.render({ settle: false });
	assert.ok(bodyText().includes("甲店"));
	assert.deepEqual(log.stores, []);
});

test("批次裡有查不到的店：其他店照樣顯示，查不到的那一個說查不到", async () => {
	const m = mount(
		h(
			"div",
			null,
			h(StoreReference, { id: "s1" }),
			h(StoreReference, { id: "gone" }),
			h(StoreReference, { id: "s2" }),
		),
		transport(newLog()),
	);
	await m.render({ settle: false });
	await until(() => !bodyText().includes("載入中"), "名稱");
	assert.ok(bodyText().includes("店名s1"));
	assert.ok(bodyText().includes("店名s2"));
	assert.ok(bodyText().includes("查不到店家"));
	assert.ok(!bodyText().includes("gone"));
});

test("查不到、已刪除、沒有顯示名稱各自的文字，不以 ID 代替名稱", async () => {
	const m = mount(
		h(
			"div",
			null,
			h(AdminReference, { id: "nobody" }),
			h(BuyerReference, { id: "erased" }),
			h(StoreReference, { id: "purged" }),
			h(AccountReference, { id: "a1" }),
		),
		transport(newLog()),
	);
	await m.render({ settle: false });
	await until(() => !bodyText().includes("載入中"), "名稱");
	const text = bodyText();
	assert.ok(text.includes("查不到管理員"));
	assert.ok(text.includes("已刪除的買家"));
	assert.ok(text.includes("已刪除的店家"));
	assert.ok(text.includes("a***@example.com"));
	assert.ok(!text.includes("nobody") && !text.includes("erased"));
	assert.equal(copyLabels().length, 4);
});

test("讀取失敗可以重試，複製 ID 仍可用", async () => {
	const fail = { admins: true };
	const m = mount(
		h(AdminReference, { id: "admin1" }),
		transport(newLog(), fail),
	);
	await m.render({ settle: false });
	await until(() => bodyText().includes("管理員名稱讀取失敗"), "失敗");
	assert.deepEqual(copyLabels(), ["複製管理員 ID"]);
	assert.ok(
		dom.window.document.querySelector(
			'button[aria-label="重試讀取管理員名稱"]',
		),
	);
	fail.admins = false;
	await click("重試");
	await until(() => bodyText().includes("admin1@example.com"), "重試後");
});

test("稽核目標資源是店鋪時顯示店名與店鋪代碼，不印 ID", async () => {
	const { AuditResourceName } = requireFromTest(
		"../src/features/delegated-operations/components/AuditResourceName",
	) as Record<string, unknown>;
	const log = { stores: [], admins: [], people: [] };
	const view = await mount(
		h(AuditResourceName as never, {
			entry: {
				resourceType: AuditResourceType.STOREFRONT,
				resourceName: "嘉義布袋鮮蚵",
				resourceId: "store-uuid",
			},
		}),
		transport(log),
	);
	await view.render({ settle: false });
	assert.ok(bodyText().includes("嘉義布袋鮮蚵"));
	assert.ok(!bodyText().includes("store-uuid"));
	assert.deepEqual(log.stores, []);
	await view.unmount();
});
