import { connection } from "next/server";

export async function GET() {
	await connection();
	return Response.json(
		{
			code: 0,
			message: "success",
			data: {
				buildId: process.env.VERCEL_DEPLOYMENT_ID ?? "unknown",
				servedAt: new Date().toISOString(),
			},
		},
		{ headers: { "cache-control": "no-store" } },
	);
}
