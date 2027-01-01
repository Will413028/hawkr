import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	getSession: vi.fn(),
	getMyStore: vi.fn(),
	revalidateTag: vi.fn(),
	authedTransport: vi.fn((_opts: unknown) => ({})),
	sessionCookieHeader: vi.fn(),
	requestHeaders: new Headers(),
}));
vi.mock("next/headers", () => ({
	headers: async () => mocks.requestHeaders,
}));
vi.mock("@/lib/auth/session-cookie.server", () => ({
	sessionCookieHeader: mocks.sessionCookieHeader,
}));
vi.mock("@connectrpc/connect", async (importOriginal) => ({
	...(await importOriginal<typeof import("@connectrpc/connect")>()),
	createClient: () => ({
		getSession: mocks.getSession,
		getMyStore: mocks.getMyStore,
	}),
}));
vi.mock("@/lib/connect/transport", () => ({
	authedTransport: mocks.authedTransport,
	publicTransport: () => ({}),
}));
vi.mock("next/cache", () => ({ revalidateTag: mocks.revalidateTag }));

import { DelegationStatus } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { revalidateOwnSellerProfile } from "./public-profile-actions";

beforeEach(() => {
	mocks.getSession.mockReset();
	mocks.getMyStore.mockReset();
	mocks.revalidateTag.mockReset();
	mocks.authedTransport.mockClear();
	mocks.sessionCookieHeader.mockReset();
	mocks.sessionCookieHeader.mockResolvedValue("__Host-hk_session=opaque");
});

describe("revalidateOwnSellerProfile for a store owner", () => {
	it("expires both tags of the store the monolith returns for this login", async () => {
		mocks.getMyStore.mockResolvedValue({ store: { id: "9", storeCode: "12" } });
		await revalidateOwnSellerProfile();
		expect(mocks.revalidateTag.mock.calls).toEqual([
			["seller:9", { expire: 0 }],
			["seller:12", { expire: 0 }],
		]);
		expect(mocks.authedTransport).toHaveBeenCalledWith({
			locale: "zh-TW",
			cookie: "__Host-hk_session=opaque",
		});
	});

	it("expires the tag of a store whose id is not a number", async () => {
		const id = "01920000-0000-7000-8000-000000000001";
		mocks.getMyStore.mockResolvedValue({ store: { id, storeCode: "12" } });
		await revalidateOwnSellerProfile();
		expect(mocks.revalidateTag.mock.calls).toEqual([
			[`seller:${id}`, { expire: 0 }],
			["seller:12", { expire: 0 }],
		]);
	});

	it("a visitor with no session cookie is refused without asking the monolith", async () => {
		mocks.sessionCookieHeader.mockResolvedValue(null);
		await expect(revalidateOwnSellerProfile()).rejects.toMatchObject({
			code: "seller.signedOutPublicPage",
		});
		expect(mocks.getMyStore).not.toHaveBeenCalled();
		expect(mocks.revalidateTag).not.toHaveBeenCalled();
	});

	it.each([Code.Unauthenticated, Code.PermissionDenied, Code.Unavailable])(
		"expires nothing when the monolith refuses or is down (%s)",
		async (code) => {
			mocks.getMyStore.mockRejectedValue(new ConnectError("refused", code));
			await expect(revalidateOwnSellerProfile()).rejects.toMatchObject({
				code: "seller.signedOutPublicPage",
			});
			expect(mocks.revalidateTag).not.toHaveBeenCalled();
		},
	);

	it("expires nothing for a login without a store", async () => {
		mocks.getMyStore.mockResolvedValue({});
		await expect(revalidateOwnSellerProfile()).rejects.toMatchObject({
			code: "seller.signedOutPublicPage",
		});
		expect(mocks.revalidateTag).not.toHaveBeenCalled();
	});
});

const SESSION_ID = "0196a2b0-0000-7000-8000-000000000001";
const ADMIN_TOKEN = "header.identity.signature";
const WORKSPACE_HOST = "workspace.example";

describe("revalidateOwnSellerProfile for a delegated admin", () => {
	beforeEach(() => {
		vi.stubEnv("WORKSPACE_ORIGIN", `https://${WORKSPACE_HOST}`);
		mocks.requestHeaders = new Headers({
			host: WORKSPACE_HOST,
			"cf-access-jwt-assertion": ADMIN_TOKEN,
		});
		mocks.sessionCookieHeader.mockResolvedValue(null);
		mocks.getSession.mockResolvedValue({
			session: {
				status: DelegationStatus.ACTIVE,
				target: { storeId: "4" },
			},
		});
	});
	afterEach(() => {
		vi.unstubAllEnvs();
	});

	const refresh = () => revalidateOwnSellerProfile(SESSION_ID);

	it("asks as that admin and expires only the session's store", async () => {
		await refresh();
		expect(mocks.getSession).toHaveBeenCalledWith(
			{ sessionId: SESSION_ID },
			{ headers: { Authorization: `Bearer ${ADMIN_TOKEN}` } },
		);
		expect(mocks.revalidateTag.mock.calls).toEqual([
			["seller:4", { expire: 0 }],
		]);
		expect(mocks.sessionCookieHeader).not.toHaveBeenCalled();
	});

	it("refuses a session the monolith does not show to this admin", async () => {
		mocks.getSession.mockRejectedValue(
			new ConnectError("no such session", Code.NotFound),
		);
		await expect(refresh()).rejects.toMatchObject({
			code: "seller.signedOutPublicPage",
		});
		expect(mocks.revalidateTag).not.toHaveBeenCalled();
	});

	it.each([DelegationStatus.EXPIRED, DelegationStatus.REVOKED])(
		"refuses a session that is no longer live (%s)",
		async (status) => {
			mocks.getSession.mockResolvedValue({
				session: { status, target: { storeId: "4" } },
			});
			await expect(refresh()).rejects.toMatchObject({
				code: "seller.signedOutPublicPage",
			});
			expect(mocks.revalidateTag).not.toHaveBeenCalled();
		},
	);

	it("refuses without an admin identity, even with an owner cookie", async () => {
		mocks.requestHeaders = new Headers({ host: WORKSPACE_HOST });
		mocks.sessionCookieHeader.mockResolvedValue("__Host-hk_session=opaque");
		await expect(refresh()).rejects.toMatchObject({
			code: "seller.signedOutPublicPage",
		});
		expect(mocks.getSession).not.toHaveBeenCalled();
		expect(mocks.revalidateTag).not.toHaveBeenCalled();
	});

	it("refuses an admin identity outside the workspace host", async () => {
		mocks.requestHeaders.set("host", "shop.example");
		await expect(refresh()).rejects.toMatchObject({
			code: "seller.signedOutPublicPage",
		});
		expect(mocks.getSession).not.toHaveBeenCalled();
		expect(mocks.revalidateTag).not.toHaveBeenCalled();
	});
});
