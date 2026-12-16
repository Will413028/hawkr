export interface FixtureStore {
	id: string;
	storeCode: string;
	name: string;
}

export const BLOCKED_STORE: FixtureStore = {
	id: "7001",
	storeCode: "2611000001",
	name: "店 7001",
};
export const OTHER_STORE: FixtureStore = {
	id: "7002",
	storeCode: "2611000002",
	name: "店 7002",
};
export const FIXTURE_STORES: readonly FixtureStore[] = [
	BLOCKED_STORE,
	OTHER_STORE,
];

export const BLOCKED_BODY = "被封鎖店家的貼文內容";
export const OTHER_BODY = "其他店家的貼文內容";

export function fixturePost(id: string, store: FixtureStore, body: string) {
	return {
		id,
		store: { id: store.id, storeCode: store.storeCode, name: store.name },
		body,
		publishTime: "2026-11-01T00:00:00Z",
		likeCount: "0",
		commentCount: "0",
		viewCount: "1",
		shareCount: "0",
	};
}

export const BLOCKED_POST = fixturePost(
	"5f0c9a52-7a4e-4f0b-8d2e-3b7c2a1d9e11",
	BLOCKED_STORE,
	BLOCKED_BODY,
);
export const OTHER_POST = fixturePost(
	"5f0c9a52-7a4e-4f0b-8d2e-3b7c2a1d9e12",
	OTHER_STORE,
	OTHER_BODY,
);

export function anonymousStorePosts(storeId: string | undefined) {
	if (!FIXTURE_STORES.some((s) => s.id === storeId)) return null;
	return [BLOCKED_POST, OTHER_POST].filter((p) => p.store.id === storeId);
}

export function allPosts(storeId: string | undefined) {
	return [BLOCKED_POST, OTHER_POST].filter(
		(p) => storeId === undefined || p.store.id === storeId,
	);
}

export const LIST_POSTS_PATH =
	"/hawkr.social.v1alpha1.SocialPublicService/ListPosts";

export const GET_STORE_PATH =
	"/hawkr.seller.v1alpha1.SellerPublicService/GetStore";

export function getStoreAnswer(
	storeCode: string | undefined,
): { status: number; body: unknown } | null {
	const store = FIXTURE_STORES.find((s) => s.storeCode === storeCode);
	if (!store) return null;
	return {
		status: 200,
		body: {
			store: {
				id: store.id,
				storeCode: store.storeCode,
				storeName: store.name,
			},
			stats: { followerCount: 0, reviewCount: 0 },
		},
	};
}
