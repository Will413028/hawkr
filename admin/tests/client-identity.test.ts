import assert from "node:assert/strict";
import test, { type TestContext } from "node:test";
import { createClient } from "@connectrpc/connect";
import { ContentAdminService } from "@hawkr/api/gen/hawkr/admin/content/v1alpha1/content_pb";
import { NextRequest } from "next/server";
import { GET } from "../src/app/api/bff/[...path]/route";
import { adminTransport } from "../src/lib/connect/transport";
import { uploadImageToMedia } from "../src/services/media-upload";

interface Sent {
	url: string;
	method: string;
	headers: Headers;
}

function stubFetch(
	t: TestContext,
	replies: Record<string, unknown> = {},
): Sent[] {
	const sent: Sent[] = [];
	t.mock.method(
		globalThis,
		"fetch",
		async (input: unknown, init: RequestInit = {}) => {
			const url = String(input);
			sent.push({
				url,
				method: init.method ?? "GET",
				headers: new Headers(init.headers),
			});
			const name = Object.keys(replies).find((key) => url.includes(key));
			return new Response(JSON.stringify(name ? replies[name] : {}), {
				status: 200,
				headers: { "content-type": "application/json" },
			});
		},
	);
	return sent;
}

test("the transport names the client", async (t) => {
	const sent = stubFetch(t);
	await createClient(ContentAdminService, adminTransport()).listBanners({});
	assert.equal(sent[0]?.headers.get("X-Hawkr-Client"), "admin/dev");
});

test("the BFF passes on what the browser named and adds nothing of its own", async (t) => {
	process.env.ADMIN_DEV_TOKEN = "local-token";
	const sent = stubFetch(t);
	const call = (headers: Record<string, string>) =>
		GET(
			new NextRequest("http://localhost:3001/api/bff/api/files/admin/x", {
				headers,
			}),
			{ params: Promise.resolve({ path: ["api", "files", "admin", "x"] }) },
		);
	await call({ "x-hawkr-client": "admin/0a1b2c3d4" });
	await call({});
	assert.deepEqual(
		sent.map((s) => s.headers.get("X-Hawkr-Client")),
		["admin/0a1b2c3d4", null],
	);
});

test("a chunk sent to the monolith names the client", async (t) => {
	const sent = stubFetch(t, {
		BeginSecureUpload: { stagedToken: "tok", chunkSize: 1024, chunkCount: 1 },
	});
	await uploadImageToMedia(new File(["png"], "a.png", { type: "image/png" }), {
		isSecure: true,
	});
	const chunk = sent.find((s) => s.method === "PUT");
	assert.equal(chunk?.url, "/api/bff/api/files/secure_uploads/tok/chunks/0");
	assert.equal(chunk?.headers.get("X-Hawkr-Client"), "admin/dev");
});

test("the presigned PUT to object storage carries only what the server signed", async (t) => {
	const sent = stubFetch(t, {
		BeginUpload: {
			stagedToken: "tok",
			uploadUrl: "https://storage.example/put",
			uploadHeaders: { "Content-MD5": "abc" },
		},
		GetUpload: { state: "UPLOAD_STATE_READY" },
	});
	await uploadImageToMedia(new File(["png"], "a.png", { type: "image/png" }));
	const put = sent.find((s) => s.method === "PUT");
	assert.equal(put?.url, "https://storage.example/put");
	assert.deepEqual([...(put?.headers.keys() ?? [])], ["content-md5"]);
});
