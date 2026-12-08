import { getVisitorIp } from "@/lib/http/visitor-ip";
import { fetchSuggestions } from "@/lib/search/repo";

export async function GET(request: Request) {
	const q = new URL(request.url).searchParams.get("q")?.trim() ?? "";
	if (!q) return Response.json({ suggestions: [] });
	let suggestions: Awaited<ReturnType<typeof fetchSuggestions>>;
	try {
		suggestions = await fetchSuggestions(q, getVisitorIp(request), {
			strict: true,
			signal: request.signal,
		});
	} catch {
		return Response.json(
			{ error: "搜尋建議暫時無法載入" },
			{ status: 502, headers: { "cache-control": "no-store" } },
		);
	}
	return Response.json(
		{ suggestions },
		{ headers: { "cache-control": "public, max-age=30" } },
	);
}
