import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { DELEGATED_AREA_CAPABILITY } from "../features/delegated-operations/nav-policy";

const ROOT = fileURLToPath(new URL("..", import.meta.url));
const WORKSPACE = "app/(delegated)/adm/[storeId]";

function source(path: string): string {
	return readFileSync(join(ROOT, path), "utf8");
}

type Coverage =
	| { kind: "page"; capability: string; client: string }
	| { kind: "component"; capability: string; files: string[] }
	| { kind: "postHoc"; capability: string; file: string; marker: string }
	| { kind: "exempt"; why: string; proof: [string, RegExp][] };

const ORDERS_GATE = [
	"features/delegated-operations/orders/useDelegatedOrders.ts",
];

const COVERAGE: Record<string, Coverage> = {
	"[...area]": {
		kind: "exempt",
		why: "catch-all 本身就是「本期未開放」的空狀態頁",
		proof: [
			[
				"app/(delegated)/adm/[storeId]/[...area]/page.tsx",
				/<DelegatedAreaUnauthorized\b/u,
			],
		],
	},

	dashboard: {
		kind: "exempt",
		why: "彙總畫面，逐區塊各自判 capability，且三項全缺時有整頁分支",
		proof: [
			[
				"features/delegated-operations/dashboard/DelegatedDashboardPage.tsx",
				/hasCapability\("orders\.read"\)/u,
			],
			[
				"features/delegated-operations/dashboard/DelegatedDashboardPage.tsx",
				/hasCapability\("products\.read"\)/u,
			],
			[
				"features/delegated-operations/dashboard/DelegatedDashboardPage.tsx",
				/hasCapability\("posts\.read"\)/u,
			],
			[
				"features/delegated-operations/dashboard/DelegatedDashboardPage.tsx",
				/本次代行沒有可彙總的資料/u,
			],
		],
	},

	orders: {
		kind: "component",
		capability: "orders.read",
		files: [
			"features/delegated-operations/orders/DelegatedOrdersPage.tsx",
			...ORDERS_GATE,
		],
	},
	"orders/[orderNo]": {
		kind: "component",
		capability: "orders.read",
		files: [
			"features/delegated-operations/orders/DelegatedOrderDetailRoute.tsx",
			...ORDERS_GATE,
		],
	},

	posts: {
		kind: "page",
		capability: "posts.read",
		client: "SellerPostsClient",
	},
	"posts/new": {
		kind: "page",
		capability: "posts.write",
		client: "PostComposeClient",
	},

	products: {
		kind: "page",
		capability: "products.read",
		client: "ProductsPage",
	},
	"products/new": {
		kind: "component",
		capability: "products.write",
		files: [
			"features/delegated-operations/products/DelegatedProductCreatePage.tsx",
		],
	},
	"products/[productId]/preview": {
		kind: "component",
		capability: "products.read",
		files: [
			"features/delegated-operations/products/DelegatedProductPreviewPage.tsx",
		],
	},

	"products/[productId]/edit": {
		kind: "postHoc",
		capability: "products.read",
		file: "features/delegated-operations/products/DelegatedProductEditPage.tsx",
		marker: 'loadFailure === "denied"',
	},

	storefront: {
		kind: "page",
		capability: "storefront.read",
		client: "SellerProfileClient",
	},
};

const POST_HOC_ROUTES = ["products/[productId]/edit"];

function discoverRoutes(): string[] {
	const root = join(ROOT, WORKSPACE);
	const out: string[] = [];
	const walk = (dir: string) => {
		for (const entry of readdirSync(dir)) {
			const full = join(dir, entry);
			if (statSync(full).isDirectory()) walk(full);
			else if (entry === "page.tsx") {
				const key = relative(root, dir).split(sep).join("/");
				out.push(key === "" ? "." : key);
			}
		}
	};
	walk(root);
	return out.sort();
}

test("代行工作區的每一條路由都在本表交代過缺 capability 的分支", () => {
	const discovered = discoverRoutes();
	assert.ok(
		discovered.length >= 11,
		`只掃到 ${discovered.length} 條路由 —— 目錄搬家或掃描器壞了，要同步改這支測試而不是刪掉它`,
	);
	assert.deepEqual(
		discovered,
		Object.keys(COVERAGE).sort(),
		"代行路由與本表對不起來：新路由要選一種歸屬，刪掉的路由要從表裡移除",
	);
});

test("路由層閘門：capability 對得上，且真的包住賣家中心元件", () => {
	const faces = Object.entries(COVERAGE).filter(
		(entry): entry is [string, Extract<Coverage, { kind: "page" }>] =>
			entry[1].kind === "page",
	);
	assert.ok(faces.length > 0, "一條 page 層閘門都沒有 ⇒ 篩選條件寫錯了");
	for (const [route, spec] of faces) {
		const file = source(`${WORKSPACE}/${route}/page.tsx`);
		assert.match(file, /<DelegatedCapabilityGate\b/u, route);
		assert.match(file, new RegExp(`capability="${spec.capability}"`), route);
		assert.ok(
			file.indexOf("<DelegatedCapabilityGate") <
				file.indexOf(`<${spec.client} `),
			`${route}：賣家中心元件必須在閘門之內`,
		);
	}
});

test("元件層閘門：路由確實接到那支元件，而元件在發請求前就判 capability", () => {
	const faces = Object.entries(COVERAGE).filter(
		(entry): entry is [string, Extract<Coverage, { kind: "component" }>] =>
			entry[1].kind === "component",
	);
	assert.ok(faces.length > 0, "一條元件層閘門都沒有 ⇒ 篩選條件寫錯了");
	for (const [route, spec] of faces) {
		const page = source(`${WORKSPACE}/${route}/page.tsx`);
		const owner = spec.files[0].replace(/\.tsx?$/, "");
		assert.ok(
			page.includes(owner.replace(/^features\//, "@/features/")),
			`${route}：路由沒有接到 ${owner}，這張表指錯了對象`,
		);
		const bundle = spec.files.map(source).join("\n");
		assert.match(
			bundle,
			new RegExp(`hasCapability\\("${spec.capability.replace(".", "\\.")}"\\)`),
			`${route}：找不到 ${spec.capability} 的判斷 ⇒ 這一面沒有人在擋`,
		);
		assert.match(
			bundle,
			/<DelegatedAreaUnauthorized\b/u,
			`${route}：判了 capability 卻沒有落到共用的授權空狀態`,
		);
	}
});

test("先送請求才擋的路由是凍結名冊，只能減不能加", () => {
	const actual = Object.entries(COVERAGE)
		.filter(([, spec]) => spec.kind === "postHoc")
		.map(([route]) => route)
		.sort();
	assert.deepEqual(
		actual,
		[...POST_HOC_ROUTES].sort(),
		"又多了一條「先送必然被拒的請求、再把拒絕畫成空狀態」的路由",
	);
	for (const [route, spec] of Object.entries(COVERAGE)) {
		if (spec.kind !== "postHoc") continue;
		const file = source(spec.file);
		assert.ok(
			file.includes(spec.marker),
			`${route}：連事後補救的分支都不見了 ⇒ 這一面現在什麼都沒有在擋`,
		);
		assert.match(file, /<DelegatedAreaUnauthorized\b/u, route);
	}
});

test("免閘門的路由，每一項的理由都仍然成立", () => {
	const exempt = Object.entries(COVERAGE).filter(
		(entry): entry is [string, Extract<Coverage, { kind: "exempt" }>] =>
			entry[1].kind === "exempt",
	);
	assert.ok(exempt.length > 0, "一條白名單都沒有 ⇒ 篩選條件寫錯了");
	for (const [route, spec] of exempt) {
		assert.ok(spec.why.length > 0, `${route}：白名單必須寫理由`);
		assert.ok(spec.proof.length > 0, `${route}：理由必須有機械可驗的證據`);
		for (const [file, pattern] of spec.proof) {
			assert.match(source(file), pattern, `${route}：${spec.why} —— 已不成立`);
		}
	}
	assert.equal(
		DELEGATED_AREA_CAPABILITY["/seller-center/dashboard"],
		null,
		"總覽改由單一 capability 決定了 ⇒ 白名單失效，要改掛閘門",
	);
});
