export type OrderDrawerState = {
	detailOrderNo: string | null;
	dismissedFocusOrderNo: string | null;
};

export function closedOrderDrawerState(
	focusOrderNo: string | null,
): OrderDrawerState {
	return { detailOrderNo: null, dismissedFocusOrderNo: focusOrderNo };
}

export function effectiveDetailOrderNo(
	state: OrderDrawerState,
	queryFocusOrderNo: string | null,
): string | null {
	return queryFocusOrderNo && state.dismissedFocusOrderNo !== queryFocusOrderNo
		? queryFocusOrderNo
		: state.detailOrderNo;
}

export function focusOrderNoFromSearch(search: string): string | null {
	return new URLSearchParams(search).get("focus")?.trim() || null;
}
