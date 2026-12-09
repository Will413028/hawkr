import type { CartLine, CartStoreGroup } from "@/lib/cart";

export type CartSelection = Record<string, boolean>;

export function cartSellerKeyOf(group: Pick<CartStoreGroup, "store">): string {
	return group.store?.id ?? "unknown";
}

function rowsOf(groups: CartStoreGroup[]) {
	return groups.flatMap((group) =>
		group.lines.map((line) => ({ group, line })),
	);
}

export function selectCartSeller(
	groups: CartStoreGroup[],
	previous: CartSelection,
	sellerKey: string,
	next: boolean,
): CartSelection {
	return Object.fromEntries(
		rowsOf(groups).map(({ group, line }) => [
			line.skuId,
			cartSellerKeyOf(group) === sellerKey
				? next
				: !next && !!previous[line.skuId],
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
	const sellerKey = cartSellerKeyOf(target.group);
	return Object.fromEntries(
		rowsOf(groups).map(({ group, line }) => [
			line.skuId,
			line.skuId === item.skuId
				? next
				: !!previous[line.skuId] &&
					(!next || cartSellerKeyOf(group) === sellerKey),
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
	const defaultItem =
		selectDefault && Object.keys(previous).length === 0
			? rows.find(purchasable)
			: undefined;
	const sellerKey = retained
		? cartSellerKeyOf(retained.group)
		: defaultItem
			? cartSellerKeyOf(defaultItem.group)
			: null;

	return Object.fromEntries(
		rows.map(({ group, line }) => [
			line.skuId,
			!line.unavailability &&
				cartSellerKeyOf(group) === sellerKey &&
				(!!defaultItem || !!previous[line.skuId]),
		]),
	);
}
