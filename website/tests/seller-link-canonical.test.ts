import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	FavoriteSchema,
	FollowSchema,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import {
	CartLineSchema,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import {
	StoreCardSchema,
	StoreCardStatus,
} from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import ts from "typescript-compiler-api";
import { mapProduct } from "../lib/market/listFilters";
import { sellerCanonicalUrl, sellerPath, sellerUrl } from "../lib/seo/urls";

function canonicalOnly(storeCode: string | undefined): string {
	return sellerPath(storeCode);
}

const STORE_ID = "2636840881";
const STORE_CODE = "2649605557";
function source(relativePath: string): string {
	return readFileSync(new URL(`../${relativePath}`, import.meta.url), "utf8");
}

const CANONICAL_LINK_SOURCES = [
	"features/product/components/ProductSellerIntro.tsx",
	"features/market/components/MarketProductCard.tsx",
	"features/feed/components/StoryRail.tsx",
	"lib/discovery/home-blocks.ts",
	"features/home/components/HomeStageFeedCard.tsx",
	"features/feed/components/PostDetailViewer.tsx",
];

const STORY_ITEM_DEFINITION = "features/feed/components/StoryRail.tsx";

const STORY_PRODUCERS_WITHOUT_SEGMENT: Record<string, string> = {};

function discoverStoryItemProducers(): string[] {
	const roots = ["features", "app", "components"];
	const found: string[] = [];
	for (const root of roots) {
		let entries: string[];
		try {
			entries = readdirSync(new URL(`../${root}`, import.meta.url), {
				recursive: true,
			}) as string[];
		} catch {
			continue;
		}
		for (const entry of entries) {
			const relative = `${root}/${entry.split("\\").join("/")}`;
			if (!/\.tsx?$/.test(relative)) continue;
			if (relative === STORY_ITEM_DEFINITION) continue;
			let code: string;
			try {
				code = source(relative);
			} catch {
				continue;
			}
			if (code.includes("StoryItem") && /^\s*avatar:/m.test(code)) {
				found.push(relative);
			}
		}
	}
	return found.sort();
}

test("seller links on store_code-bearing surfaces are built through sellerPath()", () => {
	for (const path of CANONICAL_LINK_SOURCES) {
		const code = source(path);
		assert.match(
			code,
			/import \{ sellerPath \} from "@\/lib\/seo\/urls";/,
			`${path} must build its seller href through sellerPath()`,
		);
		assert.doesNotMatch(
			code,
			/`\/sellers\/\$\{/,
			`${path} must not interpolate a raw /sellers/{id} href`,
		);
	}
});

const CARD_REFERENCE_SOURCES = [
	"features/cart/components/SellerGroupCard.tsx",
	"features/account/screens/favorites/FavoritesClient.tsx",
	"features/messages/components/ChatContextPanel.tsx",
	"features/account/screens/orders/OrderDetailClient.tsx",
	"features/account/screens/orders/OrderQuickActionDrawer.tsx",
	"features/account/screens/coupons/CouponsClient.tsx",
	"features/account/screens/messages/ThreadClient.tsx",
	"features/account/screens/recent/RecentClient.tsx",
	"features/account/screens/wallet/WalletClient.tsx",
	"features/account/screens/overview/AccountOverviewClient.tsx",
];

test("reference entries take their store link from the store card, not the snapshot code", () => {
	for (const path of CARD_REFERENCE_SOURCES) {
		const code = source(path);
		assert.match(
			code,
			/useStoreCardViews|storeCardView\(/,
			`${path} must resolve its store link through the BatchGetStores card`,
		);
		assert.doesNotMatch(
			code,
			/sellerPath\(/,
			`${path} must not build a seller href from the snapshot's store code`,
		);
	}
});

test("sellerPath is built from the store_code alone and is empty without one", async () => {
	const { sellerPath } = await import("../lib/seo/urls");
	assert.equal(sellerPath(STORE_CODE), `/sellers/${STORE_CODE}`);
	assert.equal(sellerPath(2636840881), `/sellers/${STORE_ID}`);
	assert.equal(sellerPath(undefined), "");
	assert.equal(sellerPath(""), "");
	assert.equal(sellerPath(" "), "");
	assert.equal(sellerPath(null), "");
});

test("product list mapping carries the seller store_code to the card", () => {
	const item = mapProduct(
		{
			id: "p1",
			name: "Product",
			storeId: STORE_ID,
			seller: { name: "Store", storeId: STORE_ID, storeCode: STORE_CODE },
		},
		0,
	);
	assert.equal(item.sellerId, STORE_ID);
	assert.equal(item.sellerStoreCode, STORE_CODE);

	const codeless = mapProduct(
		{ id: "p2", name: "Product", storeId: STORE_ID, seller: {} },
		1,
	);
	assert.equal(codeless.sellerStoreCode, undefined);
});

test("cart store cards carry the canonical store_code used for the seller link", () => {
	const group = create(CartStoreGroupSchema, {
		store: create(StoreCardSchema, {
			id: STORE_ID,
			storeCode: STORE_CODE,
			name: "Store",
			status: StoreCardStatus.OPEN,
		}),
		lines: [
			create(CartLineSchema, {
				skuId: "sku-1",
				title: "Product",
				quantity: 1,
				availableQuantity: 1,
				maxQuantity: 1,
				maxQuantityMessage: {
					locale: "zh-TW",
					message: "這個商品規格目前只剩 1 件",
				},
			}),
		],
	});
	assert.equal(group.store?.id, STORE_ID);
	assert.equal(group.store?.storeCode, STORE_CODE);
});

test("home recommended-seller cards link the canonical store_code", async () => {
	const { toHomeMerchantItem } = await import("../lib/discovery/home-blocks");
	const coded = toHomeMerchantItem({
		id: STORE_ID,
		storeCode: STORE_CODE,
		name: "有短碼",
		logoUrl: "",
		coverUrl: "",
		regionCode: "",
		administrativeArea: "",
		locality: "",
	});

	assert.equal(coded.href, `/sellers/${STORE_CODE}`);
	assert.notEqual(coded.href, `/sellers/${STORE_ID}`);
});

test("home ListHomeBlocks seller metadata has no client seller payload", async () => {
	const [{ buildHomeBlocks }, { HomeBlockKind }] = await Promise.all([
		import("../lib/discovery/home-blocks"),
		import("@hawkr/api/gen/hawkr/discovery/v1alpha1/discovery_pb"),
	]);
	const blocks = buildHomeBlocks([
		{
			position: 4,
			kind: HomeBlockKind.RECOMMENDED_SELLERS,
			title: "推薦商家",
			intro: "",
			products: [],
			nextPageToken: "",
		},
	]);

	assert.equal(blocks[0]?.kind, "RECOMMENDED_SELLERS");
	assert.equal(Object.hasOwn(blocks[0] ?? {}, "sellers"), false);
});

test("every StoryRail producer carries the seller store_code", () => {
	const producers = discoverStoryItemProducers();
	assert.ok(
		producers.length >= 2,
		`expected to discover the known StoryItem producers, got ${producers.length}: ${producers.join(", ")}`,
	);

	for (const path of producers) {
		if (path in STORY_PRODUCERS_WITHOUT_SEGMENT) continue;
		const code = source(path);
		assert.match(
			code,
			/storeCode:/,
			`${path} builds a StoryItem without a storeCode, so its rail links the store_id and eats a 308 per tap. Carry the segment, or add it to STORY_PRODUCERS_WITHOUT_SEGMENT with a reason.`,
		);
		assert.doesNotMatch(
			code,
			/\bstore_code\b/,
			`${path} 還在讀 snake_case store_code —— backend#2235 之後那個欄名不存在，值恆為 undefined，該 rail 會靜默退回 storeId 並每點一次吃一個 308`,
		);
	}

	for (const excused of Object.keys(STORY_PRODUCERS_WITHOUT_SEGMENT)) {
		assert.ok(
			producers.includes(excused),
			`${excused} is excused from carrying store_code but is no longer a StoryItem producer — drop the entry`,
		);
	}
});

test("the posts pipeline carries store_code from the wire onto the feed rail", async () => {
	const { postToListItem } = await import("../lib/posts/repo");
	const { create } = await import("@bufbuild/protobuf");
	const { PostSchema } = await import(
		"@hawkr/api/gen/hawkr/social/v1alpha1/social_pb"
	);
	const item = postToListItem(
		create(PostSchema, {
			id: "post-1",
			store: { id: STORE_ID, storeCode: STORE_CODE, name: "Store" },
		}),
	);
	assert.equal(item.sellerId, STORE_ID);
	assert.equal(item.storeCode, STORE_CODE);

	const feed = source("features/feed/FeedPage.tsx");
	assert.match(feed, /storeCode: p\.storeCode \|\| undefined/);
});

test("the market 推薦商家 rail is built from the recommended stores' store_code", () => {
	const code = source("features/market/products/MarketProductsListPage.tsx");
	assert.match(code, /recommendedStoriesFromStores\(/);
});

test("followed-seller rows keep store_code alongside the seller_id the API keys on", () => {
	const row = create(FollowSchema, {
		store: { id: STORE_ID, storeCode: STORE_CODE, name: "Store" },
	});
	assert.equal(row.store?.id, STORE_ID);
	assert.equal(row.store?.storeCode, STORE_CODE);
});

test("favorite rows carry the seller store_code the wire now sends", async () => {
	const row = create(FavoriteSchema, {
		product: {
			id: "p1",
			store: { id: STORE_ID, name: "Store", storeCode: STORE_CODE },
		},
	});
	assert.equal(row.product?.store?.id, STORE_ID);
	assert.equal(row.product?.store?.storeCode, STORE_CODE);

	const degraded = create(FavoriteSchema, { product: { id: "p2" } });
	assert.equal(degraded.product?.store, undefined);
});

test("member cards carry the seller store_code the wire now sends", async () => {
	const { normalizeMemberCard } = await import("../lib/member-cards/repo");
	const card = normalizeMemberCard({
		sellerId: STORE_ID,
		sellerName: "Store",
		storeCode: STORE_CODE,
		totalSpending: "1420",
	});
	assert.equal(card.sellerId, STORE_ID);
	assert.equal(card.storeCode, STORE_CODE);

	const degraded = normalizeMemberCard({
		sellerId: STORE_ID,
		totalSpending: "1420",
	});
	assert.equal(degraded.storeCode, "");
	assert.equal(degraded.sellerId, STORE_ID);
});

test("order rows carry the seller store_code and link only the canonical segment", async () => {
	const { normalizeOrder } = await import("../lib/orders/repo");
	const row = normalizeOrder({
		orderNo: "O1",
		storeId: STORE_ID,
		storeCode: STORE_CODE,
		sellerName: "Store",
	});
	assert.equal(row.storeId, STORE_ID);
	assert.equal(row.storeCode, STORE_CODE);
	assert.equal(canonicalOnly(row.storeCode), `/sellers/${STORE_CODE}`);

	const degraded = normalizeOrder({ orderNo: "O2", storeId: STORE_ID });
	assert.equal(degraded.storeCode, undefined);
	assert.equal(canonicalOnly(degraded.storeCode), "");
});

test("conversation rows carry the seller store_code the wire sends", async () => {
	const { conversationFromProto } = await import("../lib/chat/map");
	const { create } = await import("@bufbuild/protobuf");
	const { ConversationSchema } = await import(
		"@hawkr/api/gen/hawkr/chat/v1alpha1/chat_pb"
	);
	const row = conversationFromProto(
		create(ConversationSchema, {
			id: "c1",
			store: { id: STORE_ID, name: "Store", storeCode: STORE_CODE },
		}),
		"buyer",
	);
	assert.equal(row.targetUserId, STORE_ID);
	assert.equal(row.storeCode, STORE_CODE);

	const buyerPeer = conversationFromProto(
		create(ConversationSchema, {
			id: "c2",
			buyer: { id: "2623900520", name: "買家" },
		}),
		"store",
	);
	assert.equal(buyerPeer.storeCode, undefined);
	assert.equal(canonicalOnly(buyerPeer.storeCode), "");
});

test("sellerCanonicalUrl reads the payload's storeCode, not the request's id", () => {
	assert.equal(
		sellerCanonicalUrl({ storeCode: STORE_CODE }, STORE_ID),
		sellerUrl(STORE_CODE),
	);
	assert.notEqual(
		sellerCanonicalUrl({ storeCode: STORE_CODE }, STORE_ID),
		sellerUrl(STORE_ID),
	);
	assert.equal(
		sellerCanonicalUrl({ storeCode: STORE_CODE }, STORE_ID, "/reviews"),
		sellerUrl(STORE_CODE, "/reviews"),
	);
	assert.equal(
		sellerCanonicalUrl({ storeCode: Number(STORE_CODE) }, STORE_ID),
		sellerUrl(STORE_CODE),
	);
});

test("the retired store_code spelling is not honoured as a fallback", () => {
	const retiredOnly = { store_code: STORE_CODE } as unknown as {
		storeCode?: unknown;
	};
	assert.equal(sellerCanonicalUrl(retiredOnly, STORE_ID), sellerUrl(STORE_ID));

	assert.equal(sellerCanonicalUrl(null, STORE_ID), sellerUrl(STORE_ID));
	assert.equal(sellerCanonicalUrl(undefined, STORE_ID), sellerUrl(STORE_ID));
	assert.equal(sellerCanonicalUrl({}, STORE_ID), sellerUrl(STORE_ID));
	assert.equal(
		sellerCanonicalUrl({ storeCode: "  " }, STORE_ID),
		sellerUrl(STORE_ID),
	);
});

const SELLER_CANONICAL_ROUTES = [
	"features/sellers/storefront/metadata.ts",
	"features/sellers/posts/SellerPostsPage.tsx",
	"features/sellers/reviews/SellerReviewsPage.tsx",
	"features/sellers/messages/SellerMessagesPage.tsx",
];

test("the storefront route delegates metadata to its feature owner", () => {
	const route = source(
		"app/[locale]/(public)/sellers/[id]/(storefront)/page.tsx",
	);
	assert.match(
		route,
		/export \{ generateMetadata \} from "@\/features\/sellers\/storefront\/metadata"/,
	);
	assert.doesNotMatch(route, /function generateMetadata/);
});

test("every seller route derives its canonical through sellerCanonicalUrl", () => {
	for (const path of SELLER_CANONICAL_ROUTES) {
		const code = source(path);
		assert.match(
			code,
			/sellerCanonicalUrl\(/,
			`${path} must build its canonical through sellerCanonicalUrl() so the field is read in one place`,
		);
		assert.doesNotMatch(
			code,
			/sellerUrl\([^)]*\|\|/,
			`${path} must not re-derive the canonical segment inline — that is the shape that silently fell back to the request id`,
		);
	}
});

const RETIRED_WIRE_NAMES: Record<string, Record<string, string>> = {
	store_code: {},
	overall_certification_status: {},
	staged_token: {},
	appeal_reason: {},
	appeal_evidence_asset_ids: {},
};

function findRetiredNameReads(
	name: string,
): Array<{ file: string; line: number }> {
	const roots = ["app", "components", "features", "lib"];
	const hits: Array<{ file: string; line: number }> = [];
	for (const root of roots) {
		let entries: string[];
		try {
			entries = readdirSync(new URL(`../${root}`, import.meta.url), {
				recursive: true,
			}) as string[];
		} catch {
			continue;
		}
		for (const entry of entries) {
			const relative = `${root}/${entry.split("\\").join("/")}`;
			if (!/\.tsx?$/.test(relative)) continue;
			if (/\.(test|spec)\.tsx?$/.test(relative)) continue;
			if (/\.unit\.test\.tsx?$/.test(relative)) continue;
			let code: string;
			try {
				code = source(relative);
			} catch {
				continue;
			}
			if (!code.includes(name)) continue;
			const sf = ts.createSourceFile(
				relative,
				code,
				ts.ScriptTarget.Latest,
				true,
				relative.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
			);
			const visit = (node: ts.Node): void => {
				if (
					(ts.isIdentifier(node) || ts.isStringLiteral(node)) &&
					node.text === name
				) {
					hits.push({
						file: relative,
						line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1,
					});
				}
				node.forEachChild(visit);
			};
			visit(sf);
		}
	}
	return hits;
}

test("no shipped source reads a wire name backend#2235 retired", () => {
	const canary = findRetiredNameReads("storeCode");
	assert.ok(
		canary.length > 0,
		"the AST scan found no storeCode anywhere — it stopped reaching source, so every empty result below is meaningless",
	);

	for (const [name, allowed] of Object.entries(RETIRED_WIRE_NAMES)) {
		const offenders = findRetiredNameReads(name).filter(
			(h) => !(h.file in allowed),
		);
		assert.deepEqual(
			offenders,
			[],
			`\`${name}\` is not a name the wire sends any more (backend#2235). These read or write it, so the value is always undefined and the surface silently falls back:\n${offenders
				.map((h) => `  ${h.file}:${h.line}`)
				.join("\n")}`,
		);

		for (const file of Object.keys(allowed)) {
			assert.ok(
				canary.some((h) => h.file === file) ||
					findRetiredNameReads(name).some((h) => h.file === file),
				`${file} is allowed to name \`${name}\` but no longer does — drop the entry`,
			);
		}
	}
});
