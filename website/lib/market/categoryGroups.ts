import type { CatalogCategory } from "@/lib/catalog/public";

export interface CategoryGroup {
	id: string;
	name: string;

	descendantIds: string[];
}

export function categoryGroupsFromTree(
	tree: readonly CatalogCategory[],
): CategoryGroup[] {
	return tree.map((top) => ({
		id: top.id,
		name: top.name,
		descendantIds: top.children.map((leaf) => leaf.id),
	}));
}

export function categoryGroupMemberIds(group: CategoryGroup): Set<string> {
	return new Set([group.id, ...group.descendantIds]);
}

export function findCategoryGroupByName(
	groups: readonly CategoryGroup[],
	name: string,
): CategoryGroup | undefined {
	const wanted = name.trim();
	return groups.find((group) => group.name === wanted);
}

export function readCategory(product: {
	categoryId?: string | number;
	categoryLv2Id?: string | number;
	categoryName?: string;
}): { categoryId?: string; categoryName?: string } {
	const rawId = product.categoryId ?? product.categoryLv2Id;
	const categoryId =
		rawId === undefined || rawId === null ? "" : String(rawId).trim();
	const categoryName = product.categoryName?.trim() ?? "";
	return {
		...(categoryId ? { categoryId } : {}),
		...(categoryName ? { categoryName } : {}),
	};
}
