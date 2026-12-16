"use client";

import type * as React from "react";
import { prefersReducedMotion } from "@/lib/a11y/reduced-motion";

export default function AnchorLink({
	href,
	children,
	onClick,
	...rest
}: React.AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) {
	return (
		<a
			{...rest}
			href={href}
			onClick={(event) => {
				onClick?.(event);
				if (event.defaultPrevented || !href.startsWith("#")) return;
				const target = document.getElementById(href.slice(1));
				if (!target) return;
				event.preventDefault();
				target.scrollIntoView({
					behavior: prefersReducedMotion() ? "auto" : "smooth",
					block: "start",
				});
				if (!target.hasAttribute("tabindex")) {
					target.setAttribute("tabindex", "-1");
					target.addEventListener(
						"blur",
						() => target.removeAttribute("tabindex"),
						{ once: true },
					);
				}
				target.focus({ preventScroll: true });
				history.replaceState(null, "", href);
			}}
		>
			{children}
		</a>
	);
}
