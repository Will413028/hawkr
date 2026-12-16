import { beforeEach, describe, expect, it, vi } from "vitest";

const cachedMocks = vi.hoisted(() => ({ getCachedStore: vi.fn() }));

vi.mock("@/lib/api/cached", () => ({
	getCachedStore: cachedMocks.getCachedStore,
	getCachedSellerReviews: vi.fn(),
	getCachedSellerReviewStats: vi.fn(),
	CACHE_TTL: {
		COMMERCE_LIVE: 300,
		SELLER_PROFILE: 1800,
		DISCOVERY: 900,
		REVIEWS: 900,
		TAXONOMY: 21600,
	},
}));

const STORE_ID = "7487768729113814280";
const STORE_CODE = "2662192214";

const tabs = [
	{
		name: "reviews",
		tail: "/reviews",
		load: () =>
			import("@/features/sellers/reviews/SellerReviewsPage").then(
				(m) => m.generateMetadata,
			),
	},
	{
		name: "posts",
		tail: "/posts",
		load: () =>
			import("@/features/sellers/posts/SellerPostsPage").then(
				(m) => m.generateMetadata,
			),
	},
	{
		name: "messages",
		tail: "/messages",
		load: () =>
			import("@/features/sellers/messages/SellerMessagesPage").then(
				(m) => m.generateMetadata,
			),
	},
	{
		name: "storefront index",
		tail: "",
		load: () =>
			import("@/features/sellers/storefront/metadata").then(
				(m) => m.generateMetadata,
			),
	},
];

beforeEach(() => {
	cachedMocks.getCachedStore.mockReset();
});

const IMPORT_BUDGET_MS = 30_000;

describe.each(tabs)("$name metadata", ({ tail, load }) => {
	it("canonicalizes on the store_code even when entered by store_id", {
		timeout: IMPORT_BUDGET_MS,
	}, async () => {
		cachedMocks.getCachedStore.mockResolvedValue({
			name: "測試",
			storeCode: STORE_CODE,
			rating: 5,
		});
		const generateMetadata = await load();
		const metadata = await generateMetadata({
			params: Promise.resolve({ locale: "zh-TW", id: STORE_ID }),
		});

		expect(metadata.alternates?.canonical).toBe(
			`https://web-dev.example.com/sellers/${STORE_CODE}${tail}`,
		);
		expect(metadata.openGraph?.url).toBe(
			`https://web-dev.example.com/sellers/${STORE_CODE}${tail}`,
		);
	});

	it("falls back to the requested id when the seller has no store_code", {
		timeout: IMPORT_BUDGET_MS,
	}, async () => {
		cachedMocks.getCachedStore.mockResolvedValue({
			name: "測試",
			rating: 5,
		});
		const generateMetadata = await load();
		const metadata = await generateMetadata({
			params: Promise.resolve({ locale: "zh-TW", id: STORE_ID }),
		});

		expect(metadata.alternates?.canonical).toBe(
			`https://web-dev.example.com/sellers/${STORE_ID}${tail}`,
		);
	});

	it("does not honour the retired store_code spelling", {
		timeout: IMPORT_BUDGET_MS,
	}, async () => {
		cachedMocks.getCachedStore.mockResolvedValue({
			name: "測試",
			store_code: STORE_CODE,
			rating: 5,
		});
		const generateMetadata = await load();
		const metadata = await generateMetadata({
			params: Promise.resolve({ locale: "zh-TW", id: STORE_ID }),
		});

		expect(metadata.alternates?.canonical).toBe(
			`https://web-dev.example.com/sellers/${STORE_ID}${tail}`,
		);
	});
});

describe.each(tabs)("$name metadata in the en locale", ({ tail, load }) => {
	it("is canonical on the /en URL of the same store_code tab", {
		timeout: IMPORT_BUDGET_MS,
	}, async () => {
		cachedMocks.getCachedStore.mockResolvedValue({
			name: "測試",
			storeCode: STORE_CODE,
			rating: 5,
		});
		const generateMetadata = await load();
		const metadata = await generateMetadata({
			params: Promise.resolve({ locale: "en", id: STORE_ID }),
		});
		const canonical = String(metadata.alternates?.canonical);
		expect(new URL(canonical).pathname).toBe(
			`/en/sellers/${STORE_CODE}${tail}`,
		);
		expect(metadata.openGraph?.url).toBe(canonical);
	});
});
