import assert from "node:assert/strict";
import test from "node:test";
import { Code, createRouterTransport } from "@connectrpc/connect";
import { BuyerAdminService } from "@hawkr/api/gen/hawkr/admin/buyer/v1alpha1/buyer_pb";
import { ContactRevealReason } from "@hawkr/api/gen/hawkr/admin/common/v1alpha1/contact_reveal_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { KYCStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { accountSearch } from "../src/app/admin/members/account-list";
import {
	bodyText,
	buttonByText,
	byId,
	click,
	clickElement,
	dom,
	mount,
	navigation,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";
import { accountReferencesById } from "./fixtures/reference-handlers";
import { withMessage } from "./fixtures/report-fixtures";

const h = React.createElement;
const { useState } = requireFromTest("react") as typeof import("react");
const MerchantPage = requireFromTest("../src/app/admin/merchants/[id]/page")
	.default as unknown;
const MembersPage = requireFromTest("../src/app/admin/members/page")
	.default as unknown;
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};

const doc = () => dom.window.document;
const SECRETS = ["王小明", "0912345678", "02-87654321", "信義路", "will@"];
const hasSecret = (text: string) => SECRETS.some((s) => text.includes(s));

const MASKED_STORE = {
	id: "s-1",
	accountId: "acc-9",
	storeName: "甲店",
	contactName: "王***明",
	contactMobile: "***-678",
	contactPhone: "***-321",
	address: {
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000030",
	},
};

type Reveal = { reason: ContactRevealReason; caseReference: string };

function transport(handlers: {
	contact?: (req: Reveal & { id: string }) => unknown;
	email?: (req: Reveal & { accountId: string }) => unknown;
}) {
	return createRouterTransport(({ service }) => {
		service(SellerAdminService, {
			getStore: () => ({
				store: MASKED_STORE,
				kyc: {
					applicationId: "k-1",
					status: KYCStatus.KYC_STATUS_SUBMITTED,
				},
			}),
			getKYCApplication: () => ({
				application: {
					id: "k-1",
					status: KYCStatus.KYC_STATUS_SUBMITTED,
					subject: { case: "individual", value: {} },
				},
			}),
			revealStoreContact: handlers.contact,
		} as never);
		service(IdentityAdminService, {
			getAccount: () => ({
				account: { id: "acc-9", email: "w***@example.com" },
			}),
			revealAccountEmail: handlers.email,
		} as never);
	});
}

const FULL_CONTACT = {
	contactName: "王小明",
	contactMobile: "0912345678",
	contactPhone: "02-87654321",
	address: {
		regionCode: "TW",
		postalCode: "106",
		administrativeArea: "63000",
		locality: "63000030",
		addressLines: ["信義路 1 號"],
	},
};

function Toggle() {
	const [shown, setShown] = useState(true);
	return h(
		ToastProvider as never,
		null,
		h("button", { type: "button", onClick: () => setShown((v) => !v) }, "切換"),
		shown ? h(MerchantPage as never) : null,
	);
}

async function open(handlers: Parameters<typeof transport>[0]) {
	navigation.params = { id: "s-1" };
	const m = mount(h(Toggle), transport(handlers));
	await m.render({ settle: false });
	await until(
		() => !!buttonByText("查看完整聯絡資料") && !!buttonByText("查看完整信箱"),
		"商家頁",
	);
	return m;
}

async function choose(prefix: string, reason: ContactRevealReason) {
	await React.act(async () =>
		setValue(byId(`${prefix}-reason`), String(reason)),
	);
}

const submitDialog = () =>
	React.act(async () => {
		doc()
			.querySelector('[role="dialog"] form')
			?.dispatchEvent(
				new dom.window.Event("submit", { bubbles: true, cancelable: true }),
			);
	});

test("店家詳情：揭露前只有遮罩值", async () => {
	await open({});
	const text = bodyText();
	for (const expected of ["王***明", "***-678", "w***@example.com"]) {
		assert.ok(text.includes(expected), expected);
	}
	assert.ok(!hasSecret(text));
});

test("揭露聯絡資料：理由必選，未選時不送出", async () => {
	let calls = 0;
	await open({
		contact: () => {
			calls += 1;
			return FULL_CONTACT;
		},
	});
	await click("查看完整聯絡資料");
	assert.equal(buttonByText("查看")?.disabled, true);
	await submitDialog();
	assert.equal(calls, 0);
	await choose("store-reveal", ContactRevealReason.REVIEW_FOLLOW_UP);
	assert.equal(buttonByText("查看")?.disabled, false);
});

test("揭露聯絡資料：不進快取與 storage，離開再回來是遮罩", async () => {
	const requests: unknown[] = [];
	const m = await open({
		contact: (req) => {
			requests.push([req.id, req.reason, req.caseReference]);
			return FULL_CONTACT;
		},
	});
	await click("查看完整聯絡資料");
	await choose("store-reveal", ContactRevealReason.USER_SUPPORT);
	await React.act(async () => setValue(byId("store-reveal-case"), " CS-1234 "));
	await click("查看");
	await until(() => bodyText().includes("0912345678"), "完整資料");
	assert.deepEqual(requests, [
		["s-1", ContactRevealReason.USER_SUPPORT, "CS-1234"],
	]);
	for (const expected of ["王小明", "02-87654321", "信義路 1 號"]) {
		assert.ok(bodyText().includes(expected), expected);
	}
	assert.ok(!buttonByText("查看完整聯絡資料"));

	const cached = JSON.stringify(
		m.queryClient
			.getQueryCache()
			.getAll()
			.map((q) => [q.queryKey, q.state.data]),
		(_key, value) => (typeof value === "bigint" ? String(value) : value),
	);
	assert.ok(cached.includes("王***明"));
	assert.ok(!hasSecret(cached), "query cache 有完整資料");
	assert.equal(m.queryClient.getMutationCache().getAll().length, 0);
	assert.equal(dom.window.localStorage.length, 0);
	assert.equal(dom.window.sessionStorage.length, 0);
	assert.deepEqual([...navigation.pushed, ...navigation.replaced], []);

	await click("切換");
	await click("切換");
	await until(() => bodyText().includes("***-678"), "回到詳情");
	assert.ok(!hasSecret(bodyText()));
});

test("揭露信箱：失敗顯示伺服器句子且不顯示原值，可再送；關頁立刻遮回", async () => {
	let calls = 0;
	const m = await open({
		email: () => {
			calls += 1;
			if (calls === 1) {
				throw withMessage(Code.PermissionDenied, "你沒有權限執行這個操作。");
			}
			return { email: "will@example.com" };
		},
	});
	await click("查看完整信箱");
	await choose("account-reveal", ContactRevealReason.LEGAL_REQUEST);
	await click("查看");
	await until(() => bodyText().includes("你沒有權限執行這個操作。"), "錯誤");
	assert.ok(!hasSecret(bodyText()));
	await click("查看");
	await until(() => bodyText().includes("will@example.com"), "完整信箱");
	assert.equal(m.queryClient.getMutationCache().getAll().length, 0);
	await React.act(async () => {
		dom.window.dispatchEvent(new dom.window.Event("pagehide"));
	});
	assert.ok(!hasSecret(bodyText()));
	assert.ok(bodyText().includes("w***@example.com"));
});

test("買家列表：逐列揭露信箱，只顯示那一列，換頁後遮回", async () => {
	const requests: unknown[] = [];
	const accounts = [
		{ id: "42", email: "w***@example.com" },
		{ id: "43", email: "k***@example.com" },
	];
	const m = mount(
		h(MembersPage as never),
		createRouterTransport(({ service }) => {
			service(BuyerAdminService, {
				getBuyerStats: () => ({ totalBuyers: 12 }),
			} as never);
			service(IdentityAdminService, {
				listAccounts: (req: { pageToken: string }) => ({
					accounts,
					totalSize: 12,
					nextPageToken: req.pageToken ? "" : "next",
				}),
				batchGetAccountReferences: accountReferencesById,
				revealAccountEmail: (req: Reveal & { accountId: string }) => {
					requests.push([req.accountId, req.reason]);
					return { email: "will@example.com" };
				},
			} as never);
		}),
	);
	await m.render({ settle: false });
	const rowButton = () =>
		doc().querySelector('[aria-label="查看帳號「名稱42」的完整信箱"]');
	await until(() => !!rowButton(), "買家列表");
	assert.ok(!hasSecret(bodyText()));
	await clickElement(rowButton() as Element);
	await choose("account-reveal", ContactRevealReason.USER_SUPPORT);
	await click("查看");
	await until(() => bodyText().includes("will@example.com"), "完整信箱");
	assert.deepEqual(requests, [["42", ContactRevealReason.USER_SUPPORT]]);
	assert.ok(bodyText().includes("k***@example.com"));
	assert.equal(bodyText().split("will@example.com").length, 2);
	const next = [...doc().querySelectorAll(".btn-page")].at(-1);
	await clickElement(next as Element);
	await until(() => !!rowButton(), "換頁後");
	assert.ok(!hasSecret(bodyText()));
});

test("會員搜尋：含 @ 的字當完整信箱送出，其他當帳號 ID", () => {
	assert.deepEqual(accountSearch(" will@example.com "), {
		query: "",
		email: "will@example.com",
	});
	assert.deepEqual(accountSearch(" 42 "), { query: "42", email: "" });
	assert.deepEqual(accountSearch(""), { query: "", email: "" });
});
