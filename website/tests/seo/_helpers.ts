import type { APIRequestContext, Page } from "@playwright/test";

export async function parseJsonLd(
	page: Page,
): Promise<Record<string, unknown>[]> {
	const blobs = await page
		.locator('script[type="application/ld+json"]')
		.allTextContents();
	const out: Record<string, unknown>[] = [];
	for (const raw of blobs) {
		const parsed = JSON.parse(raw.replace(/\\u003c/g, "<"));
		for (const obj of Array.isArray(parsed) ? parsed : [parsed]) {
			out.push(obj as Record<string, unknown>);
		}
	}
	return out;
}

export function jsonLdTypes(objects: Record<string, unknown>[]): Set<string> {
	const types = new Set<string>();
	for (const o of objects) {
		const t = o["@type"];
		if (typeof t === "string") types.add(t);
		else if (Array.isArray(t)) for (const x of t) types.add(String(x));
	}
	return types;
}

export function parseJsonLdFromHtml(html: string): Record<string, unknown>[] {
	const out: Record<string, unknown>[] = [];
	const re = /<script type="application\/ld\+json">([\s\S]*?)<\/script>/g;
	for (const m of html.matchAll(re)) {
		const parsed = JSON.parse(m[1].replace(/\\u003c/g, "<"));
		for (const obj of Array.isArray(parsed) ? parsed : [parsed]) {
			out.push(obj as Record<string, unknown>);
		}
	}
	return out;
}

export function h1CountInHtml(html: string): number {
	return (html.match(/<h1[\s/>]/g) ?? []).length;
}

export function canonicalFromHtml(html: string): string | null {
	for (const tag of html.match(/<link\b[^>]*>/gi) ?? []) {
		if (/rel="canonical"/i.test(tag)) {
			const href = tag.match(/href="([^"]*)"/i);
			return href ? href[1] : null;
		}
	}
	return null;
}

export function metaFromHtml(html: string, key: string): string | null {
	for (const tag of html.match(/<meta\b[^>]*>/gi) ?? []) {
		if (!new RegExp(`(?:property|name)="${key}"`, "i").test(tag)) continue;
		const content = tag.match(/content="([^"]*)"/i);
		if (content) return decodeEntities(content[1]);
	}
	return null;
}

export function titleFromHtml(html: string): string | null {
	const withoutSvg = html.replace(/<svg\b[\s\S]*?<\/svg>/gi, "");
	const m = withoutSvg.match(/<title[^>]*>([\s\S]*?)<\/title>/i);
	return m ? decodeEntities(m[1]) : null;
}

function decodeEntities(s: string): string {
	return s
		.replace(/&quot;/g, '"')
		.replace(/&#x27;|&#39;/g, "'")
		.replace(/&lt;/g, "<")
		.replace(/&gt;/g, ">")
		.replace(/&amp;/g, "&");
}

export function imgTagsMissingAlt(html: string): number[] {
	const tags = html.match(/<img\b[^>]*>/gi) ?? [];
	return tags
		.map((tag, i) => (/\salt=/i.test(tag) ? -1 : i))
		.filter((i) => i >= 0);
}

export async function getCanonical(page: Page): Promise<string | null> {
	const link = page.locator('link[rel="canonical"]');
	return (await link.count()) === 0 ? null : link.first().getAttribute("href");
}

export async function getRobotsMeta(page: Page): Promise<string | null> {
	const m = page.locator('meta[name="robots"]');
	return (await m.count()) === 0 ? null : m.first().getAttribute("content");
}

export async function h1Count(page: Page): Promise<number> {
	return page.locator("h1").count();
}

export async function getMetaDescription(page: Page): Promise<string | null> {
	const m = page.locator('meta[name="description"]');
	return (await m.count()) === 0 ? null : m.first().getAttribute("content");
}

type LiveEntityPayload = {
	data?: {
		records?: Array<{
			id?: unknown;

			storeId?: unknown;
		}>;
	};
};

export function extractLiveEntityId(
	json: LiveEntityPayload | null,
	kind: "product" | "seller",
): string | null {
	const rec = json?.data?.records?.[0];
	const id = kind === "product" ? rec?.id : rec?.storeId;
	return id == null ? null : String(id);
}

export const SEO_API_BASE =
	process.env.API_BASE_URL ?? "http://127.0.0.1:9/api/v1";

export async function discoverLiveEntity(
	request: APIRequestContext,
	kind: "product" | "seller",
): Promise<string | null> {
	const base = `${SEO_API_BASE}/public`;
	const url = `${base}/products?keyword=&page=1&page_size=1`;
	const res = await request.get(url).catch(() => null);
	if (!res?.ok()) return null;
	const json = (await res.json().catch(() => null)) as LiveEntityPayload | null;
	return extractLiveEntityId(json, kind);
}

export async function resolveSellerCanonicalId(
	request: APIRequestContext,
	id: string,
): Promise<string> {
	const base = `${SEO_API_BASE}/public`;
	const res = await request.get(`${base}/sellers/${id}`).catch(() => null);
	if (!res?.ok()) return id;
	const json = (await res.json().catch(() => null)) as {
		data?: { storeCode?: unknown };
	} | null;
	const storeCode = json?.data?.storeCode;
	return typeof storeCode === "string" && storeCode ? storeCode : id;
}
