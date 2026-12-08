import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const SOURCE = readFileSync(
	new URL("../features/checkout/screens/CheckoutClient.tsx", import.meta.url),
	"utf8",
);

test("B02 的 Sheet 有人打得開（onChangeMethod 真的接到 CheckoutInvoiceSection）", () => {
	assert.match(
		SOURCE,
		/<InvoiceMethodSheet/,
		"結帳頁沒有渲染 InvoiceMethodSheet",
	);
	assert.match(
		SOURCE,
		/onChangeMethod=\{\(\) => setInvoiceSheetOpen\(true\)\}/,
		"CheckoutInvoiceSection 沒有接 onChangeMethod：Sheet 在 bundle 裡但打不開",
	);
	assert.match(
		SOURCE,
		/selection=\{invoiceSelection\}/,
		"CheckoutInvoiceSection 沒有接 selection：買家選完之後卡片還是顯示預設值",
	);
});

test("買家的選擇會進 confirm payload，且沒選時整包省略", () => {
	assert.match(
		SOURCE,
		/\.\.\.\(confirmInvoiceOf\(invoiceSelection\)/,
		"confirm payload 沒有帶上買家的發票選擇",
	);
	assert.match(
		SOURCE,
		/case "none":\s*\n\s*return undefined;/,
		"「不使用載具」沒有回 undefined：送一個空的 invoice 區塊會撞 chk_ois_pref_pair",
	);
});
