"use client";

import * as React from "react";

const STORAGE_KEY = "hkui:chat:sidebar-collapsed";

export function useChatSidebarCollapsed() {
	const [collapsed, setCollapsed] = React.useState(false);

	React.useEffect(() => {
		try {
			if (window.localStorage.getItem(STORAGE_KEY) === "1") {
				setCollapsed(true);
			}
		} catch {}
	}, []);

	const toggle = React.useCallback(() => {
		setCollapsed((prev) => {
			const next = !prev;
			try {
				window.localStorage.setItem(STORAGE_KEY, next ? "1" : "0");
			} catch {}
			return next;
		});
	}, []);

	return [collapsed, toggle] as const;
}
