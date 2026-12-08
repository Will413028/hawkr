import { expect, type Page, type Route, test } from "@playwright/test";
import { fulfillConnectError, GET_SESSION_URL } from "./helpers/mock-gateway";
import { gotoStreamed } from "./helpers/streamed-navigation";

const MARKET_WIDTHS = [375, 768, 900, 1120, 1280, 1440, 1920, 2560];
const STOREFRONT_WIDTHS = [375, 900, 1280, 1920];

const GRID = "[data-masonry-grid]";
const PROBE = "[data-masonry-probe]";

const CARD = `${GRID} > *:not(${PROBE})`;
const HYDRATION_BUNDLE = "**/_next/static/chunks/**/*.js";
const abortRoute = (route: Route) => route.abort();

const STOREFRONT_RENDERED = '[data-hk-page-content-ready="seller-storefront"]';

interface GridGeometry {
	containerWidth: number;

	columns: number;

	offsets: number[];
	cardWidth: number;
	cardCount: number;
	measured: boolean;

	tracks: number[];
	gap: number;
}

async function readGrid(page: Page): Promise<GridGeometry | null> {
	return page.evaluate(
		({ gridSelector, probeSelector }) => {
			const grid = document.querySelector<HTMLElement>(gridSelector);
			if (!grid) return null;
			const probe = grid.querySelector<HTMLElement>(probeSelector);
			const cards = Array.from(grid.children).filter(
				(child) => child !== probe,
			) as HTMLElement[];
			if (cards.length === 0) return null;
			const rects = cards.map((card) => card.getBoundingClientRect());
			const offsets = [...new Set(rects.map((r) => Math.round(r.x)))].sort(
				(a, b) => a - b,
			);
			const probeStyle = probe ? getComputedStyle(probe) : null;
			const tracks = (probeStyle?.gridTemplateColumns ?? "")
				.trim()
				.split(/\s+/)
				.map((value) => Number.parseFloat(value))
				.filter((value) => Number.isFinite(value));
			const gap = Number.parseFloat(probeStyle?.columnGap ?? "");
			return {
				containerWidth: grid.clientWidth,
				columns: offsets.length,
				offsets,
				cardWidth: Math.round(rects[0].width),
				cardCount: cards.length,
				measured: getComputedStyle(grid).display !== "grid",
				tracks,
				gap: Number.isFinite(gap) ? gap : 0,
			};
		},
		{ gridSelector: GRID, probeSelector: PROBE },
	);
}

async function waitForStableCardCount(page: Page) {
	let previous = -1;
	await expect
		.poll(
			async () => {
				const count = await page.locator(CARD).count();
				const stable = count > 0 && count === previous;
				previous = count;
				return stable;
			},
			{ timeout: 20_000, intervals: [250] },
		)
		.toBe(true);
}

const blankSlate = (page: Page) =>
	page.goto("about:blank", { timeout: 30_000 });

async function landOn(
	page: Page,
	route: string,
	width: number,
	rendered?: string,
) {
	await gotoStreamed(page, route, { timeout: 30_000 });
	expect(
		new URL(page.url()).pathname,
		`${route} @${width}: the navigation did not land on the route being graded (ended on ${page.url()}) — every number read after this would describe a different page`,
	).toBe(route);
	if (!rendered) return;
	await expect(
		page.locator(rendered),
		`${route} @${width}: the route answered, but its content subtree is absent (${rendered} never appeared) — this is a not-found/error shell, not the storefront this suite grades. Nothing below this line would be measuring the layout.`,
	).toHaveCount(1, { timeout: 10_000 });
}

async function guestSession(page: Page) {
	await page.route(GET_SESSION_URL, async (route) => {
		await fulfillConnectError(route, "unauthenticated", "guest");
	});
}

async function readFallbackGeometry(
	page: Page,
	route: string,
	width: number,
	rendered?: string,
): Promise<GridGeometry | null> {
	await page.setViewportSize({ width, height: 1080 });
	await guestSession(page);
	await blankSlate(page);
	await page.route(HYDRATION_BUNDLE, abortRoute);
	try {
		await landOn(page, route, width, rendered);
		await waitForStableCardCount(page);
		const geometry = await readGrid(page);
		expect(
			geometry,
			`${route} @${width}: no fallback grid rendered`,
		).not.toBeNull();
		expect(
			geometry?.measured,
			`${route} @${width}: expected the pre-hydration CSS grid, got the measured layout`,
		).toBe(false);
		return geometry;
	} finally {
		await page.unroute(HYDRATION_BUNDLE, abortRoute);
	}
}

async function readSettledGeometry(
	page: Page,
	route: string,
	width: number,
	rendered?: string,
): Promise<GridGeometry | null> {
	await page.setViewportSize({ width, height: 1080 });
	await guestSession(page);
	await blankSlate(page);
	await landOn(page, route, width, rendered);
	await waitForStableCardCount(page);
	await expect
		.poll(async () => (await readGrid(page))?.measured, { timeout: 20_000 })
		.toBe(true);
	return readGrid(page);
}

async function discoverStorefront(page: Page): Promise<string> {
	await gotoStreamed(page, "/market/products", {
		timeout: 30_000,
	});
	await page.waitForSelector(CARD, { timeout: 20_000 });
	const href = await page.evaluate((cardSelector) => {
		for (const card of document.querySelectorAll(cardSelector)) {
			const link = Array.from(
				card.querySelectorAll<HTMLAnchorElement>('a[href^="/sellers/"]'),
			).find((anchor) =>
				/^\/sellers\/[^/]+$/.test(anchor.getAttribute("href") ?? ""),
			);
			if (link) return link.getAttribute("href");
		}
		return null;
	}, CARD);
	expect(
		href,
		"no storefront link inside a market product card to build a fixture from",
	).not.toBeNull();
	return href as string;
}

function onlyOneProject() {
	test.skip(
		test.info().project.name !== "chromium",
		"width matrix is project-independent; one project is enough",
	);
}

test.describe("masonry column parity (#423)", { tag: ["@ui", "@live"] }, () => {
	for (const width of MARKET_WIDTHS) {
		test(`/market/products @${width}: fallback and settled agree`, async ({
			page,
		}) => {
			onlyOneProject();
			const fallback = await readFallbackGeometry(
				page,
				"/market/products",
				width,
			);
			const settled = await readSettledGeometry(
				page,
				"/market/products",
				width,
			);
			assertParity("/market/products", width, fallback, settled);
		});
	}

	test("storefront: fallback and settled agree across widths", async ({
		page,
	}) => {
		onlyOneProject();
		test.slow();
		const route = await discoverStorefront(page);
		for (const width of STOREFRONT_WIDTHS) {
			const fallback = await readFallbackGeometry(
				page,
				route,
				width,
				STOREFRONT_RENDERED,
			);
			const settled = await readSettledGeometry(
				page,
				route,
				width,
				STOREFRONT_RENDERED,
			);
			assertParity(route, width, fallback, settled);
		}
	});
});

function assertParity(
	route: string,
	width: number,
	fallback: GridGeometry | null,
	settled: GridGeometry | null,
) {
	expect(fallback, `${route} @${width}: no fallback geometry`).not.toBeNull();
	expect(settled, `${route} @${width}: no settled geometry`).not.toBeNull();
	if (!fallback || !settled) return;

	const context = `${route} @${width} (container ${settled.containerWidth}px)`;

	expect(
		settled.cardCount,
		`${context}: SSR rendered ${fallback.cardCount} cards and the hydrated page shows ${settled.cardCount} — a card appearing or disappearing, not a column change`,
	).toBe(fallback.cardCount);

	expect(
		settled.columns,
		`${context}: column count changed on hydration — fallback ${fallback.columns} (${fallback.cardWidth}px cards), settled ${settled.columns} (${settled.cardWidth}px cards). That is the #423 shift.`,
	).toBe(fallback.columns);
	expect(
		settled.cardWidth,
		`${context}: card width changed on hydration (${fallback.cardWidth}px -> ${settled.cardWidth}px)`,
	).toBe(fallback.cardWidth);
	expect(
		settled.offsets,
		`${context}: cards landed at different column offsets after hydration`,
	).toEqual(fallback.offsets);

	expect(
		settled.columns,
		`${context}: the CSS resolved ${settled.tracks.length} tracks and there are ${settled.cardCount} cards, but the cards occupy ${settled.columns} columns — something other than the grid declaration decided the layout`,
	).toBe(Math.min(settled.tracks.length, settled.cardCount));

	const expectedOffsets = settled.offsets.map(
		(_, index) =>
			settled.offsets[0] +
			settled.tracks
				.slice(0, index)
				.reduce((sum, track) => sum + track + settled.gap, 0),
	);
	const drift = settled.offsets.map((offset, index) =>
		Math.abs(offset - expectedOffsets[index]),
	);
	expect(
		Math.max(...drift) <= 1,
		`${context}: card offsets ${settled.offsets.join(", ")} do not line up with the resolved tracks ${settled.tracks.join(" ")} (gap ${settled.gap}); expected ${expectedOffsets.map((value) => Math.round(value)).join(", ")}`,
	).toBe(true);
}
