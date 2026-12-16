import type { MasonryBreakpoint } from "@/components/shared/MasonryGrid";

export const MARKET_PRODUCT_GRID_BREAKPOINTS: MasonryBreakpoint[] = [
	{ maxWidth: 360, track: "repeat(1, minmax(0, 1fr))", gap: 12 },
	{ maxWidth: 680, track: "repeat(2, minmax(0, 1fr))", gap: 12 },
	{ maxWidth: 840, track: "repeat(3, minmax(0, 1fr))", gap: 12 },
	{ maxWidth: 1120, track: "repeat(auto-fill, minmax(234px, 1fr))", gap: 18 },
	{
		maxWidth: Number.POSITIVE_INFINITY,
		track: "repeat(auto-fill, minmax(246px, 1fr))",
		gap: 18,
	},
];
