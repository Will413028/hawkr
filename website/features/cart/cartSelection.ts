import type { CartLine, CartStoreGroup } from "@/lib/cart";

export type CartSelection = Record<string, boolean>;

export function cartSellerKeyOf(
	group: Pick<CartStoreGroup, "store">,
	groupIndex: number,
): string {
	return group.store?.id || `missing-store:${groupIndex}`;
}

export function cartStoreIdForGroup(
	group: Pick<CartStoreGroup, "store"> | null,
): string | null {
	return group?.store?.id || null;
}

function rowsOf(groups: CartStoreGroup[]) {
	return groups.flatMap((group, groupIndex) =>
		group.lines.map((line) => ({
			group,
			groupKey: cartSellerKeyOf(group, groupIndex),
			line,
		})),
	);
}

export function selectedPurchasableLineCount(
	lines: CartLine[],
	selected: CartSelection,
): number {
	return lines.filter((line) => selected[line.skuId] && !line.unavailability)
		.length;
}

export function selectCartSeller(
	groups: CartStoreGroup[],
	previous: CartSelection,
	sellerKey: string,
	next: boolean,
): CartSelection {
	return Object.fromEntries(
		rowsOf(groups).map(({ groupKey, line }) => [
			line.skuId,
			groupKey === sellerKey ? next : !next && !!previous[line.skuId],
		]),
	);
}

export function selectCartItem(
	groups: CartStoreGroup[],
	previous: CartSelection,
	item: CartLine,
	next: boolean,
): CartSelection {
	const target = rowsOf(groups).find(({ line }) => line.skuId === item.skuId);
	if (!target) return previous;
	const sellerKey = target.groupKey;
	return Object.fromEntries(
		rowsOf(groups).map(({ groupKey, line }) => [
			line.skuId,
			line.skuId === item.skuId
				? next
				: !!previous[line.skuId] && (!next || groupKey === sellerKey),
		]),
	);
}

export function reconcileCartSelection(
	groups: CartStoreGroup[],
	previous: CartSelection,
	selectDefault: boolean,
): CartSelection {
	const rows = rowsOf(groups);
	const purchasable = ({ line }: { line: CartLine }) => !line.unavailability;
	const retained = rows.find(
		({ line }) => previous[line.skuId] && purchasable({ line }),
	);
	const hasSelectedRows = Object.values(previous).some(Boolean);
	const defaultItem =
		selectDefault &&
		(Object.keys(previous).length === 0 || (hasSelectedRows && !retained))
			? rows.find(purchasable)
			: undefined;
	const sellerKey = retained
		? retained.groupKey
		: defaultItem
			? defaultItem.groupKey
			: null;

	return Object.fromEntries(
		rows.map(({ groupKey, line }) => [
			line.skuId,
			groupKey === sellerKey &&
				(defaultItem ? purchasable({ line }) : !!previous[line.skuId]),
		]),
	);
}
