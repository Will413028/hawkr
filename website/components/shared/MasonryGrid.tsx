"use client";

import * as React from "react";

export interface MasonryBreakpoint {
	maxWidth: number;

	track: string;
	gap: number;
}

interface MasonryGridProps<T> {
	items: T[];
	getKey: (item: T, index: number) => string | number;
	renderItem: (item: T, index: number) => React.ReactNode;
	className?: string;

	breakpoints?: MasonryBreakpoint[];
}

interface Position {
	x: number;
	y: number;
	w: number;
}

export interface MasonryPlanInput<K> {
	entries: Array<{ key: K; height: number; index: number }>;
	columns: number;
	colWidth: number;
	gap: number;

	previous: Map<K, number> | null;

	adoptFallbackOrder: boolean;
}

export function planMasonryLayout<K>({
	entries,
	columns,
	colWidth,
	gap,
	previous,
	adoptFallbackOrder,
}: MasonryPlanInput<K>): {
	positions: Map<K, Position>;
	assignment: Map<K, number>;
	height: number;
} {
	const colHeights = new Array<number>(columns).fill(0);
	const positions = new Map<K, Position>();
	const assignment = new Map<K, number>();

	for (const entry of entries) {
		let column = previous?.get(entry.key);
		if (column === undefined || column >= columns) {
			if (adoptFallbackOrder) {
				column = entry.index % columns;
			} else {
				column = 0;
				for (let i = 1; i < columns; i++) {
					if (colHeights[i] < colHeights[column]) column = i;
				}
			}
		}
		assignment.set(entry.key, column);
		positions.set(entry.key, {
			x: column * (colWidth + gap),
			y: colHeights[column],
			w: colWidth,
		});
		colHeights[column] += entry.height + gap;
	}

	return {
		positions,
		assignment,
		height: Math.max(0, Math.max(...colHeights, 0) - gap),
	};
}

const DEFAULT_BREAKPOINTS: MasonryBreakpoint[] = [
	{ maxWidth: 840, track: "repeat(3, minmax(0, 1fr))", gap: 8 },
	{ maxWidth: 1120, track: "repeat(2, minmax(0, 1fr))", gap: 18 },
	{
		maxWidth: Number.POSITIVE_INFINITY,
		track: "repeat(3, minmax(0, 1fr))",
		gap: 18,
	},
];

function pickBreakpoint(
	width: number,
	table: MasonryBreakpoint[],
): MasonryBreakpoint {
	return table.find((b) => width <= b.maxWidth) ?? table[table.length - 1];
}

export interface MasonryTrackGeometry {
	columns: number;
	colWidth: number;
	gap: number;

	tracks: number[];
}

export function readTrackGeometry(
	probe: HTMLElement | null,
	getComputed: (el: HTMLElement) => CSSStyleDeclaration = (el) =>
		window.getComputedStyle(el),
): MasonryTrackGeometry | null {
	if (!probe) return null;
	const style = getComputed(probe);
	const template = style.gridTemplateColumns;
	if (!template || template === "none") return null;
	const tracks = template
		.trim()
		.split(/\s+/)
		.map((value) => Number.parseFloat(value))
		.filter((value) => Number.isFinite(value));
	if (tracks.length === 0) return null;
	const gap = Number.parseFloat(style.columnGap);
	return {
		columns: tracks.length,
		colWidth: tracks[0],
		gap: Number.isFinite(gap) ? gap : 0,
		tracks,
	};
}

export default function MasonryGrid<T>({
	items,
	getKey,
	renderItem,
	className,
	breakpoints = DEFAULT_BREAKPOINTS,
}: MasonryGridProps<T>) {
	const containerRef = React.useRef<HTMLDivElement>(null);
	const probeRef = React.useRef<HTMLDivElement>(null);
	const itemElsRef = React.useRef(new Map<string | number, HTMLDivElement>());
	const fallbackVars = React.useMemo(() => {
		const at = (maxWidth: number) =>
			breakpoints.find((entry) => entry.maxWidth === maxWidth) ??
			pickBreakpoint(maxWidth, breakpoints);
		const wide = breakpoints[breakpoints.length - 1];
		const xs = at(360);
		const sm = at(680);
		const md = at(840);
		const lg = at(1120);
		return {
			"--masonry-track-xs": xs.track,
			"--masonry-gap-xs": `${xs.gap}px`,
			"--masonry-track-sm": sm.track,
			"--masonry-gap-sm": `${sm.gap}px`,
			"--masonry-track-md": md.track,
			"--masonry-gap-md": `${md.gap}px`,
			"--masonry-track-lg": lg.track,
			"--masonry-gap-lg": `${lg.gap}px`,
			"--masonry-track-wide": wide.track,
			"--masonry-gap-wide": `${wide.gap}px`,
		} as React.CSSProperties;
	}, [breakpoints]);

	const getKeyRef = React.useRef(getKey);
	getKeyRef.current = getKey;

	const [layout, setLayout] = React.useState<{
		height: number;
		colWidth: number;
		positions: Map<string | number, Position>;
	}>(() => ({ height: 0, colWidth: 0, positions: new Map() }));

	const assignmentRef = React.useRef<{
		columns: number;
		byKey: Map<string | number, number>;
	}>({ columns: 0, byKey: new Map() });

	const measuredOnceRef = React.useRef(false);

	const recompute = React.useCallback(() => {
		const container = containerRef.current;
		if (!container) return;
		if (container.clientWidth <= 0) return;
		const geometry = readTrackGeometry(probeRef.current);
		if (!geometry) return;
		const { columns, colWidth, gap } = geometry;

		const localGetKey = getKeyRef.current;

		const entries: MasonryPlanInput<string | number>["entries"] = [];
		for (let index = 0; index < items.length; index++) {
			const key = localGetKey(items[index], index);
			const el = itemElsRef.current.get(key);
			if (!el) continue;
			entries.push({ key, height: el.offsetHeight, index });
		}

		const { positions, assignment, height } = planMasonryLayout({
			entries,
			columns,
			colWidth,
			gap,
			previous:
				assignmentRef.current.columns === columns
					? assignmentRef.current.byKey
					: null,
			adoptFallbackOrder: !measuredOnceRef.current,
		});

		assignmentRef.current = { columns, byKey: assignment };
		measuredOnceRef.current = true;
		setLayout({ height, colWidth, positions });
	}, [items]);

	React.useLayoutEffect(() => {
		recompute();
	}, [recompute]);

	React.useEffect(() => {
		const container = containerRef.current;
		if (!container) return;
		const ro = new ResizeObserver(() => recompute());
		ro.observe(container);
		if (probeRef.current) ro.observe(probeRef.current);
		for (const el of itemElsRef.current.values()) ro.observe(el);
		window.addEventListener("resize", recompute);
		return () => {
			ro.disconnect();
			window.removeEventListener("resize", recompute);
		};
	}, [recompute]);

	const measured = layout.positions.size > 0;

	return (
		<div
			ref={containerRef}
			className={className}
			data-masonry-grid
			style={
				measured
					? {
							...fallbackVars,
							position: "relative",
							height: layout.height || undefined,
						}
					: {
							...fallbackVars,
							position: "relative",
							display: "grid",
							gridTemplateColumns: "var(--masonry-fallback-track)",
							gap: "var(--masonry-fallback-gap)",
							alignItems: "start",
						}
			}
		>
			<div
				ref={probeRef}
				data-masonry-probe
				aria-hidden="true"
				style={{
					position: "absolute",
					left: 0,
					right: 0,
					top: 0,
					height: 0,
					display: "grid",
					gridTemplateColumns: "var(--masonry-fallback-track)",
					gap: "var(--masonry-fallback-gap)",
					pointerEvents: "none",
				}}
			/>
			{items.map((item, index) => {
				const key = getKey(item, index);
				const pos = layout.positions.get(key);
				return (
					<div
						key={key}
						ref={(el) => {
							if (el) itemElsRef.current.set(key, el);
							else itemElsRef.current.delete(key);
						}}
						style={
							measured
								? {
										position: "absolute",
										left: pos ? `${pos.x}px` : 0,
										top: pos ? `${pos.y}px` : 0,
										width: pos ? `${pos.w}px` : `${layout.colWidth || 0}px`,
										visibility: pos ? "visible" : "hidden",
									}
								: undefined
						}
					>
						{renderItem(item, index)}
					</div>
				);
			})}
		</div>
	);
}
