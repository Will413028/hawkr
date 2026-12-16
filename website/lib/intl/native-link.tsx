"use client";

import NextLink from "next/link";
import type * as React from "react";
import { localizeTarget } from "./navigation";
import { useRoutedLocale } from "./routed-locale";

export default function NativeLink({
	href,
	as,
	...rest
}: React.ComponentProps<typeof NextLink>) {
	const locale = useRoutedLocale();
	return (
		<NextLink
			{...rest}
			href={localizeTarget(href, locale)}
			as={localizeTarget(as, locale)}
		/>
	);
}
