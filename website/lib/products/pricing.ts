export interface PriceFields {
	priceMin?: string | number | null;
	priceMax?: string | number | null;
	listPriceMin?: string | number | null;
	listPriceMax?: string | number | null;
	salePriceMin?: string | number | null;
	salePriceMax?: string | number | null;
}

export interface ProductPriceDisplay {
	effectiveText: string;

	originalText?: string;

	savingsText?: string;

	isOnSale: boolean;
}

function num(value: string | number | null | undefined): number {
	if (value == null) return 0;
	const n = typeof value === "number" ? value : Number(value);
	return Number.isFinite(n) && n > 0 ? n : 0;
}

function pickEffectiveMin(p: PriceFields): number {
	return num(p.priceMin);
}
function pickEffectiveMax(p: PriceFields): number {
	return num(p.priceMax);
}
function pickListMin(p: PriceFields): number {
	return num(p.listPriceMin);
}
function pickListMax(p: PriceFields): number {
	return num(p.listPriceMax);
}
function pickSaleMin(p: PriceFields): number {
	return num(p.salePriceMin);
}

export function formatPriceRange(
	min: string | number | null | undefined,
	max?: string | number | null,
): string {
	const minN = num(min);
	if (!minN) return "";
	const maxN = num(max);
	if (!maxN || maxN === minN) {
		return `NT$ ${minN.toLocaleString()}`;
	}
	return `NT$ ${minN.toLocaleString()} – ${maxN.toLocaleString()}`;
}

export function hasSalePrice(product: PriceFields): boolean {
	const sale = pickSaleMin(product);
	const list = pickListMin(product);
	const effective = pickEffectiveMin(product);
	return sale > 0 && list > 0 && list !== effective;
}

export function getProductPriceDisplay(
	product: PriceFields,
): ProductPriceDisplay {
	const effectiveMin = pickEffectiveMin(product);
	const effectiveMax = pickEffectiveMax(product) || effectiveMin;
	const effectiveText = formatPriceRange(
		effectiveMin,
		effectiveMax > effectiveMin ? effectiveMax : undefined,
	);

	if (!hasSalePrice(product)) {
		return { effectiveText, isOnSale: false };
	}

	const listMin = pickListMin(product);
	const listMax = pickListMax(product) || listMin;
	const originalText = formatPriceRange(
		listMin,
		listMax > listMin ? listMax : undefined,
	);
	const savingsAmount = listMin - effectiveMin;
	const savingsText =
		savingsAmount > 0 ? `NT$ ${savingsAmount.toLocaleString()}` : undefined;

	return {
		effectiveText,
		originalText: originalText || undefined,
		savingsText,
		isOnSale: true,
	};
}
