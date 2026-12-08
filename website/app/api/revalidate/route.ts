import { revalidateTag } from "next/cache";
import { type NextRequest, NextResponse } from "next/server";
import {
	applyRevalidation,
	isRevalidationSecretAuthorized,
	MAX_REVALIDATION_BODY_BYTES,
	parseRevalidateRequest,
} from "@/lib/api/revalidate-request";

export async function POST(req: NextRequest) {
	const secretHeader = req.headers.get("x-revalidate-secret");
	const expectedSecret = process.env.REVALIDATE_SECRET;
	if (!isRevalidationSecretAuthorized(secretHeader, expectedSecret)) {
		return NextResponse.json(
			{ code: 401, message: "unauthorized" },
			{ status: 401 },
		);
	}

	const declaredLength = Number(req.headers.get("content-length"));
	if (
		Number.isFinite(declaredLength) &&
		declaredLength > MAX_REVALIDATION_BODY_BYTES
	) {
		return NextResponse.json(
			{ code: 413, message: "payload too large" },
			{ status: 413 },
		);
	}
	const rawBody = await req.text().catch(() => "");
	if (
		new TextEncoder().encode(rawBody).byteLength > MAX_REVALIDATION_BODY_BYTES
	) {
		return NextResponse.json(
			{ code: 413, message: "payload too large" },
			{ status: 413 },
		);
	}
	let body: unknown = null;
	try {
		body = rawBody ? JSON.parse(rawBody) : null;
	} catch {}
	const result = parseRevalidateRequest(secretHeader, body, expectedSecret);
	if (!result.ok) {
		return NextResponse.json(
			{ code: result.status, message: result.error },
			{ status: result.status },
		);
	}
	try {
		applyRevalidation(result.tags, revalidateTag);
	} catch {
		return NextResponse.json(
			{ code: 500, message: "revalidation failed" },
			{ status: 500 },
		);
	}
	return NextResponse.json({
		code: 0,
		message: "success",
		data: {
			revalidated: result.tags,
			...(result.eventId ? { eventId: result.eventId } : {}),
		},
	});
}
