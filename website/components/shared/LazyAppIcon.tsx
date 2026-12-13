"use client";

import * as React from "react";
import type { AppIconProps } from "@/components/shared/AppIcon";

type AppIconComponent = typeof import("@/components/shared/AppIcon").default;

let loadedIcon: AppIconComponent | null = null;
let pendingIcon: Promise<AppIconComponent> | null = null;
const listeners = new Set<() => void>();

function loadAppIcon(): Promise<AppIconComponent> {
	if (loadedIcon) return Promise.resolve(loadedIcon);
	pendingIcon ??= import("@/components/shared/AppIcon").then((module) => {
		loadedIcon = module.default;
		for (const listener of listeners) listener();
		return module.default;
	});
	return pendingIcon;
}

function subscribe(listener: () => void) {
	listeners.add(listener);
	return () => {
		listeners.delete(listener);
	};
}

const getSnapshot = () => loadedIcon;
const getServerSnapshot = () => null;

export default function LazyAppIcon(props: AppIconProps) {
	const Icon = React.useSyncExternalStore(
		subscribe,
		getSnapshot,
		getServerSnapshot,
	);

	React.useEffect(() => {
		void loadAppIcon();
	}, []);

	if (!Icon) {
		const { size = 24, className, style } = props;
		return (
			<span
				aria-hidden="true"
				className={className}
				style={{ width: size, height: size, display: "block", ...style }}
			/>
		);
	}

	return <Icon {...props} />;
}
