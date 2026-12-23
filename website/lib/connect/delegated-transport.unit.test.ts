import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { CatalogPublicService } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { afterEach, describe, expect, it, vi } from "vitest";
import { delegatedTransport, publicTransport } from "./transport";

afterEach(() => {
	vi.unstubAllGlobals();
});

describe("delegatedTransport", () => {
	it.each([
		["redirect", () => new Response(null, { status: 302 })],
		[
			"opaque redirect",
			() => ({ type: "opaqueredirect", status: 0 }) as unknown as Response,
		],
	])("turns a %s into an unauthenticated error", async (_name, reply) => {
		vi.stubGlobal("window", {
			location: {
				pathname: "/adm/0196a2b0-0000-7000-8000-000000000001/products",
			},
		});
		const fetchSpy = vi.fn(async (_input: unknown, _init?: RequestInit) =>
			reply(),
		);
		vi.stubGlobal("fetch", fetchSpy);
		const client = createClient(DelegationAdminService, delegatedTransport());

		const error = await client
			.getSession({ sessionId: "0196a2b0-0000-7000-8000-000000000001" })
			.catch((raw) => ConnectError.from(raw));

		expect(error).toBeInstanceOf(ConnectError);
		expect((error as ConnectError).code).toBe(Code.Unauthenticated);
		const [, init] = fetchSpy.mock.calls[0];
		expect(new Headers(init?.headers).get("x-delegation-session")).toBe(
			"0196a2b0-0000-7000-8000-000000000001",
		);
	});
});

describe("publicTransport", () => {
	const read = async (pathname: string, reply: () => Response) => {
		vi.stubGlobal("window", { location: { pathname, origin: "" } });
		vi.stubGlobal("location", { pathname, origin: "https://site.example" });
		const fetchSpy = vi.fn(async (_input: unknown, _init?: RequestInit) =>
			reply(),
		);
		vi.stubGlobal("fetch", fetchSpy);
		const error = await createClient(CatalogPublicService, publicTransport())
			.listCategories({})
			.then(
				() => null,
				(raw) => ConnectError.from(raw),
			);
		return { error, init: fetchSpy.mock.calls[0]?.[1] };
	};
	const ok = () =>
		new Response("{}", { headers: { "content-type": "application/json" } });

	it("sends the Access cookie from a workspace page", async () => {
		const { error, init } = await read(
			"/adm/0196a2b0-0000-7000-8000-000000000001/products/new",
			ok,
		);
		expect(error).toBeNull();
		expect(init?.credentials).toBe("same-origin");
	});

	it("reports an Access redirect on a workspace page as signed out", async () => {
		const { error } = await read(
			"/adm/0196a2b0-0000-7000-8000-000000000001/products/new",
			() => new Response(null, { status: 302 }),
		);
		expect(error?.code).toBe(Code.Unauthenticated);
	});

	it("sends no cookie from any other page", async () => {
		const { init } = await read("/products", ok);
		expect(init?.credentials).toBe("omit");
	});
});
