"use client";

import * as React from "react";

interface SellerProfileDescriptionProps {
	description: string;
}

const ELLIPSIS = "…";

export default function SellerProfileDescription({
	description,
}: SellerProfileDescriptionProps) {
	const descId = React.useId();
	const [expanded, setExpanded] = React.useState(false);
	const [overflows, setOverflows] = React.useState(false);
	const [toggleWidth, setToggleWidth] = React.useState<number | null>(null);
	const descRef = React.useRef<HTMLParagraphElement>(null);
	const textRef = React.useRef<HTMLSpanElement>(null);
	const [toggleEl, setToggleEl] = React.useState<HTMLButtonElement | null>(
		null,
	);

	React.useEffect(() => {
		if (expanded) return;
		const el = descRef.current;
		const text = textRef.current;
		if (!el || !text) return;
		const measure = () => setOverflows(el.scrollHeight - el.clientHeight > 1);
		measure();
		const observer = new ResizeObserver(measure);
		observer.observe(text);
		return () => observer.disconnect();
	}, [expanded]);

	React.useEffect(() => {
		if (expanded || !toggleEl) return;
		const measure = () => setToggleWidth(toggleEl.offsetWidth);
		measure();
		const observer = new ResizeObserver(measure);
		observer.observe(toggleEl);
		return () => observer.disconnect();
	}, [expanded, toggleEl]);

	const showToggle = overflows || expanded;

	return (
		<div
			className="hkui-seller-profile__desc-wrap"
			data-expanded={expanded}
			style={
				toggleWidth
					? ({ "--desc-toggle-w": `${toggleWidth}px` } as React.CSSProperties)
					: undefined
			}
		>
			<p className="hkui-seller-profile__desc" id={descId} ref={descRef}>
				<span className="hkui-seller-profile__desc-text" ref={textRef}>
					{description}
				</span>
			</p>
			{showToggle && (
				<button
					type="button"
					className="hkui-seller-profile__desc-toggle"
					onClick={() => setExpanded((v) => !v)}
					aria-expanded={expanded}
					aria-controls={descId}
					ref={setToggleEl}
				>
					{expanded ? (
						"收合"
					) : (
						<>
							<span aria-hidden="true">{ELLIPSIS}</span>查看更多
						</>
					)}
				</button>
			)}
		</div>
	);
}
