import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import DelegatedAreaUnauthorized from "../features/delegated-operations/components/DelegatedAreaUnauthorized";
import DelegatedCapabilityGate, {
	DelegatedCapabilityGateView,
} from "../features/delegated-operations/components/DelegatedCapabilityGate";
import { DelegatedSessionContext } from "../features/delegated-operations/state/DelegatedSessionContext";
import { withAppRouter } from "./mocks/app-router";

const ROOT = fileURLToPath(new URL("..", import.meta.url));

function source(path: string): string {
	return readFileSync(join(ROOT, path), "utf8");
}

test("授權空狀態的標題只在 DelegatedAreaUnauthorized 裡渲染一次", () => {
	const marker = ">不在本次代行授權範圍<";
	const offenders: string[] = [];
	for (const dir of ["app", "components", "features", "lib"]) {
		for (const file of walk(join(ROOT, dir), ROOT)) {
			if (
				file ===
				"features/delegated-operations/components/DelegatedAreaUnauthorized.tsx"
			)
				continue;
			if (readFileSync(join(ROOT, file), "utf8").includes(marker)) {
				offenders.push(file);
			}
		}
	}
	assert.deepEqual(
		offenders,
		[],
		"第二份手抄的授權空狀態＝第二套會各自演化的標準（P1-1／P1-2 的根因）",
	);
});

test("三面具名路由都在渲染賣家中心元件之前過 capability 閘門", () => {
	const faces: [string, string, string, string][] = [
		["posts", "posts", "read", "SellerPostsClient"],
		["posts/new", "posts", "write", "PostComposeClient"],
		["posts/[postId]/edit", "posts", "write", "PostEditClient"],
		["storefront", "storefront", "read", "SellerProfileClient"],
	];
	for (const [face, area, level, client] of faces) {
		const file = source(`app/(delegated)/adm/[sessionId]/${face}/page.tsx`);
		assert.match(file, /<DelegatedCapabilityGate\b/u, face);
		assert.match(file, new RegExp(`area="${area}"\\s+level="${level}"`), face);
		assert.ok(
			file.indexOf("<DelegatedCapabilityGate") < file.indexOf(`<${client} `),
			`${face}：賣家中心元件必須在閘門之內`,
		);
	}
});

test("未開放區域沿用共用的授權空狀態，上架新商品頁由路由閘門接到同一個空狀態", () => {
	for (const file of ["app/(delegated)/adm/[sessionId]/[...area]/page.tsx"]) {
		assert.match(source(file), /<DelegatedAreaUnauthorized\b/u, file);
	}
	assert.match(
		source("app/(delegated)/adm/[sessionId]/products/new/page.tsx"),
		/<DelegatedCapabilityGate\b[^>]*area="products"\s+level="write"/u,
	);
});

test("閘門 deny 時不渲染 children，grant 時不渲染空狀態", () => {
	const child = React.createElement("p", null, "共 11 則動態");

	const denied = renderToStaticMarkup(
		React.createElement(
			DelegatedCapabilityGateView,
			{ granted: false, reason: "本次工作階段沒有核發動態讀取權限。" },
			child,
		),
	);
	assert.ok(denied.includes("不在本次代行授權範圍"), denied);
	assert.ok(
		!denied.includes("共 11 則動態"),
		"deny 卻仍渲染 children ⇒ 畫面會替目標店家作證",
	);

	const granted = renderToStaticMarkup(
		React.createElement(
			DelegatedCapabilityGateView,
			{ granted: true, reason: "本次工作階段沒有核發動態讀取權限。" },
			child,
		),
	);
	assert.ok(granted.includes("共 11 則動態"), granted);
	assert.ok(
		!granted.includes("不在本次代行授權範圍"),
		"grant 卻仍渲染空狀態 ⇒ 閘門把有權限的人也擋掉了",
	);
});

test("閘門把 capability 真的接到工作階段（不是恆真）", () => {
	const child = React.createElement("p", null, "共 11 則動態");
	const render = (capabilities: Capability[]) =>
		renderToStaticMarkup(
			withAppRouter(
				React.createElement(
					DelegatedSessionContext.Provider,
					{ value: sessionStub(capabilities) },
					React.createElement(
						DelegatedCapabilityGate,
						{
							area: "posts",
							level: "read",
							reason: "本次工作階段沒有核發動態讀取權限。",
							backSegment: "posts",
							backLabel: "返回動態管理",
						},
						child,
					),
				),
			),
		);

	const granted = render([Capability.POSTS_READ, Capability.ORDERS_READ]);
	assert.ok(granted.includes("共 11 則動態"), granted);
	assert.ok(!granted.includes("不在本次代行授權範圍"), granted);

	const denied = render([Capability.ORDERS_READ]);
	assert.ok(
		!denied.includes("共 11 則動態"),
		"閘門沒有真的看 capability ⇒ 等於沒有閘門",
	);
	assert.ok(denied.includes("不在本次代行授權範圍"), denied);
	assert.ok(
		denied.includes("/adm/0196a2b0-0000-7000-8000-000000000001/posts"),
		denied,
	);

	const otherCapability = renderToStaticMarkup(
		withAppRouter(
			React.createElement(
				DelegatedSessionContext.Provider,
				{ value: sessionStub([Capability.POSTS_READ]) },
				React.createElement(
					DelegatedCapabilityGate,
					{
						area: "posts",
						level: "write",
						reason: "沒有核發動態編輯權限。",
					},
					child,
				),
			),
		),
	);
	assert.ok(!otherCapability.includes("共 11 則動態"), otherCapability);
});

test("授權空狀態畫的是授權語意，不是空資料、也不是技術故障", () => {
	const html = renderToStaticMarkup(
		withAppRouter(
			React.createElement(DelegatedAreaUnauthorized, {
				reason:
					"本次工作階段沒有核發店面讀取權限，因此看不到這家店的商店設定。",
				backHref: "/adm/0196a2b0-0000-7000-8000-000000000001/posts",
				backLabel: "返回動態管理",
			}),
		),
	);
	assert.ok(html.includes("不在本次代行授權範圍"), html);
	assert.ok(html.includes("沒有核發"), html);
	assert.ok(
		html.includes("/adm/0196a2b0-0000-7000-8000-000000000001/posts"),
		html,
	);
	for (const lie of ["無法載入", "載入失敗", "尚未建立", "還沒有"]) {
		assert.ok(!html.includes(lie), `授權文案不得混入故障／空資料語氣：${lie}`);
	}
});

test("貼文預覽的作者名退到工作階段的店名，不退到 storeId", () => {
	const compose = source("features/seller-center/posts/PostComposeClient.tsx");
	assert.match(
		compose,
		/seller\?\.store\?\.storeName \|\| scope\.ownerStoreName/u,
		"缺 storefront.read 時要退到工作階段 target 的店名",
	);
	assert.doesNotMatch(
		compose,
		/sellerName \|\| scope\.ownerStoreId/u,
		"作者名退到 storeId ⇒ 畫面上是一串 19 位數字",
	);
});

test("結束摘要標「成功操作」並寫明口徑，不得再宣稱「總操作數」", () => {
	const dialog = source(
		"features/delegated-operations/components/OperationEndDialog.tsx",
	);
	const labels = [...dialog.matchAll(/label="([^"]+)"/gu)].map((m) => m[1]);
	assert.ok(labels.includes("成功操作"), labels.join("／"));
	assert.ok(
		!labels.includes("總操作數"),
		"operationCount 只數成功，標成「總操作數」就是對操作者說謊",
	);
	assert.match(dialog, /只含已成功/u, "口徑要寫在畫面上，不是只寫在註解裡");
});

function sessionStub(capabilities: Capability[]) {
	return {
		sessionId: "0196a2b0-0000-7000-8000-000000000001",
		summary: {
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
			displayCode: "OPS-ABCDEFGHIJKLM",
			target: {
				storeId: "2685914682",
				sellerAccountId: "2685914682",
				storeName: "梨山盛花園",
			},
			actor: { adminId: "1", displayName: "alexis" },
			reason: { code: "SUPPORT" },
			caseReference: null,
			capabilities,
			issuedAt: "2026-08-16T04:00:00.000Z",
			expiresAt: "2026-08-16T04:30:00.000Z",
			status: "active" as const,
			revision: 0,
		},
		state: "active" as const,
		loading: false,
		now: Date.parse("2026-08-16T04:10:00.000Z"),
		capabilities,
		hasCapability: (capability: Capability) =>
			capabilities.includes(capability),
		writesAllowed: true,
		ending: false,
		endError: null,
		endSession: () => undefined,
		returnUrl: "https://adm.example/admin/merchants/2685914682",
		auditUrl:
			"https://adm.example/admin/delegated-operations/0196a2b0-0000-7000-8000-000000000001",
		admOrigin: "https://adm.example",
	};
}

function walk(dir: string, root: string): string[] {
	const out: string[] = [];
	let entries: string[];
	try {
		entries = readdirSync(dir);
	} catch {
		return out;
	}
	for (const entry of entries) {
		if (entry === "node_modules" || entry.startsWith(".")) continue;
		const full = join(dir, entry);
		if (statSync(full).isDirectory()) out.push(...walk(full, root));
		else if (/\.tsx?$/.test(entry)) out.push(relative(root, full));
	}
	return out;
}
