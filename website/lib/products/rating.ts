export function parseRating(value: unknown): number | null {
	if (value == null) return null;
	const n =
		typeof value === "number" ? value : Number.parseFloat(String(value));
	if (!Number.isFinite(n)) return null;
	if (n <= 0) return null;
	if (n > 5) return 5;
	return n;
}

export function formatRating(value: unknown): string {
	const n = parseRating(value);
	return n == null ? "—" : n.toFixed(1);
}

export function formatRatingSummary(value: unknown): string {
	const n = parseRating(value);
	return n == null ? "尚無買家評價" : `評分 ${n.toFixed(1)}`;
}

export function storeRatingClause(store: {
	reviewCount?: number;
	ratingAverage?: number;
}): string {
	if (store.reviewCount === 0) return "，尚無買家評價";
	if (store.reviewCount === undefined || store.ratingAverage === undefined) {
		return "";
	}
	return `，${formatRatingSummary(store.ratingAverage)}`;
}

export function parseReviewCount(value: unknown): number {
	if (value == null) return 0;
	const n =
		typeof value === "number" ? value : Number.parseInt(String(value), 10);
	if (!Number.isFinite(n) || n < 0) return 0;
	return n;
}

export function hasRating(rating: unknown, reviewCount?: unknown): boolean {
	const r = parseRating(rating);
	if (r == null) return false;
	if (reviewCount == null) return true;
	return parseReviewCount(reviewCount) > 0;
}
