"use client";

import * as React from "react";
import { cn } from "@/lib/utils/cn";

export function AnimateHeight({
	children,
	className,
}: {
	children: React.ReactNode;
	className?: string;
}) {
	const [height, setHeight] = React.useState<number | null>(null);
	const observerRef = React.useRef<ResizeObserver | null>(null);

	const attachInner = React.useCallback((el: HTMLDivElement | null) => {
		observerRef.current?.disconnect();
		observerRef.current = null;
		if (!el || typeof ResizeObserver === "undefined") return;
		setHeight(el.offsetHeight);
		const observer = new ResizeObserver(() => setHeight(el.offsetHeight));
		observer.observe(el);
		observerRef.current = observer;
	}, []);

	React.useEffect(() => () => observerRef.current?.disconnect(), []);

	return (
		<div
			className={cn(
				"-m-1 overflow-hidden transition-[height] duration-200 ease-out motion-reduce:transition-none",
				className,
			)}
			style={{ height: height === null ? "auto" : height }}
		>
			<div ref={attachInner} className="p-1">
				{children}
			</div>
		</div>
	);
}

export default AnimateHeight;
