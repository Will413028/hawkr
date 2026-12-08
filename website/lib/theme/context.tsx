"use client";

import { useTheme as useNextTheme } from "next-themes";
import * as React from "react";

export type Theme = "light" | "dark";
export const STORAGE_KEY = "hk:theme";

interface ThemeContextValue {
	theme: Theme;
	toggle: () => void;
	setTheme: (t: Theme) => void;
}

export function ThemeProvider({ children }: { children: React.ReactNode }) {
	return <>{children}</>;
}

export function useTheme(): ThemeContextValue {
	const { resolvedTheme, setTheme: setNextTheme, theme } = useNextTheme();
	const currentTheme =
		theme === "dark" || resolvedTheme === "dark" ? "dark" : "light";

	const setTheme = React.useCallback(
		(next: Theme) => {
			setNextTheme(next);
		},
		[setNextTheme],
	);

	const toggle = React.useCallback(() => {
		setTheme(currentTheme === "dark" ? "light" : "dark");
	}, [currentTheme, setTheme]);

	return {
		theme: currentTheme,
		toggle,
		setTheme,
	};
}

export const THEME_BOOT_SCRIPT = `try {
  var v = localStorage.getItem(${JSON.stringify(STORAGE_KEY)});
  var theme = v === 'dark' ? 'dark' : 'light';
  document.documentElement.setAttribute('data-theme', theme);
  document.documentElement.style.colorScheme = theme;
} catch (e) {}`;
