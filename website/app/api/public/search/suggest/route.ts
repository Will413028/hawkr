import { suggestProductNames } from "@/lib/catalog/public";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import { requestLocale } from "@/lib/intl/request-locale";
import {
	clampSearchQuery,
	type SearchSuggestBffResponse,
} from "@/lib/search/bff";

const MAX_SUGGESTIONS = 10;

export async function GET(request: Request) {
	const params = new URL(request.url).searchParams;
	const q = clampSearchQuery(params.get("q") ?? "");
	if (!q) {
		return Response.json({
			suggestions: [],
		} satisfies SearchSuggestBffResponse);
	}
	let names: string[];
	try {
		names = await suggestProductNames(q, MAX_SUGGESTIONS, {
			locale: requestLocale(params),
			visitorIp: getVisitorIp(request) ?? undefined,
			signal: request.signal,
		});
	} catch {
		return Response.json(
			{ error: "search suggestions unavailable" },
			{ status: 502, headers: { "cache-control": "no-store" } },
		);
	}
	const seen = new Set<string>();
	const suggestions = names.flatMap((name) => {
		const trimmed = name.trim();
		if (!trimmed || seen.has(trimmed)) return [];
		seen.add(trimmed);
		return [trimmed];
	});
	return Response.json({ suggestions } satisfies SearchSuggestBffResponse, {
		headers: { "cache-control": "public, max-age=30" },
	});
}
