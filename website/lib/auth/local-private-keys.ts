export type StorageArea = "local" | "session";

export type ClearPolicy = "any-transition" | "leaving-a-signed-in-owner";

export interface LocalPrivateKeySpec {
	readonly key: string;

	readonly in: readonly StorageArea[];

	readonly clearOn?: ClearPolicy;
}

export const LOCAL_PRIVATE_KEYS = {
	savedItems: { key: "hawkr:cart:saved", in: ["local"] },
	checkoutDraft: { key: "hawkr:checkout:draft", in: ["local"] },
	checkoutDraftPii: { key: "hawkr:checkout:draft-pii", in: ["session"] },
	checkoutPlaced: { key: "hawkr:checkout:placed", in: ["session"] },
	checkoutAttempt: { key: "hawkr:checkout:attempt", in: ["session"] },
	cartUi: { key: "hawkr:cart:ui", in: ["local"] },
	sellerCustomersUi: { key: "hawkr:seller-customers:ui", in: ["local"] },
	sellerProductsUi: { key: "hawkr:seller-products:ui", in: ["local"] },
	sellerDashboardUi: { key: "hawkr:seller-dashboard:ui", in: ["local"] },
	sellerInventoryUi: { key: "hawkr:seller-inventory:ui", in: ["local"] },
	marketListSnapshot: { key: "hk-market-list-snapshot", in: ["session"] },
	feedListSnapshot: { key: "hk-feed-list-snapshot", in: ["session"] },
	hawkrAgentHandoff: {
		key: "hawkr:hawkr-agent:search-handoff:v1",
		in: ["session"],
		clearOn: "leaving-a-signed-in-owner",
	},
} as const satisfies Record<string, LocalPrivateKeySpec>;

export type LocalPrivateKeyName = keyof typeof LOCAL_PRIVATE_KEYS;

export const LOCAL_PRIVATE_KEY_SPECS: readonly LocalPrivateKeySpec[] =
	Object.values(LOCAL_PRIVATE_KEYS);
