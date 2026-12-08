import type { ProductCard } from "@/lib/catalog/public";
import type { RecommendedStore } from "@/lib/discovery/recommended";
import { activeLocale } from "@/lib/intl/active-locale";
import type { CategoryGroup } from "@/lib/market/categoryGroups";
import type { PostsPage } from "@/lib/posts/repo";

export interface HomeTabBootstrapV1 {
	schemaVersion: "home.v3";
	hotProducts: ProductCard[];
	products: unknown;
	recommendedSellers: RecommendedStore[];
	posts: PostsPage;

	categoryGroups: CategoryGroup[];
}

export const HOME_TAB_BOOTSTRAP_FRESH_MS = 60 * 1000;
export const HOME_TAB_BOOTSTRAP_TTL_MS = 5 * 60 * 1000;

export const HOME_TAB_BOOTSTRAP_DEGRADED_FRESH_MS = 5 * 1000;
const TAB_DATA_WARM_TTL_MS = 30 * 1000;
const TAB_DATA_WARM_DEADLINE_MS = 4_500;

const RETAINABLE_DOMAINS = [
	"hotProducts",
	"products",
	"posts",
	"recommendedSellers",
	"categoryGroups",
] as const;
type RetainableDomain = (typeof RETAINABLE_DOMAINS)[number];

let memoryEntry:
	| {
			payload: HomeTabBootstrapV1;
			freshUntil: number;
			expiresAt: number;

			retainableUntil: number;
	  }
	| undefined;
let inFlight: Promise<HomeTabBootstrapV1> | undefined;
const dataWarmEntries = new Map<
	string,
	{ promise: Promise<void>; expiresAt: number }
>();

function readDegradedDomains(
	response: Response,
	payload: { degraded?: unknown },
): RetainableDomain[] {
	const labelled = new Set<string>(
		(Array.isArray(payload.degraded) ? payload.degraded : []).map(String),
	);
	const header = response.headers.get("x-bootstrap-degraded") ?? "";
	for (const name of header.split(",")) {
		const trimmed = name.trim();
		if (trimmed) labelled.add(trimmed);
	}
	return RETAINABLE_DOMAINS.filter((domain) => labelled.has(domain));
}

function carryForwardDegraded(
	payload: HomeTabBootstrapV1,
	previous: HomeTabBootstrapV1,
	degraded: readonly RetainableDomain[],
): HomeTabBootstrapV1 {
	const merged: HomeTabBootstrapV1 = { ...payload };
	const writable = merged as Record<RetainableDomain, unknown>;
	for (const domain of degraded) writable[domain] = previous[domain];
	return merged;
}

async function requestHomeTabBootstrap(): Promise<HomeTabBootstrapV1> {
	const response = await fetch("/api/public/tab-bootstrap/v1/home", {
		method: "GET",
		credentials: "omit",
		cache: "no-store",
		headers: { accept: "application/json" },
	});
	if (!response.ok) {
		throw new Error(`home bootstrap failed (${response.status})`);
	}
	const payload = (await response.json()) as Partial<HomeTabBootstrapV1> & {
		degraded?: unknown;
	};
	if (payload.schemaVersion !== "home.v3") {
		throw new Error("unsupported home bootstrap schema");
	}
	const validated = payload as HomeTabBootstrapV1;
	const now = Date.now();
	const degraded = readDegradedDomains(response, payload);
	const previous = memoryEntry;
	const isDegraded = degraded.length > 0;
	const retainable = Boolean(previous && previous.retainableUntil > now);
	const resolved =
		isDegraded && previous && retainable
			? carryForwardDegraded(validated, previous.payload, degraded)
			: validated;
	memoryEntry = {
		payload: resolved,
		freshUntil:
			now +
			(isDegraded
				? HOME_TAB_BOOTSTRAP_DEGRADED_FRESH_MS
				: HOME_TAB_BOOTSTRAP_FRESH_MS),
		expiresAt: now + HOME_TAB_BOOTSTRAP_TTL_MS,
		retainableUntil: isDegraded
			? (previous?.retainableUntil ?? 0)
			: now + HOME_TAB_BOOTSTRAP_TTL_MS,
	};
	return resolved;
}

function sharedHomeTabBootstrap(options?: {
	requireFresh?: boolean;
}): Promise<HomeTabBootstrapV1> {
	const now = Date.now();
	if (memoryEntry && memoryEntry.freshUntil > now) {
		return Promise.resolve(memoryEntry.payload);
	}
	if (!inFlight) {
		inFlight = requestHomeTabBootstrap().finally(() => {
			inFlight = undefined;
		});
	}
	if (memoryEntry && memoryEntry.expiresAt > now && !options?.requireFresh) {
		void inFlight.catch(() => undefined);
		return Promise.resolve(memoryEntry.payload);
	}
	return inFlight;
}

function abortError(signal: AbortSignal): unknown {
	return (
		signal.reason ??
		new DOMException("The operation was aborted.", "AbortError")
	);
}

function withCallerAbort<T>(
	promise: Promise<T>,
	signal?: AbortSignal,
): Promise<T> {
	if (!signal) return promise;
	if (signal.aborted) return Promise.reject(abortError(signal));
	return new Promise<T>((resolve, reject) => {
		const onAbort = () => reject(abortError(signal));
		signal.addEventListener("abort", onAbort, { once: true });
		void promise.then(resolve, reject).finally(() => {
			signal.removeEventListener("abort", onAbort);
		});
	});
}

export function fetchHomeTabBootstrap(
	signal?: AbortSignal,
): Promise<HomeTabBootstrapV1> {
	if (signal?.aborted) return Promise.reject(abortError(signal));
	return withCallerAbort(
		sharedHomeTabBootstrap({ requireFresh: true }),
		signal,
	);
}

export function preloadHomeTabBootstrap(): Promise<HomeTabBootstrapV1> {
	return sharedHomeTabBootstrap();
}

const DATA_WARM_TAB_BY_ROUTE = {
	"/market/products": "market",
	"/search": "search",
} as const;

export function preloadMainTabData(href: string): Promise<void> {
	if (href === "/") {
		return preloadHomeTabBootstrap().then(() => undefined);
	}
	const tab =
		DATA_WARM_TAB_BY_ROUTE[href as keyof typeof DATA_WARM_TAB_BY_ROUTE];
	if (!tab) return Promise.resolve();

	const now = Date.now();
	const existing = dataWarmEntries.get(href);
	if (existing && existing.expiresAt > now) return existing.promise;
	if (existing) dataWarmEntries.delete(href);

	const controller = new AbortController();
	const deadline = setTimeout(
		() => controller.abort(),
		TAB_DATA_WARM_DEADLINE_MS,
	);
	const promise = fetch(
		`/api/public/tab-bootstrap/v1/warm?tab=${encodeURIComponent(tab)}&locale=${activeLocale()}`,
		{
			method: "GET",
			credentials: "omit",
			cache: "no-store",
			headers: { accept: "application/json" },
			signal: controller.signal,
		},
	)
		.then((response) => {
			if (!response.ok) {
				throw new Error(`tab data warm failed (${response.status})`);
			}
		})
		.catch((error) => {
			dataWarmEntries.delete(href);
			throw error;
		})
		.finally(() => clearTimeout(deadline));

	dataWarmEntries.set(href, {
		promise,
		expiresAt: now + TAB_DATA_WARM_TTL_MS,
	});
	return promise;
}
