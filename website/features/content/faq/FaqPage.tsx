"use client";

import { useEffect, useRef, useState } from "react";
import Link from "@/components/shared/Link";
import ContentIcon from "@/features/content/shared/ContentIcon";
import ExpandableCard from "@/features/content/shared/ExpandableCard";
import useReducedMotion from "@/features/content/shared/useReducedMotion";
import type {
	CardLabels,
	FaqCategoryView,
	FaqPageText,
} from "@/lib/content/help";

type Gsap = typeof import("gsap")["gsap"];

export default function FaqPage({
	categories,
	text,
	labels,
}: {
	categories: FaqCategoryView[];
	text: FaqPageText;
	labels: CardLabels;
}) {
	const [audience, setAudience] = useState<"buyer" | "seller">("buyer");
	const [activeFaqCategory, setActiveFaqCategory] = useState("buyer-account");
	const reducedMotion = useReducedMotion();

	const visibleCategories = categories.filter(
		(cat) => cat.audience === audience,
	);

	const handleAudience = (next: "buyer" | "seller") => {
		if (next === audience) return;
		setAudience(next);
		const first = categories.find((cat) => cat.audience === next);
		if (first) setActiveFaqCategory(first.id);
	};

	const gsapRef = useRef<Gsap | null>(null);
	const [gsapReady, setGsapReady] = useState(false);
	useEffect(() => {
		let mounted = true;
		import("gsap").then(({ gsap }) => {
			if (mounted) {
				gsapRef.current = gsap;
				setGsapReady(true);
			}
		});
		return () => {
			mounted = false;
		};
	}, []);

	const contentRef = useRef<HTMLDivElement>(null);
	const firstRunRef = useRef(true);
	useEffect(() => {
		if (firstRunRef.current) {
			firstRunRef.current = false;
			return;
		}
		const gsap = gsapRef.current;
		const root = contentRef.current;
		if (!gsapReady || !gsap || reducedMotion || !root) return;
		const cards = root.querySelectorAll<HTMLElement>(
			`[data-faq-cat="${activeFaqCategory}"] .faq-card`,
		);
		if (!cards.length) return;
		const ctx = gsap.context(() => {
			gsap.from(cards, {
				opacity: 0,
				y: 22,
				rotateX: -8,
				transformOrigin: "top center",
				duration: 0.5,
				ease: "power3.out",
				stagger: 0.07,
			});
		}, root);
		return () => ctx.revert();
	}, [activeFaqCategory, gsapReady, reducedMotion]);

	return (
		<section className="section relative overflow-hidden">
			<div className="content-container">
				<h1 className="sr-only">{text.heading}</h1>

				<div className="flex flex-col items-center gap-3 mb-9 text-center">
					<span className="font-[var(--font-primary)] text-[length:var(--text-xl)] font-bold leading-7 text-[var(--color-primary)] uppercase">
						{text.eyebrow}
					</span>
					<h2 className="font-[var(--font-chinese)] text-[length:var(--text-4xl)] font-bold leading-10 text-[var(--ink-body)] m-0">
						{text.title}
					</h2>
					<div className="w-20 h-1 bg-[var(--color-primary)] rounded-full" />
					<p className="font-[var(--font-chinese)] text-[length:var(--text-lg)] font-normal leading-7 text-[var(--ink-body)] max-w-[786px] m-0">
						{text.subtitle}
					</p>
				</div>

				<div className="grid grid-cols-[308px_1fr] gap-[60px] items-start max-[1024px]:grid-cols-1 max-[1024px]:gap-6">
					<div className="self-start sticky top-[88px] max-[1024px]:static">
						<aside className="p-6 rounded-[30px] flex flex-col gap-3 glass-card glass-card--solid max-[1024px]:flex-row max-[1024px]:flex-wrap max-[1024px]:rounded-[20px] max-[1024px]:p-4 max-[1024px]:gap-2">
							<div
								className="flex gap-1 p-1 rounded-[14px] border border-hk-border-soft max-[1024px]:w-full"
								role="tablist"
								aria-label={text.audienceLabel}
							>
								{(["buyer", "seller"] as const).map((aud) => (
									<button
										key={`aud-${aud}`}
										type="button"
										role="tab"
										aria-selected={audience === aud}
										onClick={() => handleAudience(aud)}
										className={`flex-1 h-10 rounded-[10px] border-none cursor-pointer font-[var(--font-chinese)] text-[length:var(--text-base)] font-bold transition-colors duration-200 ${audience === aud ? "bg-hk-primary text-hk-inverse" : "bg-transparent text-hk-body hover:bg-hk-surface-glass-hover"}`}
									>
										{text[aud]}
									</button>
								))}
							</div>
							<nav aria-label={text.categoriesLabel}>
								<div className="font-[var(--font-chinese)] text-[length:var(--text-lg)] font-bold text-hk-heading px-4 max-[1024px]:w-full">
									{text.categoriesTitle}
								</div>
								<div className="w-full h-[1px] bg-[rgba(86,86,86,0.15)] max-[1024px]:w-full"></div>
								<div className="flex flex-col gap-2 max-[1024px]:flex-row max-[1024px]:flex-wrap max-[1024px]:gap-1">
									{visibleCategories.map((cat) => (
										<button
											key={`faqcat-${cat.id}`}
											className={`flex items-center gap-3 w-full h-12 px-4 border-none rounded-[14px] bg-transparent text-hk-body font-[var(--font-chinese)] text-[length:var(--text-lg)] font-normal cursor-pointer transition-all duration-200 text-left hover:bg-hk-surface-glass-hover max-[1024px]:w-auto max-[1024px]:h-auto max-[1024px]:p-[8px_14px] max-[1024px]:text-[0.9375rem] max-[768px]:text-[length:var(--text-sm)] max-[768px]:p-[6px_12px] ${activeFaqCategory === cat.id ? "bg-hk-surface-glass-active text-hk-primary font-bold" : ""}`}
											type="button"
											onClick={() => setActiveFaqCategory(cat.id)}
										>
											<span
												className={`flex items-center justify-center shrink-0 w-6 h-6 [&_svg]:stroke-hk-body ${activeFaqCategory === cat.id ? "[&_svg]:stroke-hk-primary" : ""}`}
											>
												<ContentIcon icon={cat.icon} />
											</span>
											<span className="flex-1">{cat.name}</span>
										</button>
									))}
								</div>
							</nav>
							<div className="bg-hk-surface-card border border-hk-border-soft rounded-[var(--radius-lg)] p-6 shadow-hk-card flex flex-col gap-2 max-[1024px]:w-full max-[1024px]:flex-row max-[1024px]:items-center max-[1024px]:gap-3 max-[480px]:flex-col">
								<p className="font-[var(--font-chinese)] text-[length:var(--text-base)] font-bold text-hk-heading m-0">
									{text.supportTitle}
								</p>
								<p className="font-[var(--font-chinese)] text-[length:var(--text-sm)] font-normal text-hk-body m-0">
									{text.supportBody}
								</p>
								<Link
									href="/contact"
									className="hk-cta-primary w-full p-[7px_0] bg-hk-primary text-hk-inverse font-[var(--font-chinese)] text-[length:var(--text-sm)] font-bold border-none rounded-[10px] cursor-pointer text-center transition-[filter,background-color] duration-200 hover:brightness-110 max-[1024px]:w-auto max-[1024px]:p-[7px_24px] max-[1024px]:whitespace-nowrap max-[480px]:w-full"
								>
									{text.supportAction}
								</Link>
							</div>
						</aside>
					</div>

					<div ref={contentRef} className="flex flex-col gap-9">
						{visibleCategories.map((cat) => {
							const isActive = activeFaqCategory === cat.id;
							return (
								<div
									key={`faqsec-${cat.id}`}
									data-faq-cat={cat.id}
									style={{ display: isActive ? undefined : "none" }}
								>
									<div className="flex items-center gap-3 mb-6">
										<div className="w-9 h-9 rounded-[10px] bg-[var(--color-primary)] flex items-center justify-center shrink-0">
											<ContentIcon icon={cat.icon} stroke="white" />
										</div>
										<h3 className="font-[var(--font-chinese)] text-[length:var(--text-2xl)] font-bold leading-8 text-[var(--ink-body)] m-0 max-[768px]:text-[length:var(--text-xl)]">
											{cat.name}
										</h3>
									</div>
									<div className="flex flex-col gap-4 [perspective:1400px]">
										{cat.items.map((item, itemIdx) => (
											<ExpandableCard
												key={`fqi-${cat.id}-${item.id}`}
												id={`faq-${cat.id}-${itemIdx}`}
												title={item.q}
												body={item.a}
												note={item.note}
												steps={item.steps}
												labels={labels}
												gsapRef={gsapRef}
												reducedMotion={reducedMotion}
											/>
										))}
									</div>
								</div>
							);
						})}
					</div>
				</div>
			</div>
		</section>
	);
}
