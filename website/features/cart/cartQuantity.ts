export const MAX_CART_LINE_QUANTITY = 99;

export function cartLineQuantityLimit(availableQuantity: number): number {
	return Math.max(0, Math.min(MAX_CART_LINE_QUANTITY, availableQuantity));
}

export function clampCartLineQuantity(
	quantity: number,
	availableQuantity: number,
): number {
	return Math.max(
		0,
		Math.min(cartLineQuantityLimit(availableQuantity), Math.floor(quantity)),
	);
}
