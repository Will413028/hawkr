import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
/** @vitest-environment jsdom */

import { beforeEach, describe, expect, it } from "vitest";
import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";
import {
	type MarketListSnapshot,
	peekMarketListSnapshot,
} from "@/lib/market/listSnapshot";

const KEY = "/market/products";
const current: MarketListSnapshot = {
	version: 3,
	key: KEY,
	products: [
		{
			id: "p1",
			name: "商品",
			image: "",
			sellerName: "賣家",
			price: "NT$ 100",
			isOnSale: false,
			rating: null,
			reviews: 0,
			href: "/products/p1",
			priceValue: 100,
			salesCount: 0,
			availability: ProductAvailability.IN_STOCK,
			isFavorited: false,
		},
	],
	nextPageToken: "saved-next",
	originToken: "",
	scrollY: 0,
};

function store(value: object) {
	window.sessionStorage.setItem(
		LOCAL_PRIVATE_KEYS.marketListSnapshot.key,
		JSON.stringify({ ...value, savedAt: Date.now() }),
	);
}

beforeEach(() => window.sessionStorage.clear());

describe("market list snapshot version", () => {
	it("restores a current snapshot with its next page token", () => {
		store(current);
		expect(peekMarketListSnapshot(KEY)?.nextPageToken).toBe("saved-next");
	});

	it("ignores a snapshot written in the page-number format", () => {
		const { version: _version, nextPageToken: _token, ...legacy } = current;
		store({ ...legacy, page: 2, done: false });
		expect(peekMarketListSnapshot(KEY)).toBeNull();
	});

	it("ignores a snapshot from another format version", () => {
		store({ ...current, version: 1 });
		expect(peekMarketListSnapshot(KEY)).toBeNull();
		store({ ...current, version: 2 });
		expect(peekMarketListSnapshot(KEY)).toBeNull();
	});
});
