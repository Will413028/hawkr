import { describe, expect, it } from "vitest";
import { ProductSort } from "@/lib/catalog/public";
import { deriveMarketListView } from "./deriveListView";

const categoryList = [
	{
		id: "uuid-produce",
		name: "蔬菜",
		children: [{ id: "uuid-leafy", name: "葉菜", children: [] }],
	},
];
const data = { categoryList, trendingHashtags: [] };

describe("deriveMarketListView fetch params", () => {
	it("resolves category names and ids to category UUIDs", () => {
		const view = deriveMarketListView(
			{ categories: "蔬菜,uuid-leafy,不存在", sort: "價格低到高" },
			data,
		);
		expect(view.fetchParams).toMatchObject({
			categoryIds: ["uuid-produce", "uuid-leafy"],
			sort: ProductSort.PRICE_ASC,
		});
		expect(view.fetchParams.followedStores).toBeUndefined();
	});

	it("drops filters and sort on the follow tab", () => {
		const view = deriveMarketListView(
			{
				tab: "follow",
				q: "蘋果",
				categories: "蔬菜",
				priceMin: "10",
				hashtags: "當季",
				sort: "價格低到高",
			},
			data,
		);
		expect(view.fetchParams).toEqual({ keyword: "", followedStores: true });
	});

	it("keeps only whole, non-negative price bounds", () => {
		const view = deriveMarketListView(
			{ priceMin: "99.5", priceMax: "-1" },
			data,
		);
		expect(view.fetchParams.priceMin).toBeUndefined();
		expect(view.fetchParams.priceMax).toBeUndefined();
		expect(
			deriveMarketListView({ priceMin: "100", priceMax: "200" }, data)
				.fetchParams,
		).toMatchObject({ priceMin: 100, priceMax: 200 });
	});
});
