import { describe, expect, it } from "vitest";
import type { CatalogCategory } from "@/lib/catalog/public";
import {
	categoryGroupMemberIds,
	categoryGroupsFromTree,
	findCategoryGroupByName,
} from "./categoryGroups";

const TREE: CatalogCategory[] = [
	{
		id: "c-fruit",
		name: "水果",
		children: [
			{ id: "c-pomelo", name: "柚子", children: [] },
			{ id: "c-pineapple", name: "鳳梨", children: [] },
		],
	},
	{
		id: "c-sea",
		name: "海鮮",
		children: [{ id: "c-fish", name: "魚類", children: [] }],
	},
];

describe("categoryGroupsFromTree", () => {
	it("indexes every top-level category with its leaves", () => {
		expect(categoryGroupsFromTree(TREE)).toEqual([
			{
				id: "c-fruit",
				name: "水果",
				descendantIds: ["c-pomelo", "c-pineapple"],
			},
			{ id: "c-sea", name: "海鮮", descendantIds: ["c-fish"] },
		]);
	});

	it("answers membership for the group's own id and its subtree", () => {
		const groups = categoryGroupsFromTree(TREE);
		const fruit = findCategoryGroupByName(groups, " 水果 ");
		expect(fruit).toBeDefined();
		const members = categoryGroupMemberIds(fruit as NonNullable<typeof fruit>);
		expect(members.has("c-fruit")).toBe(true);
		expect(members.has("c-pineapple")).toBe(true);
		expect(members.has("c-fish")).toBe(false);
		expect(findCategoryGroupByName(groups, "肉品")).toBeUndefined();
	});
});
