import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

const UI_FILES = [
	"src/features/delegated-operations/components/MerchantOperationEntry.tsx",
	"src/features/delegated-operations/components/OperationPreflightDialog.tsx",
	"src/features/delegated-operations/components/SessionAuditConsole.tsx",
	"src/features/delegated-operations/components/AuditDetailDialog.tsx",
	"src/features/delegated-operations/components/SessionRevokeDialog.tsx",
	"src/services/delegated-operations.ts",
];

async function readUiBundle() {
	return (
		await Promise.all(UI_FILES.map((file) => readFile(file, "utf8")))
	).join("\n");
}

test("代行 UI 只呼叫專用 same-origin routes，不碰 seller API 或 token storage", async () => {
	const source = await readUiBundle();
	assert.doesNotMatch(source, /\/api\/bff/u);
	assert.doesNotMatch(source, /\/api\/v1\/app\//u);
	assert.doesNotMatch(source, /sellerToken|accessToken|refreshToken/u);
	assert.doesNotMatch(source, /localStorage|sessionStorage/u);
	assert.match(source, /\/api\/admin\/delegated-operations/u);
});

test("高權限 preflight dialog 走共用 Dialog（modal 語意、focus trap、背景隔離都在 Dialog 內）", async () => {
	const [preflight, dialog, a11y] = await Promise.all([
		readFile(
			"src/features/delegated-operations/components/OperationPreflightDialog.tsx",
			"utf8",
		),
		readFile("src/components/UI/Dialog.tsx", "utf8"),
		readFile("src/lib/a11y.ts", "utf8"),
	]);
	assert.match(preflight, /<Dialog\b/u);
	assert.doesNotMatch(preflight, /role="dialog"/u);
	assert.match(dialog, /role="dialog"/u);
	assert.match(dialog, /aria-modal="true"/u);
	assert.match(dialog, /useFocusTrap/u);
	assert.match(dialog, /useModalStack/u);
	assert.match(dialog, /useEscapeKey/u);
	assert.match(a11y, /\.inert = true/u);
});

test("詳情頁的代行入口資格交給 preflight，不自建第二份店家判準", async () => {
	const [merchantPage, entry] = await Promise.all([
		readFile("src/app/admin/merchants/[id]/page.tsx", "utf8"),
		readFile(
			"src/features/delegated-operations/components/MerchantOperationEntry.tsx",
			"utf8",
		),
	]);
	assert.match(
		merchantPage,
		/<MerchantOperationEntry[^>]*\n\s*storeId=\{store\.id\}\n\s*enabled\n\s*resolveEligibility\n/u,
		"詳情頁必須把資格判定交給 preflight（enabled + resolveEligibility）",
	);
	assert.doesNotMatch(
		merchantPage,
		/enabled=\{[^}]*activeSuspension[^}]*\}/u,
		"詳情頁又自建了一份店家資格判準 ⇒ 治理停權與 allowlist 兩側再度失明",
	);
	assert.match(entry, /getDelegatedOperationPreflight/u);
	assert.match(entry, /preflightQuery\.data\.target\.storeId !== storeId/u);
	assert.match(entry, /eligibilityGateLabel/u);
	assert.match(entry, /preflightDenial\.message/u);
});

test("賣家列表提供分離的詳情與代行入口，且 preflight 只在開啟後查詢", async () => {
	const [merchantList, entry, preflight] = await Promise.all([
		readFile("src/app/admin/merchants/page.tsx", "utf8"),
		readFile(
			"src/features/delegated-operations/components/MerchantOperationEntry.tsx",
			"utf8",
		),
		readFile(
			"src/features/delegated-operations/components/OperationPreflightDialog.tsx",
			"utf8",
		),
	]);
	assert.match(merchantList, /m\.delegationUnavailabilities/u);
	assert.doesNotMatch(merchantList, /isActive && !isSuspended/u);
	assert.match(merchantList, /rowState\(m\)/u);
	assert.doesNotMatch(
		merchantList,
		/contactEmail|overallCertificationStatus|lifecycleStatus/u,
		"列表頁又讀了舊 REST 的欄位 ⇒ 資格判定回到 gateway 的綜合狀態",
	);
	assert.match(merchantList, /label="代行營運"/u);
	assert.match(merchantList, /<MaterialSymbol name="search"/u);
	assert.match(
		entry,
		/enabled: enabled && \(resolveEligibility \|\| dialogOpen \|\| startDenied\)/u,
	);
	assert.doesNotMatch(
		merchantList,
		/resolveEligibility/u,
		"列表頁傳了 resolveEligibility ⇒ 一頁十列就是十次 preflight",
	);
	assert.match(entry, /getDelegatedOperationPreflight/u);
	assert.match(preflight, /type="radio"/u);
	assert.doesNotMatch(preflight, /type="checkbox"/u);
});

test("建立工作階段是頂層表單導覽，不是 fetch，也不在瀏覽器端組工作區網址", async () => {
	const preflight = await readFile(
		"src/features/delegated-operations/components/OperationPreflightDialog.tsx",
		"utf8",
	);
	assert.match(preflight, /method: "post"/u);
	assert.match(preflight, /action: START_ACTION/u);
	assert.match(
		preflight,
		/START_ACTION = "\/api\/admin\/delegated-operations"/u,
	);
	assert.match(preflight, /name="storeId"/u);
	assert.match(preflight, /name="reasonCode"/u);
	assert.match(preflight, /name="caseReference"/u);
	assert.match(preflight, /name="ttlSeconds"/u);
	assert.match(preflight, /name="idempotencyKey"/u);
	assert.doesNotMatch(preflight, /fetch\(/u);
	assert.doesNotMatch(preflight, /\/operate\//u);
	assert.doesNotMatch(preflight, /adm\/enter/u);
});

test("CodeMeta 鏡像的動作鍵集合與封閉值域完全相等", async () => {
	const [
		{ DELEGATION_AUDIT_ACTION_LABEL },
		{ DELEGATED_AUDIT_ACTIONS },
		{ DELEGATED_AUDIT_ACTION_POST_FREEZE_LABELS },
	] = await Promise.all([
		import("../src/lib/codemeta"),
		import("../src/features/delegated-operations/governance"),
		import("../src/features/delegated-operations/labels"),
	]);
	assert.deepEqual(
		[
			...Object.keys(DELEGATION_AUDIT_ACTION_LABEL),
			...Object.keys(DELEGATED_AUDIT_ACTION_POST_FREEZE_LABELS),
		].sort(),
		[...DELEGATED_AUDIT_ACTIONS].sort(),
	);
	for (const [action, label] of Object.entries({
		...DELEGATION_AUDIT_ACTION_LABEL,
		...DELEGATED_AUDIT_ACTION_POST_FREEZE_LABELS,
	})) {
		assert.notEqual(label, action, `${action} 沒有中文標籤`);
		assert.doesNotMatch(label, /[A-Z]{2,}_/u, `${action} 的標籤看起來仍是常數`);
	}
});

test("動作下拉渲染標籤而不是常數，且權威值優先於鏡像", async () => {
	const console_ = await readFile(
		"src/features/delegated-operations/components/SessionAuditConsole.tsx",
		"utf8",
	);
	assert.match(
		console_,
		/<option key=\{value\} value=\{value\}>\s*\{codeLabel\(actionLabels, value\)\}/u,
	);
	assert.match(console_, /labels\[entry\.action\] = entry\.actionLabel/u);
	assert.match(console_, /<strong>\{entry\.actionLabel\}<\/strong>/u);
});

test("兩張寬表的關鍵欄有結構性保護，不是靠剛好塞得下", async () => {
	const [merchantCss, delegationCss] = await Promise.all([
		readFile("src/styles/pages/MerchantManagement.css", "utf8"),
		readFile("src/styles/pages/DelegatedOperations.css", "utf8"),
	]);
	assert.match(
		merchantCss,
		/\.merchant-management \.merchant-table td:last-child \{[^}]*position: sticky;[^}]*right: 0;/u,
	);
	assert.match(
		merchantCss,
		/\.merchant-table tbody tr \{[^}]*--merchant-row-tint: transparent;/u,
	);
	const delegationRules = stripCssComments(delegationCss);
	assert.doesNotMatch(delegationRules, /\.adm-audit-layout\b/u);
	assert.doesNotMatch(
		delegationRules,
		/\.adm-audit-main \{[^}]*flex(?:-basis)?:/u,
		".adm-audit-main 又有 flex-basis ⇒ 它旁邊被塞了第二欄",
	);
	assert.match(
		delegationCss,
		/\.adm-audit-col-summary \{[^}]*width: 100%;[^}]*min-width: var\(--adm-audit-summary-min\);/u,
	);
});

type Decl = { prop: string; value: string };
type ParsedRule = { selector: string; decls: Decl[]; order: number };

function acceptsMedia(condition: string, viewport: number): boolean {
	const max = /\(\s*max-width:\s*(\d+)px\s*\)/u.exec(condition);
	const min = /\(\s*min-width:\s*(\d+)px\s*\)/u.exec(condition);
	if (!max && !min) return false;
	if (max && viewport > Number(max[1])) return false;
	if (min && viewport < Number(min[1])) return false;
	return true;
}

function parseCss(
	source: string,
	viewport: number,
	base: number,
): ParsedRule[] {
	const clean = source.replace(/\/\*[\s\S]*?\*\//gu, "");
	const rules: ParsedRule[] = [];
	let order = base;
	const walk = (text: string, inAccepted: boolean) => {
		let i = 0;
		while (i < text.length) {
			const brace = text.indexOf("{", i);
			if (brace === -1) break;
			const prelude = text.slice(i, brace).trim();
			let depth = 1;
			let j = brace + 1;
			while (j < text.length && depth > 0) {
				if (text[j] === "{") depth++;
				else if (text[j] === "}") depth--;
				j++;
			}
			const body = text.slice(brace + 1, j - 1);
			if (prelude.startsWith("@")) {
				if (prelude.startsWith("@media")) {
					walk(body, inAccepted && acceptsMedia(prelude, viewport));
				}
			} else if (inAccepted) {
				const decls: Decl[] = [];
				for (const part of body.split(";")) {
					const c = part.indexOf(":");
					if (c === -1) continue;
					const prop = part.slice(0, c).trim();
					const value = part.slice(c + 1).trim();
					if (prop && value) decls.push({ prop, value });
				}
				if (decls.length)
					rules.push({ selector: prelude, decls, order: order++ });
			}
			i = j;
		}
	};
	walk(clean, true);
	return rules;
}

type Compound = Set<string>;
type ElementPath = { ancestors: Compound[]; subject: Compound };

const TOKEN =
	/(::?[a-z-]+(?:\([^)]*\))?|[.#][\w-]+|\[[^\]]*\]|[a-z][\w-]*|\*)/giu;
function tokenize(compound: string): string[] {
	return compound.match(TOKEN) ?? [];
}

function specificity(selector: string): [number, number, number] {
	let a = 0;
	let b = 0;
	let c = 0;
	for (const t of tokenize(selector)) {
		if (t.startsWith("#")) a++;
		else if (t.startsWith("::")) c++;
		else if (t.startsWith(".") || t.startsWith("[") || t.startsWith(":")) b++;
		else if (t !== "*") c++;
	}
	return [a, b, c];
}

function matches(selector: string, el: ElementPath): boolean {
	if (/[+~]/u.test(selector) || selector.includes(":not(")) return false;
	const parts = selector.trim().split(/\s+/u);
	if (parts.at(-1) === ">") return false;
	const subject = tokenize(parts.at(-1) as string);
	if (!subject.every((t) => el.subject.has(t))) return false;
	let idx = el.ancestors.length - 1;
	let directParent = false;
	for (let p = parts.length - 2; p >= 0; p--) {
		if (parts[p] === ">") {
			directParent = true;
			continue;
		}
		const want = tokenize(parts[p]);
		if (directParent) {
			if (idx < 0) return false;
			const parent = el.ancestors[idx];
			idx--;
			if (!want.every((t) => parent.has(t))) return false;
			directParent = false;
			continue;
		}
		let found = false;
		while (idx >= 0) {
			const anc = el.ancestors[idx];
			idx--;
			if (want.every((t) => anc.has(t))) {
				found = true;
				break;
			}
		}
		if (!found) return false;
	}
	return true;
}

type Won = { value: string; spec: [number, number, number]; order: number };

function wins(
	spec: [number, number, number],
	order: number,
	cur: Won | undefined,
): boolean {
	if (!cur) return true;
	for (let i = 0; i < 3; i++) {
		if (spec[i] !== cur.spec[i]) return spec[i] > cur.spec[i];
	}
	return order >= cur.order;
}

const BG_LONGHANDS = ["background-color", "background-image"] as const;

function resolveBackground(rules: ParsedRule[], el: ElementPath) {
	const won: Record<string, Won> = {};
	const consider = (
		prop: string,
		value: string,
		spec: [number, number, number],
		order: number,
	) => {
		if (wins(spec, order, won[prop])) {
			won[prop] = { value, spec, order };
		}
	};
	for (const rule of rules) {
		for (const sel of rule.selector.split(",")) {
			const s = sel.trim();
			if (!s || !matches(s, el)) continue;
			const spec = specificity(s);
			for (const d of rule.decls) {
				if (d.prop === "background") {
					consider("background-color", d.value, spec, rule.order);
					consider(
						"background-image",
						/gradient|url\(/u.test(d.value) ? d.value : "none",
						spec,
						rule.order,
					);
				} else if ((BG_LONGHANDS as readonly string[]).includes(d.prop)) {
					consider(d.prop, d.value, spec, rule.order);
				}
			}
		}
	}
	return {
		"background-color": won["background-color"]?.value ?? "transparent",
		"background-image": won["background-image"]?.value ?? "none",
	};
}

function resolveProps(
	rules: ParsedRule[],
	el: ElementPath,
	wanted: readonly string[],
): Record<string, string | undefined> {
	const won: Record<string, Won> = {};
	const consider = (
		prop: string,
		value: string,
		spec: [number, number, number],
		order: number,
	) => {
		if (!wanted.includes(prop)) return;
		if (wins(spec, order, won[prop])) won[prop] = { value, spec, order };
	};
	for (const rule of rules) {
		for (const sel of rule.selector.split(",")) {
			const s = sel.trim();
			if (!s || !matches(s, el)) continue;
			const spec = specificity(s);
			for (const d of rule.decls) {
				if (d.prop === "overflow") {
					consider("overflow-x", d.value, spec, rule.order);
					consider("overflow-y", d.value, spec, rule.order);
				} else if (d.prop === "flex") {
					const parts = d.value.split(/\s+/u);
					const KEYWORDS: Record<string, [string, string, string]> = {
						none: ["0", "0", "auto"],
						auto: ["1", "1", "auto"],
						initial: ["0", "1", "auto"],
					};
					const kw = KEYWORDS[d.value.trim()];
					const [grow, shrink, basis] = kw
						? kw
						: parts.length >= 3
							? (parts as [string, string, string])
							: parts.length === 2
								? [parts[0], parts[1], "0%"]
								: [parts[0], "1", "0%"];
					consider("flex-grow", grow, spec, rule.order);
					consider("flex-shrink", shrink, spec, rule.order);
					consider("flex-basis", basis, spec, rule.order);
				} else {
					consider(d.prop, d.value, spec, rule.order);
				}
			}
		}
	}
	const out: Record<string, string | undefined> = {};
	for (const prop of wanted) out[prop] = won[prop]?.value;
	return out;
}

type JsxNode = {
	tag: string;
	attrs: string;

	className: string;
	children: JsxNode[];

	text: string;
};

const JSX_TAG =
	/<(\/?)([A-Za-z][\w.]*)?((?:"[^"]*"|'[^']*'|`[^`]*`|\{(?:[^{}]|\{(?:[^{}]|\{[^{}]*\})*\})*\}|[^>"'`{}])*?)(\/?)>/gu;

function stripCssComments(css: string): string {
	return css.replace(/\/\*[\s\S]*?\*\//gu, "");
}

function stripJsxComments(source: string): string {
	return source
		.replace(/\{\s*\/\*[\s\S]*?\*\/\s*\}/gu, "")
		.replace(/\/\*[\s\S]*?\*\//gu, "")
		.replace(/^[ \t]*\/\/.*$/gmu, "");
}

function classNameOf(attrs: string): string {
	const literal = /className="([^"]*)"/u.exec(attrs);
	if (literal) return literal[1];
	const expression = /className=\{([\s\S]*?)\}/u.exec(attrs);
	return expression ? expression[1] : "";
}

function parseJsx(rawSource: string): JsxNode {
	const source = stripJsxComments(rawSource);
	const root: JsxNode = {
		tag: "#root",
		attrs: "",
		className: "",
		children: [],
		text: "",
	};
	const stack: JsxNode[] = [root];
	let consumed = 0;
	for (const match of source.matchAll(JSX_TAG)) {
		const top = stack[stack.length - 1];
		const at = match.index as number;
		top.text += source.slice(consumed, at);
		consumed = at + match[0].length;
		const tag = match[2] ?? "";
		if (match[1] === "/") {
			for (let i = stack.length - 1; i > 0; i--) {
				if (stack[i].tag === tag) {
					stack.length = i;
					break;
				}
			}
			continue;
		}
		const node: JsxNode = {
			tag,
			attrs: match[3] ?? "",
			className: classNameOf(match[3] ?? ""),
			children: [],
			text: "",
		};
		top.children.push(node);
		if (match[4] !== "/") stack.push(node);
	}
	stack[stack.length - 1].text += source.slice(consumed);
	return root;
}

function domChildren(node: JsxNode): JsxNode[] {
	return node.children.flatMap((child) =>
		child.tag === "" ? domChildren(child) : [child],
	);
}

function findJsx(
	node: JsxNode,
	predicate: (n: JsxNode) => boolean,
	found: JsxNode[] = [],
): JsxNode[] {
	for (const child of node.children) {
		if (predicate(child)) found.push(child);
		findJsx(child, predicate, found);
	}
	return found;
}

function hasJsxClass(node: JsxNode, className: string): boolean {
	return node.className.split(/[\s"'`]+/u).includes(className);
}

const ADMIN_CHROME: Compound[] = [
	new Set(["main", ".page-content"]),
	new Set(["div", ".merchant-management"]),
	new Set(["div", ".merchant-table-container"]),
	new Set(["table", ".merchant-table"]),
	new Set(["tbody"]),
];

function rowStates(): Array<{ name: string; row: string[] }> {
	return [
		{ name: "一般", row: ["tr"] },
		{ name: "hover", row: ["tr", ":hover"] },
		{ name: "selected", row: ["tr", ".selected"] },
		{ name: "selected + hover", row: ["tr", ".selected", ":hover"] },
		{ name: "active", row: ["tr", ":active"] },
	];
}

async function merchantTableRules(viewport: number) {
	const [refresh, merchant] = await Promise.all([
		readFile("src/styles/AdminVisualRefresh.css", "utf8"),
		readFile("src/styles/pages/MerchantManagement.css", "utf8"),
	]);
	return [
		...parseCss(refresh, viewport, 0),
		...parseCss(merchant, viewport, 100_000),
	];
}

test("解 cascade：釘住的欄與同列其他儲存格在每一種列狀態下同色", async () => {
	for (const viewport of [1440, 1920]) {
		const rules = await merchantTableRules(viewport);
		for (const { name, row } of rowStates()) {
			const ancestors = [...ADMIN_CHROME, new Set(row)];
			const first = resolveBackground(rules, {
				ancestors,
				subject: new Set(["td", ":first-child"]),
			});
			const last = resolveBackground(rules, {
				ancestors,
				subject: new Set(["td", ":last-child"]),
			});
			assert.deepEqual(
				last,
				first,
				`${viewport}px / ${name}：釘住的欄(${JSON.stringify(last)}) 與其他儲存格(${JSON.stringify(first)}) 不同色`,
			);
			assert.notEqual(
				last["background-color"],
				"transparent",
				`${viewport}px / ${name}：釘住的欄沒有不透明底色`,
			);
		}
	}
});

test("解 cascade：釘住的表頭與其他表頭同色", async () => {
	const rules = await merchantTableRules(1440);
	const ancestors = [
		...ADMIN_CHROME.slice(0, 4),
		new Set(["thead"]),
		new Set(["tr"]),
	];
	const first = resolveBackground(rules, {
		ancestors,
		subject: new Set(["th", ":first-child"]),
	});
	const last = resolveBackground(rules, {
		ancestors,
		subject: new Set(["th", ":last-child"]),
	});
	assert.deepEqual(
		last,
		first,
		`釘住的表頭 ${JSON.stringify(last)} 與其他表頭 ${JSON.stringify(first)} 不同色`,
	);
	assert.notEqual(first["background-color"], "transparent");
});

test("摘要欄下限讀的是變數，且不加無效的 max-width", async () => {
	const css = await readFile(
		"src/styles/pages/DelegatedOperations.css",
		"utf8",
	);
	assert.doesNotMatch(
		stripCssComments(css),
		/--adm-audit-fixed-cols/u,
		"側欄換行門檻的調校值又回來了 ⇒ 稽核內容被改回側欄，或留了一個沒人讀的死值",
	);
	assert.match(
		css,
		/\.adm-audit-col-summary \{[^}]*min-width: var\(--adm-audit-summary-min\)/u,
	);
	const summary = /\.adm-audit-col-summary \{[^}]*\}/u.exec(css)?.[0] ?? "";
	assert.doesNotMatch(summary, /max-width/u);
});

type Rgba = { r: number; g: number; b: number; a: number };

function customProperties(
	rules: ParsedRule[],
	el: ElementPath,
): Map<string, string> {
	const chain: ElementPath[] = el.ancestors.map((subject, i) => ({
		ancestors: el.ancestors.slice(0, i),
		subject,
	}));
	chain.push(el);
	const env = new Map<string, string>();
	for (const node of chain) {
		const won = new Map<string, Won>();
		for (const rule of rules) {
			for (const sel of rule.selector.split(",")) {
				const s = sel.trim();
				if (!s || !matches(s, node)) continue;
				const spec = specificity(s);
				for (const d of rule.decls) {
					if (!d.prop.startsWith("--")) continue;
					if (wins(spec, rule.order, won.get(d.prop)))
						won.set(d.prop, { value: d.value, spec, order: rule.order });
				}
			}
		}
		for (const [name, decl] of won) env.set(name, decl.value);
	}
	return env;
}

function deref(value: string, env: Map<string, string>): string {
	let out = value;
	for (let i = 0; i < 10 && out.includes("var("); i++) {
		out = out.replace(
			/var\(\s*(--[\w-]+)\s*(?:,([^()]*))?\)/gu,
			(_m, name: string, fallback?: string) =>
				env.get(name) ?? (fallback ?? "").trim(),
		);
	}
	return out.trim();
}

function parseColor(value: string): Rgba | null {
	const v = value.trim().toLowerCase();
	if (v === "transparent") return { r: 0, g: 0, b: 0, a: 0 };
	const fn = /^rgba?\(([^)]*)\)$/u.exec(v);
	if (fn) {
		const parts = fn[1]
			.split(/[\s,/]+/u)
			.filter(Boolean)
			.map(Number);
		if (parts.length < 3 || parts.slice(0, 3).some(Number.isNaN)) return null;
		return {
			r: parts[0],
			g: parts[1],
			b: parts[2],
			a: parts.length > 3 ? parts[3] : 1,
		};
	}
	const hexMatch = /^#([0-9a-f]{3}|[0-9a-f]{6})$/u.exec(v);
	if (hexMatch) {
		const h =
			hexMatch[1].length === 3
				? [...hexMatch[1]].map((c) => c + c).join("")
				: hexMatch[1];
		return {
			r: Number.parseInt(h.slice(0, 2), 16),
			g: Number.parseInt(h.slice(2, 4), 16),
			b: Number.parseInt(h.slice(4, 6), 16),
			a: 1,
		};
	}
	return null;
}

function hue({ r, g, b }: Rgba): number | null {
	const R = r / 255;
	const G = g / 255;
	const B = b / 255;
	const max = Math.max(R, G, B);
	const min = Math.min(R, G, B);
	const d = max - min;
	if (d === 0) return null;
	const h =
		max === R
			? ((G - B) / d) % 6
			: max === G
				? (B - R) / d + 2
				: (R - G) / d + 4;
	return (h * 60 + 360) % 360;
}

test("解 cascade：selected 與 selected:hover 是同一個色系，且 hover 更深", async () => {
	const rules = await merchantTableRules(1440);
	const tintOf = (row: string[]): Rgba => {
		const el: ElementPath = { ancestors: ADMIN_CHROME, subject: new Set(row) };
		const env = customProperties(rules, el);
		const raw = env.get("--merchant-row-tint");
		assert.ok(raw, `${row.join("")} 解不出 --merchant-row-tint`);
		const color = parseColor(deref(raw, env));
		assert.ok(color, `${row.join("")} 的列色解不成顏色：${raw}`);
		return color;
	};

	const selected = tintOf(["tr", ".selected"]);
	const hovered = tintOf(["tr", ".selected", ":hover"]);
	const hs = hue(selected);
	const hh = hue(hovered);
	assert.ok(
		hs !== null && hh !== null,
		`已選取的列色必須有色相：selected=${JSON.stringify(selected)} hover=${JSON.stringify(hovered)}`,
	);
	const delta = Math.abs(((hs - hh + 540) % 360) - 180);
	assert.ok(
		delta <= 15,
		`selected(hue ${hs.toFixed(1)}°) 與 selected:hover(hue ${hh.toFixed(1)}°) 差 ${delta.toFixed(1)}° —— 同一個狀態在滑鼠移入時換了色系`,
	);
	assert.ok(
		hovered.a > selected.a,
		`selected:hover(alpha ${hovered.a}) 必須比 selected(alpha ${selected.a}) 深，否則 hover 沒有視覺回饋`,
	);
});

async function dialogRules(viewport: number) {
	const [globals, refresh, dialogCss, delegation] = await Promise.all([
		readFile("src/app/globals.css", "utf8"),
		readFile("src/styles/AdminVisualRefresh.css", "utf8"),
		readFile("src/components/UI/Dialog.css", "utf8"),
		readFile("src/styles/pages/DelegatedOperations.css", "utf8"),
	]);
	return [
		...parseCss(globals, viewport, 0),
		...parseCss(refresh, viewport, 100_000),
		...parseCss(dialogCss, viewport, 200_000),
		...parseCss(delegation, viewport, 300_000),
	];
}

const DIALOG_CHROME: Compound[] = [
	new Set(["div", ".adm-operation-dialog-overlay"]),
];
const DIALOG: Compound = new Set([
	"div",
	".adm-operation-dialog",
	".adm-operation-dialog--preflight",
]);

function scrolls(value: string | undefined): boolean {
	return value === "auto" || value === "scroll";
}

test("解 cascade：對話框三段式，只有內容區捲動、動作列永遠在畫面上", async () => {
	for (const viewport of [1440, 760]) {
		const rules = await dialogRules(viewport);
		const where = `${viewport}px`;

		const dialog = resolveProps(
			rules,
			{ ancestors: DIALOG_CHROME, subject: DIALOG },
			["display", "flex-direction", "overflow-x", "overflow-y", "max-height"],
		);
		assert.equal(dialog.display, "flex", `${where}：對話框不是 flex 容器`);
		assert.equal(
			dialog["flex-direction"],
			"column",
			`${where}：對話框不是 column`,
		);
		assert.ok(
			!scrolls(dialog["overflow-y"]),
			`${where}：對話框自己在捲（overflow-y: ${dialog["overflow-y"]}）⇒ 動作列會跟著捲出可視區`,
		);
		assert.ok(
			dialog["max-height"],
			`${where}：對話框沒有 max-height，內容長時會超出視窗`,
		);

		const form = resolveProps(
			rules,
			{ ancestors: [...DIALOG_CHROME, DIALOG], subject: new Set(["form"]) },
			["display", "flex-direction", "min-height", "flex-grow", "flex-shrink"],
		);
		assert.equal(form.display, "flex", `${where}：<form> 這一層不是 flex 容器`);
		assert.equal(
			form["flex-direction"],
			"column",
			`${where}：<form> 不是 column`,
		);
		assert.equal(
			form["min-height"],
			"0",
			`${where}：<form> 少了 min-height: 0 ⇒ body 會撐高對話框，overflow-y 永遠不生效`,
		);
		assert.equal(form["flex-grow"], "1", `${where}：<form> 不吃剩餘高度`);

		const body = resolveProps(
			rules,
			{
				ancestors: [...DIALOG_CHROME, DIALOG, new Set(["form"])],
				subject: new Set(["div", ".adm-operation-dialog-body"]),
			},
			["overflow-y", "min-height", "flex-grow"],
		);
		assert.ok(
			scrolls(body["overflow-y"]),
			`${where}：內容區不捲（overflow-y: ${body["overflow-y"]}）⇒ 長內容會被裁掉而不是捲動`,
		);
		assert.equal(
			body["min-height"],
			"0",
			`${where}：內容區少了 min-height: 0 ⇒ 它會撐到內容全高，捲動與釘住雙雙失效`,
		);
		assert.equal(body["flex-grow"], "1", `${where}：內容區不吃剩餘高度`);

		const actions = resolveProps(
			rules,
			{
				ancestors: [...DIALOG_CHROME, DIALOG, new Set(["form"])],
				subject: new Set([
					"div",
					".adm-operation-dialog-actions",
					".adm-operation-dialog-actions--preflight",
				]),
			},
			["flex-shrink", "overflow-y"],
		);
		assert.equal(
			actions["flex-shrink"],
			"0",
			`${where}：動作列可被壓縮（flex-shrink: ${actions["flex-shrink"]}）`,
		);
		assert.ok(
			!scrolls(actions["overflow-y"]),
			`${where}：動作列自己成了捲動區`,
		);
	}
});

const FORM_DIALOGS = [
	"src/features/delegated-operations/components/OperationPreflightDialog.tsx",
	"src/features/delegated-operations/components/SessionRevokeDialog.tsx",
] as const;

test("解 DOM：<form> 是對話框的直接子層，`> form` 那條規則才命中", async () => {
	const { createRequire } = await import("node:module");
	const req = createRequire(`${process.cwd()}/tests/anchor.js`);
	req.extensions[".css"] = () => {};
	const { createElement } = req("react") as {
		createElement: (type: unknown, props?: unknown, ...c: unknown[]) => unknown;
	};
	const { renderToStaticMarkup } = req("react-dom/server") as {
		renderToStaticMarkup: (element: unknown) => string;
	};
	const { JSDOM } = req("jsdom") as {
		JSDOM: new (html: string) => { window: { document: Document } };
	};
	const Dialog = req("../src/components/UI/Dialog").default as unknown;
	const html = renderToStaticMarkup(
		createElement(
			Dialog,
			{
				variant: "operation",
				title: "t",
				onClose: () => {},
				form: { onSubmit: () => {} },
				footer: "f",
			},
			"b",
		),
	);
	const doc = new JSDOM(html).window.document;
	assert.ok(
		doc.querySelector(".adm-operation-dialog > form"),
		"<form> 不是 .adm-operation-dialog 的直接子層 ⇒ min-height: 0 不再傳遞，送出鍵回到畫面外",
	);
	for (const cls of [
		"adm-operation-dialog-body",
		"adm-operation-dialog-actions",
	]) {
		assert.ok(
			doc.querySelector(`.adm-operation-dialog > form > .${cls}`),
			`.${cls} 不是 <form> 的直接子層`,
		);
	}
	for (const file of FORM_DIALOGS) {
		const source = await readFile(file, "utf8");
		assert.match(source, /\bform=\{/u, `${file}：沒有用 Dialog 的 form 屬性`);
		assert.doesNotMatch(source, /<form\b/u, `${file}：自己放了 <form>`);
	}
});

async function merchantHeaderRules(viewport: number) {
	const [globals, refresh, delegation, cert] = await Promise.all([
		readFile("src/app/globals.css", "utf8"),
		readFile("src/styles/AdminVisualRefresh.css", "utf8"),
		readFile("src/styles/pages/DelegatedOperations.css", "utf8"),
		readFile("src/styles/pages/MerchantCertificationDetail.css", "utf8"),
	]);
	return [
		...parseCss(globals, viewport, 0),
		...parseCss(refresh, viewport, 100_000),
		...parseCss(delegation, viewport, 200_000),
		...parseCss(cert, viewport, 300_000),
	];
}

test("解 cascade：代行錯誤帶不定義 header 工具列的寬度", async () => {
	const rules = await merchantHeaderRules(1440);
	const headerChrome: Compound[] = [
		new Set(["main", ".page-content"]),
		new Set(["div", ".certification-detail-page"]),
		new Set(["div", ".detail-header"]),
	];

	const entryPath: ElementPath = {
		ancestors: [...headerChrome, new Set(["div", ".header-actions"])],
		subject: new Set(["div", ".adm-operation-entry"]),
	};
	const entry = resolveProps(rules, entryPath, ["flex-direction", "max-width"]);
	assert.equal(
		entry["flex-direction"],
		"column",
		"入口仍是橫排 ⇒ 錯誤帶會與按鈕爭同一行的寬度",
	);
	assert.equal(entry["max-width"], "100%", "入口沒有以容器為上限");

	const band = resolveProps(
		rules,
		{
			ancestors: [...entryPath.ancestors, entryPath.subject],
			subject: new Set(["div", ".adm-operation-error"]),
		},
		["max-width"],
	);
	assert.ok(
		band["max-width"] && band["max-width"] !== "none",
		`入口內的錯誤帶沒有寬度上限（max-width: ${band["max-width"]}）⇒ 它會以 max-content 撐寬整個 header`,
	);

	const trace = resolveProps(
		rules,
		{
			ancestors: [
				...entryPath.ancestors,
				entryPath.subject,
				new Set(["div", ".adm-operation-error"]),
				new Set(["div"]),
			],
			subject: new Set(["span", ".adm-operation-trace"]),
		},
		["overflow-wrap", "word-break"],
	);
	assert.ok(
		trace["overflow-wrap"] === "anywhere" ||
			trace["overflow-wrap"] === "break-word" ||
			trace["word-break"] === "break-all",
		`追蹤編號不會斷行（overflow-wrap: ${trace["overflow-wrap"]} / word-break: ${trace["word-break"]}）⇒ 它會穿出被 max-width 夾住的錯誤帶`,
	);

	const dialogBand = resolveProps(
		rules,
		{
			ancestors: [
				new Set(["div", ".adm-operation-dialog-overlay"]),
				DIALOG,
				new Set(["form"]),
				new Set(["div", ".adm-operation-dialog-body"]),
			],
			subject: new Set(["div", ".adm-operation-error"]),
		},
		["max-width"],
	);
	assert.equal(
		dialogBand["max-width"],
		undefined,
		`對話框內的錯誤帶被加了寬度上限（${dialogBand["max-width"]}），那裡它應該撐滿`,
	);

	const left = resolveProps(
		rules,
		{
			ancestors: headerChrome,
			subject: new Set(["div", ".header-left"]),
		},
		["flex-grow", "flex-shrink", "flex-basis", "min-width"],
	);
	assert.equal(left["flex-grow"], "1", "`.header-left` 不吃剩餘寬度");
	assert.ok(
		left["flex-shrink"] !== "0",
		"`.header-left` 不收縮 ⇒ 與同樣不收縮的操作列一起把 header 推出卡片外",
	);
	assert.equal(
		left["flex-basis"],
		"0",
		"`.header-left` 的 flex-basis 不是 0 ⇒ 它的 hypothetical main size 回到 max-content（那排 meta 攤成一行 >1300px）",
	);
	assert.equal(
		left["min-width"],
		"0",
		"`.header-left` 少了 min-width: 0 ⇒ flex 的自動最小尺寸（min-content）會讓它溢出而不是換行",
	);
});

test("帶自訂 onSubmit 驗證的表單一律 noValidate，錯誤走產品自有的錯誤帶", async () => {
	const forms = [
		[
			"src/features/delegated-operations/components/OperationPreflightDialog.tsx",
			["請選擇代行原因。", "請填寫可追溯的案件編號或工單編號。"],
		],
		[
			"src/features/delegated-operations/components/SessionRevokeDialog.tsx",
			["請填寫撤銷理由，它會寫入治理紀錄。"],
		],
	] as const;
	for (const [file, messages] of forms) {
		const source = await readFile(file, "utf8");
		const code = source
			.replace(/\/\*[\s\S]*?\*\//gu, "")
			.replace(/^\s*\/\/.*$/gmu, "");
		assert.doesNotMatch(code, /<form\b/u, `${file}：自己放了 <form>`);
		assert.match(code, /\bform=\{/u, `${file}：沒有走 Dialog 的 form`);
		assert.match(
			code,
			/\brequired\b/u,
			`${file}：沒有 required 了？請重看本清單`,
		);
		for (const message of messages) {
			assert.ok(code.includes(message), `${file}：找不到訊息「${message}」`);
		}
		assert.match(code, /className="adm-operation-error"/u, file);
	}
});

test("解 DOM：工作階段代號卡帶複製鍵，且剪貼簿實作在治理台只有一處", async () => {
	const consoleFile =
		"src/features/delegated-operations/components/SessionAuditConsole.tsx";
	const root = parseJsx(await readFile(consoleFile, "utf8"));

	const cards = findJsx(
		root,
		(n) => n.tag === "StatCard" && n.attrs.includes('label="工作階段代號"'),
	);
	assert.equal(
		cards.length,
		1,
		`${consoleFile}：找到 ${cards.length} 張「工作階段代號」卡 —— 這一支假設只有一張`,
	);
	assert.match(
		cards[0].attrs,
		/valueAction=\{[\s\S]*CopyIconButton[\s\S]*report\.displayCode[\s\S]*\}/u,
		`「工作階段代號」卡沒有掛複製鍵（屬性為 ${JSON.stringify(cards[0].attrs)}）⇒ 這個代號只能用滑鼠圈選`,
	);

	assert.equal(
		findJsx(
			root,
			(n) => n.attrs.includes('label="工作階段 ID"') && n.tag === "StatCard",
		).length,
		0,
		"又出現一張標著「工作階段 ID」的 StatCard —— 那張卡顯示的是代號，不是數字 ID",
	);

	const owners: string[] = [];
	for (const file of [
		"src/features/delegated-operations/components/CopyIconButton.tsx",
		"src/features/delegated-operations/components/AuditDetailDialog.tsx",
		consoleFile,
	]) {
		const code = stripJsxComments(await readFile(file, "utf8"));
		if (/navigator\.clipboard/u.test(code)) owners.push(file);
	}
	assert.deepEqual(
		owners,
		["src/features/delegated-operations/components/CopyIconButton.tsx"],
		"剪貼簿呼叫散到不只一個檔 ⇒ 複製鍵被重寫了一顆，成敗回饋要各修一次",
	);
});

test("harness：flex 簡寫的關鍵字形態展開正確", async () => {
	const cases: [string, string, string, string][] = [
		["none", "0", "0", "auto"],
		["auto", "1", "1", "auto"],
		["initial", "0", "1", "auto"],
		["0 0 auto", "0", "0", "auto"],
		["1 1 0", "1", "1", "0"],
		["2 3", "2", "3", "0%"],
		["3", "3", "1", "0%"],
	];

	for (const [value, grow, shrink, basis] of cases) {
		const rules = parseCss(`.probe { flex: ${value}; }`, 1440, 0);
		const got = resolveProps(
			rules,
			{ ancestors: [], subject: new Set(["div", ".probe"]) },
			["flex-grow", "flex-shrink", "flex-basis"],
		);
		assert.equal(got["flex-grow"], grow, `flex: ${value} 的 grow`);
		assert.equal(
			got["flex-shrink"],
			shrink,
			`flex: ${value} 的 shrink —— 這個值錯了不會轉紅，會讓別的斷言假通過`,
		);
		assert.equal(got["flex-basis"], basis, `flex: ${value} 的 basis`);
	}
});

test("harness：JSX 結構掃描器的直接子層等於 CSS 子組合子", () => {
	const kidsOf = (source: string): string[] | null => {
		const hit = findJsx(parseJsx(source), (n) => hasJsxClass(n, "probe"))[0];
		return hit ? domChildren(hit).map((n) => n.tag) : null;
	};

	const cases: [string, string, string[] | null][] = [
		["直接子層", `<div className="probe"><form></form></div>`, ["form"]],
		[
			"多包一層 ⇒ form 落到孫層（這正是 P1-2 要抓的變異）",
			`<div className="probe"><div><form></form></div></div>`,
			["div"],
		],
		[
			"fragment 不產生節點，要穿透",
			`<div className="probe"><><form></form></></div>`,
			["form"],
		],
		[
			"三元的兩個分支都在同一層",
			`<div className="probe">{a ? (<><span /><b /></>) : (<form></form>)}</div>`,
			["span", "b", "form"],
		],
		[
			"自閉標籤不入棧",
			`<div className="probe"><input type="hidden" /><form></form></div>`,
			["input", "form"],
		],
		[
			"屬性裡的箭頭函式含 >",
			`<div className="probe"><button onClick={() => f(1)}></button><form></form></div>`,
			["button", "form"],
		],
		[
			"屬性裡的巢狀大括號含 >",
			`<div className="probe"><button onClick={() => { if (a>b) { f(); } }}></button><form></form></div>`,
			["button", "form"],
		],
		[
			"屬性字串含 >",
			`<div className="probe"><i title="a > b"></i><form></form></div>`,
			["i", "form"],
		],
		[
			"JSX 註解裡的標籤名不算節點",
			`<div className="probe">{/* 這個 <div> 是說明用的 */}<form></form></div>`,
			["form"],
		],
		[
			"元件標籤也算元素（它會渲染出節點，插在中間一樣會斷開選擇器）",
			`<div className="probe"><Button>x</Button><form></form></div>`,
			["Button", "form"],
		],
		[
			"className 寫成表達式時仍認得類名",
			`<div className={cx("probe")}><form></form></div>`,
			["form"],
		],
		["多類名", `<div className="probe extra"><form></form></div>`, ["form"]],
	];

	for (const [name, source, want] of cases) {
		assert.deepEqual(
			kidsOf(source),
			want,
			`${name} —— 掃描器答錯這一列，「解 DOM：…」那兩支就會假通過`,
		);
	}

	const wrapped = findJsx(
		parseJsx(`<div className="probe"><i /><span>{m.contactEmail}</span></div>`),
		(n) => hasJsxClass(n, "probe"),
	)[0];
	assert.doesNotMatch(
		wrapped.text,
		/contactEmail/u,
		"包起來時容器不該有裸文字",
	);
	assert.match(
		domChildren(wrapped).find((n) => n.tag === "span")?.text ?? "",
		/contactEmail/u,
		"包起來時 span 應該持有文字",
	);

	const bare = findJsx(
		parseJsx(`<div className="probe"><i />{m.contactEmail}</div>`),
		(n) => hasJsxClass(n, "probe"),
	)[0];
	assert.match(bare.text, /contactEmail/u, "裸文字時容器應該持有它");
});

test("可收縮欄的 class 每張表只掛一欄——掛兩欄是靜默的版面破壞", async () => {
	const tables = [
		"src/features/delegated-operations/components/MerchantDelegationAuthorizationPanel.tsx",
		"src/features/delegated-operations/components/SessionAuditConsole.tsx",
	];
	for (const file of tables) {
		const source = await readFile(file, "utf8");
		const hits = source.match(/adm-audit-col-summary/gu) ?? [];
		assert.equal(
			hits.length,
			2,
			`${file} 的 .adm-audit-col-summary 出現 ${hits.length} 次，應為 2（一個 <th> ＋ 一個 <td>）。` +
				"多了代表有第二欄也宣告 width:100%，少了代表沒有任何欄可收縮、整張表會被最長的內容撐開。",
		);
		assert.match(
			source,
			/<th[^>]*className="adm-audit-col-summary"/u,
			`${file} 的 <th> 沒有掛 .adm-audit-col-summary——只掛 <td> 時表頭與內容欄寬會各自為政`,
		);
	}
});

test("稽核表的操作者欄：識別碼不得與顯示名黏在同一行", async () => {
	const source = await readFile(
		"src/features/delegated-operations/components/MerchantDelegationAuthorizationPanel.tsx",
		"utf8",
	);
	assert.match(
		source,
		/<strong>\{entry\.actorDisplayName\}<\/strong>\s*<span>\{entry\.actorAdminId\}<\/span>/u,
		"操作者顯示名必須包在 <strong> 裡（CSS 給它 display:block），否則 adminId 會黏在同一行",
	);
});

test("摘要欄下限只宣告一次——第二份就是會漂移的第二個數字", async () => {
	const css = await readFile(
		"src/styles/pages/DelegatedOperations.css",
		"utf8",
	);
	const values = [...css.matchAll(/--adm-audit-summary-min:\s*(\d+)px;/gu)].map(
		(m) => m[1],
	);
	assert.equal(
		values.length,
		1,
		`--adm-audit-summary-min 宣告了 ${values.length} 次，應為 1（只在 .adm-audit-table-wrap）`,
	);
});

test("動作欄有 nowrap，否則它是全表唯一沒有寬度保護的欄", async () => {
	const [css, panel] = await Promise.all([
		readFile("src/styles/pages/DelegatedOperations.css", "utf8"),
		readFile(
			"src/features/delegated-operations/components/MerchantDelegationAuthorizationPanel.tsx",
			"utf8",
		),
	]);
	assert.match(
		css,
		/\.adm-audit-col-action \{[^}]*white-space: nowrap;/u,
		".adm-audit-col-action 必須有 white-space: nowrap",
	);
	const hits = panel.match(/adm-audit-col-action/gu) ?? [];
	assert.equal(
		hits.length,
		2,
		`動作欄的 class 出現 ${hits.length} 次，應為 2（一個 <th> ＋ 一個 <td>）`,
	);
});
