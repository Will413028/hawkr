import { cacheLife, cacheTag, revalidateTag } from "next/cache";
import { connection, type NextRequest, NextResponse } from "next/server";
import { isRevalidationSecretAuthorized } from "@/lib/api/revalidate-request";
import {
	buildSentinelBody,
	buildSentinelEntry,
	CANARY_TAG,
	CANARY_TTL_SECONDS,
	SENTINEL_RESPONSE_HEADERS,
} from "@/lib/canary/sentinel";

async function readSentinelEntry() {
	"use cache";
	cacheTag(CANARY_TAG);
	cacheLife({
		revalidate: CANARY_TTL_SECONDS,
		expire: CANARY_TTL_SECONDS * 2,
	});
	return buildSentinelEntry(Date.now(), process.env.VERCEL_DEPLOYMENT_ID);
}

export async function GET() {
	await connection();
	const entry = await readSentinelEntry();
	return NextResponse.json(buildSentinelBody(entry, Date.now()), {
		headers: SENTINEL_RESPONSE_HEADERS,
	});
}

export async function POST(req: NextRequest) {
	if (
		!isRevalidationSecretAuthorized(
			req.headers.get("x-revalidate-secret"),
			process.env.REVALIDATE_SECRET,
		)
	) {
		return NextResponse.json(
			{ code: 401, message: "unauthorized" },
			{ status: 401, headers: SENTINEL_RESPONSE_HEADERS },
		);
	}
	try {
		revalidateTag(CANARY_TAG, { expire: 0 });
	} catch {
		return NextResponse.json(
			{ code: 500, message: "revalidation failed" },
			{ status: 500, headers: SENTINEL_RESPONSE_HEADERS },
		);
	}
	return NextResponse.json(
		{
			code: 0,
			message: "success",
			data: { tag: CANARY_TAG, purgedAt: Date.now() },
		},
		{ headers: SENTINEL_RESPONSE_HEADERS },
	);
}
