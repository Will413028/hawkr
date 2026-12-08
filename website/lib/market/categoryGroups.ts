export interface CategoryGroup {
	id: string;
	name: string;

	descendantIds: string[];
}

interface TreeNodeLike {
	id?: unknown;
	name?: unknown;
	children?: unknown;
}

function asNode(value: unknown): TreeNodeLike | null {
	return value && typeof value === "object" ? (value as TreeNodeLike) : null;
}

function idOf(node: TreeNodeLike): string {
	if (typeof node.id === "number" && Number.isFinite(node.id)) {
		return String(node.id);
	}
	return typeof node.id === "string" ? node.id.trim() : "";
}

function nameOf(node: TreeNodeLike): string {
	return typeof node.name === "string" ? node.name.trim() : "";
}

function collectDescendantIds(
	children: unknown,
	into: string[],
	seen: Set<string>,
): void {
	if (!Array.isArray(children)) return;
	for (const raw of children) {
		const node = asNode(raw);
		if (!node) continue;
		const id = idOf(node);
		if (id && !seen.has(id)) {
			seen.add(id);
			into.push(id);
		}
		collectDescendantIds(node.children, into, seen);
	}
}

function rootsOf(tree: unknown): unknown[] {
	if (Array.isArray(tree)) return tree;
	const list = (tree as { list?: unknown } | null)?.list;
	return Array.isArray(list) ? list : [];
}

export function categoryGroupsFromTree(tree: unknown): CategoryGroup[] {
	const groups: CategoryGroup[] = [];
	for (const raw of rootsOf(tree)) {
		const node = asNode(raw);
		if (!node) continue;
		const id = idOf(node);
		const name = nameOf(node);
		if (!id || !name) continue;
		const descendantIds: string[] = [];
		collectDescendantIds(node.children, descendantIds, new Set([id]));
		groups.push({ id, name, descendantIds });
	}
	return groups;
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
