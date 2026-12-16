interface SwipeClickState {
	current: boolean;
}

export function consumeBannerSwipeClick(
	state: SwipeClickState,
	detail: number,
): boolean {
	if (detail === 0) {
		state.current = false;
		return false;
	}
	if (!state.current) return false;
	state.current = false;
	return true;
}
