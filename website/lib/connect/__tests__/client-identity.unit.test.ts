import { createClient } from "@connectrpc/connect";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { IdentityAppService } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { NotificationAppService } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { SellerPublicService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
	authedTransport,
	browserTransport,
	delegatedTransport,
	optionalAuthTransport,
	publicTransport,
	streamTransport,
} from "../transport";

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
	fetchMock.mockImplementation(
		async () =>
			new Response("{}", {
				status: 200,
				headers: { "content-type": "application/json" },
			}),
	);
	vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
	vi.unstubAllGlobals();
	fetchMock.mockReset();
});

const getStore = (transport: ReturnType<typeof publicTransport>) =>
	createClient(SellerPublicService, transport).getStore({});
const getSession = (transport: ReturnType<typeof publicTransport>) =>
	createClient(IdentityAppService, transport).getSession({});
const watch = async () => {
	const stream = createClient(
		NotificationAppService,
		streamTransport({ locale: "zh-TW" }),
	).watchNotifications({});
	await stream[Symbol.asyncIterator]()
		.next()
		.catch(() => {});
};

const calls: Array<[string, () => Promise<unknown>]> = [
	["publicTransport", () => getStore(publicTransport({ locale: "zh-TW" }))],
	[
		"optionalAuthTransport",
		() => getStore(optionalAuthTransport({ locale: "zh-TW" })),
	],
	["authedTransport", () => getSession(authedTransport({ locale: "zh-TW" }))],
	["streamTransport", watch],
	[
		"browserTransport (public)",
		() => getStore(browserTransport({ locale: "zh-TW" })),
	],
	[
		"browserTransport (app)",
		() => getSession(browserTransport({ locale: "zh-TW" })),
	],
];

function sentClient(): string | null {
	expect(fetchMock).toHaveBeenCalled();
	return new Headers(fetchMock.mock.calls[0][1]?.headers).get("X-Hawkr-Client");
}

describe("every transport names the client", () => {
	it.each(calls)("%s on the server is web-server", async (_name, call) => {
		await call();
		expect(sentClient()).toBe("web-server/dev");
	});

	it.each([
		...calls,
		[
			"delegatedTransport",
			() =>
				createClient(DelegationAdminService, delegatedTransport()).getSession({
					sessionId: "0196a2b0-0000-7000-8000-000000000001",
				}),
		] as [string, () => Promise<unknown>],
	])("%s in the browser is web", async (_name, call) => {
		const location = { pathname: "/", origin: "https://site.example" };
		vi.stubGlobal("window", { location });
		vi.stubGlobal("location", location);
		await call();
		expect(sentClient()).toBe("web/dev");
	});
});
