import assert from "node:assert/strict";
import { access, readdir, readFile } from "node:fs/promises";
import test from "node:test";

const ROOT = "src/app/admin/moderation";
const exists = (path: string) =>
	access(path).then(
		() => true,
		() => false,
	);

async function sourceFiles(dir: string): Promise<string[]> {
	const out: string[] = [];
	for (const entry of await readdir(dir, { withFileTypes: true })) {
		const path = `${dir}/${entry.name}`;
		if (entry.isDirectory()) out.push(...(await sourceFiles(path)));
		else if (/\.(ts|tsx)$/u.test(entry.name)) out.push(path);
	}
	return out.sort();
}

test("路由：清單與案件詳情都在；舊的商家通報頁整個刪除", async () => {
	assert.ok(await exists("src/app/admin/reports/page.tsx"));
	assert.ok(await exists(`${ROOT}/cases/[id]/page.tsx`));
	assert.equal(await exists("src/app/admin/violation-reports"), false);
});

test("側欄：案件入口是內容審核佇列，沒有「商家通報」", async () => {
	const sidebar = await readFile("src/components/Layout/Sidebar.tsx", "utf8");
	assert.match(sidebar, /href: "\/admin\/reports"/u);
	assert.doesNotMatch(sidebar, /violation-reports|商家通報|商家違規 \/ 調查/u);
});

test("案件的每個對話框都用共用的 Dialog（a11y 由 Dialog 一處保證）", async () => {
	const dialogs = (await sourceFiles(ROOT)).filter((f) =>
		f.endsWith("Dialog.tsx"),
	);
	assert.equal(
		dialogs.length,
		6,
		"決定、改嚴重度、標記、詢問賣家、記下賣家的回覆、撤回詢問",
	);
	for (const dialog of dialogs) {
		assert.match(
			await readFile(dialog, "utf8"),
			/<Dialog\b/u,
			`${dialog} 沒有用共用的 Dialog`,
		);
	}
});

test("案件頁本身沒有 overlay（對話框都在獨立元件或共用的 Dialog）", async () => {
	for (const file of [
		`${ROOT}/cases/[id]/page.tsx`,
		"src/app/admin/reports/page.tsx",
	]) {
		assert.doesNotMatch(
			await readFile(file, "utf8"),
			/modal-overlay|useFocusTrap\(|useModalIsolation\(/u,
			file,
		);
	}
});

test("內部註記：措施與案件共用 governance/NotesSection，各自只給自己的讀取與新增", async () => {
	const measure = await readFile(
		"src/app/admin/measures/[id]/MeasureNotesSection.tsx",
		"utf8",
	);
	const notes = await readFile(`${ROOT}/cases/[id]/CaseNotes.tsx`, "utf8");
	assert.match(measure, /from "\.\.\/\.\.\/governance\/NotesSection"/u);
	assert.match(notes, /from "@\/app\/admin\/governance\/NotesSection"/u);
	const shared = await readFile(
		"src/app/admin/governance/NotesSection.tsx",
		"utf8",
	);
	assert.match(
		shared,
		/severityChangeText\(note\.severityChange\)/u,
		"改嚴重度的註記標頭",
	);
	assert.doesNotMatch(
		shared,
		/listMeasureNotes|listCaseNotes|createMeasureNote|createCaseNote/u,
	);
});

test("案件頁面不走舊的 gateway REST，也不用原生 alert／confirm", async () => {
	for (const file of await sourceFiles(ROOT)) {
		const source = await readFile(file, "utf8");
		assert.doesNotMatch(
			source,
			/services\/api"|\/api\/v1\//u,
			`${file} 還在用舊的 REST`,
		);
		assert.doesNotMatch(
			source,
			/\balert\(|\bconfirm\(/u,
			`${file} 有原生對話框`,
		);
	}
});

test("主管機關來函：側欄「主管機關來函」在「賣家 / 商品」分組、「賣家管理 / 審核」之後；三個頁面與四個對話框都在，對話框都用共用的 Dialog", async () => {
	const sidebar = await readFile("src/components/Layout/Sidebar.tsx", "utf8");
	const merchants = sidebar.indexOf('href: "/admin/merchants"');
	const orders = sidebar.indexOf('href: "/admin/authority-orders"');
	assert.ok(orders > merchants, "在賣家管理 / 審核之後");
	assert.ok(
		orders < sidebar.indexOf('href: "/admin/measures"'),
		"賣家管理 / 審核與措施與申覆之間",
	);
	assert.match(sidebar, /label: "主管機關來函"/u);
	const root = "src/app/admin/authority-orders";
	const files = await sourceFiles(root);
	for (const page of ["page.tsx", "new/page.tsx", "[id]/page.tsx"]) {
		assert.ok(files.includes(`${root}/${page}`), page);
	}
	const dialogs = files.filter((f) => f.endsWith("Dialog.tsx"));
	assert.equal(dialogs.length, 4, "完成來函、延長保存、記下告知、撤銷登記");
	for (const dialog of dialogs) {
		assert.match(await readFile(dialog, "utf8"), /<Dialog\b/u, dialog);
	}
});

test("從來函開的三個建立措施入口都帶來源來函（違規依據另帶新認定的來源來函）", async () => {
	const page = await readFile(
		"src/app/admin/authority-orders/[id]/page.tsx",
		"utf8",
	);
	for (const dialog of [
		"CreateMeasureDialog",
		"CreateRiskMeasureDialog",
		"CreateTerminationDialog",
	]) {
		const element = page.match(
			new RegExp(`<${dialog}\\b[\\s\\S]*?/>`, "u"),
		)?.[0];
		assert.ok(element, `找不到 <${dialog}`);
		assert.match(element, /sourceAuthorityOrder=\{sourceOrder\}/u, dialog);
	}
	assert.match(
		page,
		/initial=\{\{ sourceAuthorityOrderIds: \[order\.id\] \}\}/u,
		"違規依據的新認定帶來源來函",
	);
});
