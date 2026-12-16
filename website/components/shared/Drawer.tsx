"use client";

import * as React from "react";
import { Sheet, type SheetProps } from "@/components/ui";

export interface DrawerMutation {
	notify: () => void;

	active: boolean;
}

const NOOP_MUTATION: DrawerMutation = { notify: () => {}, active: false };

const DrawerMutationContext =
	React.createContext<DrawerMutation>(NOOP_MUTATION);

export function useDrawerMutated(): DrawerMutation {
	return React.useContext(DrawerMutationContext);
}

export interface DrawerProps extends SheetProps {
	onMutated?: () => void;
}

export function Drawer({ onMutated, children, ...sheetProps }: DrawerProps) {
	const onMutatedRef = React.useRef(onMutated);
	onMutatedRef.current = onMutated;

	const value = React.useMemo<DrawerMutation>(
		() => ({
			active: true,
			notify: () => {
				onMutatedRef.current?.();
			},
		}),
		[],
	);

	return (
		<DrawerMutationContext.Provider value={value}>
			<Sheet {...sheetProps}>{children}</Sheet>
		</DrawerMutationContext.Provider>
	);
}
