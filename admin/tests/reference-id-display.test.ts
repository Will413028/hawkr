import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import test from "node:test";
import { scanNestedReferences } from "./fixtures/nested-reference-scan";
import { scanReferenceIds } from "./fixtures/reference-id-scan";

const SOURCE_ROOT = join(__dirname, "..", "src");

test("後台原始碼不直接印出店家、買家、帳號與管理員的 ID", () => {
	const files = readdirSync(SOURCE_ROOT, { recursive: true, encoding: "utf8" })
		.filter((name) => /\.tsx?$/u.test(name))
		.map((name) => join(SOURCE_ROOT, name));
	assert.ok(files.length > 100);
	const leaks = files.flatMap((file) =>
		scanReferenceIds(file, readFileSync(file, "utf8")).map(
			(leak) => `${relative(SOURCE_ROOT, file)}:${leak.line} ${leak.text}`,
		),
	);
	assert.deepEqual(leaks, []);
});

const blocked: [string, string][] = [
	["JSX 文字", "<td>{row.storeId}</td>"],
	["JSX 後備值", "<td>{buyer?.displayName || buyer?.buyerId}</td>"],
	["條件分支", "<td>{ok ? order.completedByAdminId : NONE}</td>"],
	["實體的 id", "<span>{store.id}</span>"],
	["列出的名單", "<li>{buyerId}</li>"],
	["模板字串", "const text = `店家 ${item.storeId}`;"],
	["JSX 內的模板字串", "<span>{`#${account.id}`}</span>"],
	["aria-label", "<button aria-label={`reveal ${row.accountId}`} />"],
	["label 屬性", "<Chip label={filters.buyerId} />"],
	["label 欄位", "const row = { label: account.id };"],
	[
		"label/value 對",
		'const field = { label: "店家", value: product.storeId };',
	],
	["String()", "<div>帳號 {String(item.accountId)}</div>"],
	["加號串接", '<div>{"帳號 " + accountId}</div>'],
];

const allowed: [string, string][] = [
	["共用元件", "<StoreReference id={row.storeId} />"],
	["href", "<Link href={`/admin/merchants/${row.storeId}`}>查看</Link>"],
	[
		"key 與 id 屬性",
		"<tr key={row.accountId} id={`linked-${row.accountId}`} />",
	],
	["請求參數", "client.getStore({ id: storeId });"],
	["請求的 oneof", 'const subject = { case: "storeId", value: storeId };'],
	["複製按鈕", '<CopyIconButton value={store.id} label="店家 ID" />'],
	["option 的值", "<option value={option.storeId}>{option.label}</option>"],
	["只當條件", "<div>{store.id && <Copy />}</div>"],
	["其他 ID", "<td>{row.externalAccountId}{row.orderNo}{measure.id}</td>"],
	["查詢鍵", "const key = `${quota.storeId}:${quota.etag}`;"],
];

for (const [name, source] of blocked)
	test(`擋下：${name}`, () => {
		assert.equal(scanReferenceIds("case.tsx", source).length, 1);
	});

for (const [name, source] of allowed)
	test(`放行：${name}`, () => {
		assert.deepEqual(scanReferenceIds("case.tsx", source), []);
	});

test("參照元件自帶連結與複製按鈕，不放進連結或按鈕裡", () => {
	const files = readdirSync(SOURCE_ROOT, { recursive: true, encoding: "utf8" })
		.filter((name) => name.endsWith(".tsx"))
		.map((name) => join(SOURCE_ROOT, name));
	assert.ok(files.length > 50);
	assert.deepEqual(
		files.flatMap((file) =>
			scanNestedReferences(
				relative(SOURCE_ROOT, file),
				readFileSync(file, "utf8"),
			),
		),
		[],
	);
	assert.equal(
		scanNestedReferences(
			"case.tsx",
			"<Link href={to}><b><StoreReference id={id} /></b></Link>",
		).length,
		1,
	);
	assert.deepEqual(
		scanNestedReferences("case.tsx", "<td><StoreReference id={id} /></td>"),
		[],
	);
});
