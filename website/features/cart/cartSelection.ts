import type { CartLine, CartStoreGroup } from "@/lib/cart";

export type CartSelection = Record<string, boolean>;

export function cartSellerKeyOf(
	group: Pick<CartStoreGroup, "store">,
	groupIndex: number,
): string {
	return group.store?.id || `missing-store:${groupIndex}`;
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
			groupKey === sellerKey ? next : !!previous[line.skuId],
		]),
	);
}

export function selectCartItem(
	groups: CartStoreGroup[],
	previous: CartSelection,
	item: CartLine,
	next: boolean,
): CartSelection {
	const rows = rowsOf(groups);
	if (!rows.some(({ line }) => line.skuId === item.skuId)) return previous;
	return Object.fromEntries(
		rows.map(({ line }) => [
			line.skuId,
			line.skuId === item.skuId ? next : !!previous[line.skuId],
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
	const retainedStores = new Set(
		rows
			.filter((row) => previous[row.line.skuId] && purchasable(row))
			.map((row) => row.groupKey),
	);
	const retained = retainedStores.size > 0;
	const hasSelectedRows = Object.values(previous).some(Boolean);
	const defaultItem =
		selectDefault &&
		(Object.keys(previous).length === 0 || (hasSelectedRows && !retained))
			? rows.find(purchasable)
			: undefined;

	return Object.fromEntries(
		rows.map((row) => [
			row.line.skuId,
			defaultItem
				? row.groupKey === defaultItem.groupKey && purchasable(row)
				: !!previous[row.line.skuId] && retainedStores.has(row.groupKey),
		]),
	);
}
