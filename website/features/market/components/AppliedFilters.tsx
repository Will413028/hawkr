"use client";

import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import {
	formatPriceFilterRange,
	type PriceFilterRange,
	usePriceFilterCurrency,
} from "@/lib/market/price-filter-currency";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

interface ValueChip {
	key: string;
	kind: "keyword" | "category" | "price" | "hashtag";

	label?: string;

	value: string;

	priceRange?: PriceFilterRange;

	crumb?: string;

	href: string;
	ariaLabel: string;
}

interface OnSaleChip {
	key: string;
	kind: "onSale";
	href: string;
}

export type AppliedChip = ValueChip | OnSaleChip;

interface AppliedFiltersProps {
	chips: AppliedChip[];
	clearAllHref: string;
}

export default function AppliedFilters({
	chips,
	clearAllHref,
}: AppliedFiltersProps) {
	const t = useTranslations("market.filters");
	const reduceMotion = useReducedMotion();
	const router = useObservedRouter("market_applied_filters");
	const priceCurrency = usePriceFilterCurrency();
	const hasChips = chips.length > 0;

	const ease = [0.16, 1, 0.3, 1] as const;

	return (
		<AnimatePresence initial={false}>
			{hasChips ? (
				<motion.div
					key="applied"
					layout={reduceMotion ? false : "position"}
					initial={
						reduceMotion ? false : { height: 0, opacity: 0, marginBottom: -24 }
					}
					animate={{ height: "auto", opacity: 1, marginBottom: 0 }}
					exit={
						reduceMotion
							? { opacity: 0 }
							: { height: 0, opacity: 0, marginBottom: -24 }
					}
					transition={{ duration: reduceMotion ? 0 : 0.24, ease }}
					style={{ overflow: "hidden" }}
				>
					<section
						className="market-list-sidebar__applied"
						aria-label="已選的篩選"
					>
						<header className="market-list-sidebar__applied-head">
							<h2>已選篩選</h2>
							<button
								type="button"
								className="market-list-sidebar__applied-clear"
								onClick={() => {
									router.replace(clearAllHref, { scroll: false });
									router.refresh();
								}}
							>
								清除全部
							</button>
						</header>
						<ul className="market-list-sidebar__applied-list">
							<AnimatePresence initial={false} mode="popLayout">
								{chips.map((chip) => (
									<motion.li
										key={chip.key}
										layout={!reduceMotion}
										initial={reduceMotion ? false : { opacity: 0, scale: 0.85 }}
										animate={{ opacity: 1, scale: 1 }}
										exit={
											reduceMotion
												? { opacity: 0 }
												: { opacity: 0, scale: 0.85 }
										}
										transition={{ duration: reduceMotion ? 0 : 0.18, ease }}
									>
										<Link
											className="market-list-sidebar__chip"
											href={chip.href}
											scroll={false}
											aria-label={
												chip.kind === "onSale"
													? t("removeOnSale")
													: chip.ariaLabel
											}
										>
											{chip.kind !== "onSale" && chip.label ? (
												<span className="market-list-sidebar__chip-label">
													{chip.label}
												</span>
											) : null}
											<span className="market-list-sidebar__chip-value">
												{chip.kind === "onSale" ? (
													t("onSaleOnly")
												) : chip.kind === "category" && chip.crumb ? (
													<>
														<span className="market-list-sidebar__chip-crumb">
															{chip.crumb}
														</span>
														<span
															className="market-list-sidebar__chip-sep"
															aria-hidden="true"
														>
															›
														</span>
														{chip.value}
													</>
												) : chip.kind === "hashtag" ? (
													`#${chip.value}`
												) : chip.kind === "price" && chip.priceRange ? (
													formatPriceFilterRange(chip.priceRange, priceCurrency)
												) : (
													chip.value
												)}
											</span>
											<span aria-hidden="true">×</span>
										</Link>
									</motion.li>
								))}
							</AnimatePresence>
						</ul>
					</section>
				</motion.div>
			) : null}
		</AnimatePresence>
	);
}
