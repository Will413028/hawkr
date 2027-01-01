import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/intl/active-locale", () => ({
	activeLocale: () => "zh-TW",
}));

import { uploadSecureDocument } from "../secure-upload";
import { uploadImageFile } from "../upload";

afterEach(() => {
	vi.unstubAllGlobals();
});

const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { "content-type": "application/json" },
	});

function browser(replies: Record<string, unknown>) {
	const location = { pathname: "/", origin: "https://site.example" };
	vi.stubGlobal("window", { location });
	vi.stubGlobal("location", location);
	const puts: Array<{ url: string; headers: Headers }> = [];
	vi.stubGlobal(
		"fetch",
		vi.fn(async (input: unknown, init?: RequestInit) => {
			const url = String(input);
			if (init?.method === "PUT") {
				puts.push({ url, headers: new Headers(init.headers) });
				return new Response(null, { status: 204 });
			}
			const method = Object.keys(replies).find((name) => url.includes(name));
			return json(method ? replies[method] : {});
		}),
	);
	return puts;
}

describe("uploads", () => {
	it("a chunk sent to the monolith names the client", async () => {
		const puts = browser({
			BeginSecureUpload: {
				stagedToken: "tok",
				chunkSize: 1024,
				chunkCount: 1,
			},
		});

		await uploadSecureDocument(
			new File(["pdf"], "a.pdf", { type: "application/pdf" }),
			"id",
		);

		expect(puts.map((p) => p.url)).toEqual([
			"/api/files/secure_uploads/tok/chunks/0",
		]);
		expect(puts[0].headers.get("X-Hawkr-Client")).toBe("web/dev");
	});

	it("the presigned PUT to object storage carries only what the server signed", async () => {
		browser({
			BeginUpload: {
				stagedToken: "tok",
				uploadUrl: "https://storage.example/put",
				uploadHeaders: { "Content-MD5": "abc" },
			},
			GetUpload: { state: "UPLOAD_STATE_READY" },
		});
		const sent: string[] = [];
		class FakeXhr {
			status = 200;
			upload = {};
			onload = () => {};
			open() {}
			setRequestHeader(name: string) {
				sent.push(name);
			}
			send() {
				this.onload();
			}
		}
		vi.stubGlobal("XMLHttpRequest", FakeXhr);
		vi.stubGlobal("URL", { ...URL, createObjectURL: () => "blob:preview" });

		await uploadImageFile(
			new File(["png"], "a.png", { type: "image/png" }),
			undefined,
			{ compress: false },
		);

		expect(sent).toEqual(["Content-MD5"]);
	});
});
