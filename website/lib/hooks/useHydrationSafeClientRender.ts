"use client";

import * as React from "react";

const subscribeHydration = () => () => {};

export const hydrationClientSnapshot = () => true;
export const hydrationServerSnapshot = () => false;

export function useHydrationSafeClientRender(): boolean {
	return React.useSyncExternalStore(
		subscribeHydration,
		hydrationClientSnapshot,
		hydrationServerSnapshot,
	);
}
