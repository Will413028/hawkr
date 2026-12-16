"use client";

import { RouterProvider } from "@heroui/react";
import { useLocalizedHref } from "@/lib/intl/use-router";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

export function UIProvider({ children }: { children: React.ReactNode }) {
	const router = useObservedRouter("heroui_provider");
	return (
		<RouterProvider navigate={router.push} useHref={useLocalizedHref}>
			{children}
		</RouterProvider>
	);
}

export const HeroUIProvider = UIProvider;
export default UIProvider;
