"use client";

import type { LinkProps } from "next/link";
import type { ComponentPropsWithoutRef, MouseEvent, ReactNode } from "react";
import Link from "@/components/shared/Link";
import { canGoBackInApp } from "@/lib/navigation/history-marker";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

type AnchorProps = Omit<
	ComponentPropsWithoutRef<"a">,
	keyof LinkProps | "onClick" | "children"
>;

interface BackLinkProps extends AnchorProps {
	fallbackHref: LinkProps["href"];
	children?: ReactNode;
	prefetch?: LinkProps["prefetch"];
}

export function BackLink({
	fallbackHref,
	children,
	prefetch,
	...rest
}: BackLinkProps) {
	const router = useObservedRouter("back_link");
	const handleClick = (e: MouseEvent<HTMLAnchorElement>) => {
		if (e.defaultPrevented) return;
		if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		if (e.button !== 0) return;
		if (typeof window === "undefined") return;
		if (canGoBackInApp()) {
			e.preventDefault();
			router.back();
		}
	};
	return (
		<Link
			href={fallbackHref}
			prefetch={prefetch}
			onClick={handleClick}
			{...rest}
		>
			{children}
		</Link>
	);
}
