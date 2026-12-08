import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import test from "node:test";

const MERCHANT_DETAIL = "src/app/admin/merchants/[id]/page.tsx";

const LEGACY_PAGES = [
	"ai-styles",
	"app-versions",
	"holiday-calendar",
	"posts",
	"reports",
	"disputes",
];

async function dialogSources() {
	const entries = await readdir("src", {
		withFileTypes: true,
		recursive: true,
	});
	const files = entries
		.filter((e) => e.isFile() && e.name.endsWith(".tsx"))
		.map((e) => `${e.parentPath}/${e.name}`.replaceAll("\\", "/"));
	const out: { path: string; source: string }[] = [];
	for (const path of files) {
		const source = await readFile(path, "utf8");
		if (LEGACY_PAGES.some((page) => path.startsWith(`src/app/admin/${page}/`)))
			continue;
		if (/<Dialog\b/u.test(source)) out.push({ path, source });
	}
	assert.ok(
		out.length > 20,
		"掃到的對話框檔案太少，掃描範圍改了就要同步改這支測試",
	);
	return out;
}

test("治理頁不得殘留原生 alert() / confirm()", async () => {
	const sources = await dialogSources();

	for (const { path, source } of sources) {
		assert.doesNotMatch(
			source,
			/\balert\(/u,
			`${path} 還有原生 alert()，成功／失敗要走站內提示（role="status" / role="alert"）`,
		);
		assert.doesNotMatch(
			source,
			/\bconfirm\(/u,
			`${path} 還有原生 confirm()，治理確認要走站內對話框`,
		);
	}
});

test("刪除賣家帳號走 DeleteAccount，帳號 ID 取店家的 account_id，理由一併送出", async () => {
	const page = await readFile(MERCHANT_DETAIL, "utf8");
	const dialog = await readFile(
		"src/app/admin/merchants/[id]/SellerAccountDeleteDialog.tsx",
		"utf8",
	);

	assert.match(
		page,
		/useConnectMutation\(\s*IdentityAdminService\.method\.deleteAccount/u,
		"刪除帳號要走 IdentityAdminService.DeleteAccount（連線），不得再打 REST",
	);
	assert.doesNotMatch(
		page,
		/\/admin\/accounts/u,
		"詳情頁不得再出現已刪除的 DELETE /admin/accounts 端點",
	);
	assert.match(
		page,
		/mutateAsync\(\{\s*accountId: store\.accountId,\s*reason,\s*\}\)/u,
		"DeleteAccount 的帳號 ID 必須是店家的 account_id，理由必須一併送出",
	);
	assert.match(
		dialog,
		/validateReason\(\s*reason,/u,
		"理由必填與上限要在送出前擋下（與伺服器的 1000 字上限一致）",
	);
});

test("商品下架走 Connect CreateMeasure，商家詳情與商品列表都不打狀態 REST", async () => {
	const merchantPage = await readFile(MERCHANT_DETAIL, "utf8");
	const productsPage = await readFile(
		"src/app/admin/products/page.tsx",
		"utf8",
	);
	const dialog = await readFile(
		"src/app/admin/products/ProductTakedownDialog.tsx",
		"utf8",
	);

	assert.match(
		merchantPage,
		/SellerGovernanceAdminService\.method\.createMeasure/u,
	);
	assert.match(
		productsPage,
		/SellerGovernanceAdminService\.method\.createMeasure/u,
	);
	assert.match(merchantPage, /ProductTakedownDialog/u);
	assert.match(productsPage, /ProductTakedownDialog/u);
	assert.match(dialog, /kind=\{productTakedownKind\(\)\}/u);
	for (const page of [merchantPage, productsPage]) {
		assert.doesNotMatch(page, /\/api\/v1\/admin\/products\/[^`]+\/status/u);
	}
});

test("商家詳情頁本身沒有對話框骨架；對話框都在獨立元件", async () => {
	const page = await readFile(MERCHANT_DETAIL, "utf8");
	assert.doesNotMatch(
		page,
		/modal-overlay|adm-operation-dialog-overlay|role="dialog"/u,
	);
	assert.doesNotMatch(page, /useFocusTrap\(|useModalIsolation\(/u);
});
