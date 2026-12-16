export interface DelegatedOrderSearchFilters {
	keyword: string;

	dateFrom: string;

	dateTo: string;
}

export interface DelegatedOrderFilters extends DelegatedOrderSearchFilters {
	status: string;
}

export const EMPTY_DELEGATED_ORDER_FILTERS: DelegatedOrderFilters = {
	status: "",
	keyword: "",
	dateFrom: "",
	dateTo: "",
};

export function keywordUrlValue(draft: string): string | null {
	return draft.trim() || null;
}

export function hasDelegatedOrderFilter(
	filters: DelegatedOrderFilters,
): boolean {
	return Boolean(
		filters.status ||
			filters.keyword.trim() ||
			filters.dateFrom ||
			filters.dateTo,
	);
}
