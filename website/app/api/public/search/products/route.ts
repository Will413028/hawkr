import { searchProducts } from "@/lib/catalog/public";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import { requestLocale } from "@/lib/intl/request-locale";
import {
	clampSearchQuery,
	type SearchProductsBffResponse,
} from "@/lib/search/bff";

const RELATED_CAP = 8;
const DEFAULT_PAGE_SIZE = 6;
const MAX_PAGE_SIZE = 12;

function pageSizeOf(raw: string | null): number {
	const n = Number(raw || DEFAULT_PAGE_SIZE);
	return Number.isFinite(n)
		? Math.min(Math.max(Math.trunc(n), 1), MAX_PAGE_SIZE)
		: DEFAULT_PAGE_SIZE;
}

export async function GET(request: Request) {
	const params = new URL(request.url).searchParams;
	const q = clampSearchQuery(params.get("q") ?? "");
	if (!q) {
		return Response.json({
			items: [],
			total: 0,
			totalIsLowerBound: false,
		} satisfies SearchProductsBffResponse);
	}
	const transport = {
		locale: requestLocale(params),
		visitorIp: getVisitorIp(request) ?? undefined,
		signal: request.signal,
	};

	let result: Awaited<ReturnType<typeof searchProducts>>;
	try {
		result = await searchProducts(
			{ query: q, pageSize: pageSizeOf(params.get("page_size")) },
			transport,
		);
	} catch {
		return Response.json(
			{ error: "product search unavailable" },
			{ status: 502, headers: { "cache-control": "no-store" } },
		);
	}

	const items = [...result.items];
	const seen = new Set(items.map((p) => p.id));
	const topCategoryId = result.items.find((p) => p.categoryId)?.categoryId;
	if (topCategoryId && items.length < RELATED_CAP && !request.signal.aborted) {
		try {
			const related = await searchProducts(
				{ filter: { categoryIds: [topCategoryId] }, pageSize: RELATED_CAP },
				transport,
			);
			for (const p of related.items) {
				if (seen.has(p.id)) continue;
				seen.add(p.id);
				items.push(p);
				if (items.length >= RELATED_CAP) break;
			}
		} catch {}
	}

	return Response.json(
		{
			items,
			total: result.total,
			totalIsLowerBound: result.totalIsLowerBound,
		} satisfies SearchProductsBffResponse,
		{ headers: { "cache-control": "public, max-age=20" } },
	);
}
