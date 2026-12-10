import { activeLocale } from "@/lib/intl/active-locale";

const TAB_DATA_WARM_TTL_MS = 30 * 1000;
const TAB_DATA_WARM_DEADLINE_MS = 4_500;

const DATA_WARM_TAB_BY_ROUTE = {
	"/market/products": "market",
	"/search": "search",
} as const;

const dataWarmEntries = new Map<
	string,
	{ promise: Promise<void>; expiresAt: number }
>();

export function preloadMainTabData(href: string): Promise<void> {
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
	const locale = activeLocale();
	const promise = fetch(
		`/api/public/tab-bootstrap/v1/warm?tab=${encodeURIComponent(tab)}&locale=${encodeURIComponent(locale)}`,
		{
			method: "GET",
			credentials: "omit",
			cache: "no-store",
			headers: { accept: "application/json" },
			signal: controller.signal,
		},
	)
		.then((response) => {
			if (!response.ok)
				throw new Error(`tab data warm failed (${response.status})`);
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
