import type { APIRequestContext, Page } from "@playwright/test";
import { canonicalSellerSegment } from "../e2e/helpers/canonical-seller";
import {
	catalogProducts,
	postSearchProducts,
} from "../e2e/helpers/catalog-fixtures";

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

export function extractLiveEntityId(
	body: unknown,
	kind: "product" | "seller",
): string | null {
	const [record] = catalogProducts(body);
	const id = kind === "product" ? record?.productId : record?.storeId;
	return id || null;
}

export async function discoverLiveEntity(
	request: APIRequestContext,
	kind: "product" | "seller",
): Promise<string | null> {
	const res = await postSearchProducts(request, 1).catch(() => null);
	if (!res?.ok()) return null;
	return extractLiveEntityId(await res.json().catch(() => ({})), kind);
}

export async function resolveSellerCanonicalId(
	request: APIRequestContext,
	id: string,
): Promise<string> {
	return (await canonicalSellerSegment(request, id).catch(() => null)) ?? id;
}
