import { connection } from "next/server";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import { defaultLocale } from "@/lib/intl/locales";
import { fetchPostsPage } from "@/lib/posts/repo";

const FEED_REFRESH_DEADLINE_MS = 3_000;

function readRequest(url: string): { pageToken: string } | null {
	const params = new URL(url).searchParams;
	if (params.get("tab") !== "feed") return null;
	const pageToken = params.get("pageToken") ?? "";
	if (pageToken.length > 2048) return null;
	return { pageToken };
}

export async function GET(request: Request) {
	await connection();
	const input = readRequest(request.url);
	if (!input) {
		return Response.json(
			{ code: 400, message: "invalid tab page" },
			{
				status: 400,
				headers: { "cache-control": "private, no-store" },
			},
		);
	}

	try {
		const data = await fetchPostsPage({
			pageToken: input.pageToken,
			pageSize: 12,
			signal: AbortSignal.timeout(FEED_REFRESH_DEADLINE_MS),
			strict: true,
			locale: defaultLocale,
			visitorIp: getVisitorIp(request) ?? undefined,
		});
		return Response.json(
			{
				schemaVersion: "tab-page.v1",
				tab: "feed",
				data,
			},
			{
				headers: {
					"cache-control": "private, no-store",
					"x-content-type-options": "nosniff",
				},
			},
		);
	} catch {
		return Response.json(
			{ code: 503, message: "tab refresh unavailable" },
			{
				status: 503,
				headers: {
					"cache-control": "private, no-store",
					"retry-after": "10",
				},
			},
		);
	}
}
