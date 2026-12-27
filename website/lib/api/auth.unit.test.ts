import { beforeEach, describe, expect, it, vi } from "vitest";

const rpc = vi.hoisted(() => ({
	getSession: vi.fn(),
	deleteAccount: vi.fn(),
	signOut: vi.fn(),
	listLinkedIdentities: vi.fn(),
}));
vi.mock("@connectrpc/connect", async (importOriginal) => ({
	...(await importOriginal<typeof import("@connectrpc/connect")>()),
	createClient: () => rpc,
}));
const SUPPRESS_KEY = vi.hoisted(() => ({
	id: Symbol("suppress"),
	defaultValue: false,
}));
vi.mock("@/lib/connect/transport", () => ({
	authedTransport: () => ({}),
	SUPPRESS_AUTH_EXPIRED: SUPPRESS_KEY,
}));

import { Code, ConnectError } from "@connectrpc/connect";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import {
	DeleteAccountResponse_DeletionState,
	LoginProvider,
	Role,
} from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import {
	deleteAccount,
	fetchLinkedProviders,
	fetchSession,
	LogoutRevokeFailedError,
	logout,
} from "./auth";

describe("GetSession → Identity", () => {
	beforeEach(() => rpc.getSession.mockReset());

	it("an account without roles is a buyer", async () => {
		rpc.getSession.mockResolvedValue({ account: { id: "7", roles: [] } });
		expect(await fetchSession()).toEqual({ accountId: "7", isSeller: false });
	});

	it("a seller is also a buyer", async () => {
		rpc.getSession.mockResolvedValue({
			account: { id: "8", roles: [Role.SELLER] },
		});
		expect(await fetchSession()).toEqual({ accountId: "8", isSeller: true });
	});
});

describe("GetSession suspension → Identity.suspension", () => {
	beforeEach(() => rpc.getSession.mockReset());

	it("carries the suspension category and reason", async () => {
		rpc.getSession.mockResolvedValue({
			account: { id: "7", roles: [] },
			suspension: {
				category: PolicyCategory.HARASSMENT,
				reason: "repeated abuse",
			},
		});
		const identity = await fetchSession();
		expect(identity).toMatchObject({
			accountId: "7",
			suspension: {
				category: PolicyCategory.HARASSMENT,
				reason: "repeated abuse",
			},
		});
	});

	it("has no suspension key when the response carries none", async () => {
		rpc.getSession.mockResolvedValue({ account: { id: "7", roles: [] } });
		const identity = await fetchSession();
		expect(identity).not.toHaveProperty("suspension");
	});
});

describe("GetSession restriction → Identity.restriction", () => {
	beforeEach(() => rpc.getSession.mockReset());

	it("carries the restriction category and reason", async () => {
		rpc.getSession.mockResolvedValue({
			account: { id: "7", roles: [] },
			restriction: {
				category: PolicyCategory.HARASSMENT,
				reason: "spamming",
			},
		});
		expect(await fetchSession()).toMatchObject({
			restriction: {
				category: PolicyCategory.HARASSMENT,
				reason: "spamming",
			},
		});
	});

	it("has no restriction key when the response carries none", async () => {
		rpc.getSession.mockResolvedValue({ account: { id: "7", roles: [] } });
		expect(await fetchSession()).not.toHaveProperty("restriction");
	});
});

describe("logout: SignOut RPC", () => {
	beforeEach(() => {
		rpc.signOut.mockReset();
	});

	it("calls SignOut once", async () => {
		rpc.signOut.mockResolvedValue({});
		await logout();
		expect(rpc.signOut).toHaveBeenCalledOnce();
	});

	it("an answer from the server that refuses is a server failure", async () => {
		rpc.signOut.mockRejectedValue(new ConnectError("no", Code.Internal));
		const error = await logout().catch((e: unknown) => e);
		expect(error).toBeInstanceOf(LogoutRevokeFailedError);
		expect((error as LogoutRevokeFailedError).reason).toBe("server");
	});

	it("unauthenticated means the session is already gone: success, without an expiry broadcast", async () => {
		rpc.signOut.mockRejectedValue(
			new ConnectError("gone", Code.Unauthenticated),
		);
		await expect(logout()).resolves.toBeUndefined();
		const options = rpc.signOut.mock.calls[0]?.[1] as {
			contextValues: { get: (key: unknown) => unknown };
		};
		expect(options.contextValues.get(SUPPRESS_KEY)).toBe(true);
	});

	it("no answer is a network failure", async () => {
		rpc.signOut.mockRejectedValue(new ConnectError("down", Code.Unavailable));
		const error = await logout().catch((e: unknown) => e);
		expect(error).toBeInstanceOf(LogoutRevokeFailedError);
		expect((error as LogoutRevokeFailedError).reason).toBe("network");
	});
});

describe("deleteAccount", () => {
	beforeEach(() => {
		rpc.deleteAccount.mockReset();
	});

	it("回傳刪除後的狀態", async () => {
		rpc.deleteAccount.mockResolvedValue({
			state: DeleteAccountResponse_DeletionState.PENDING_ORDERS,
		});
		expect(await deleteAccount()).toBe(
			DeleteAccountResponse_DeletionState.PENDING_ORDERS,
		);
	});

	it("failed_precondition 的錯誤原樣丟出，由畫面顯示", async () => {
		rpc.deleteAccount.mockRejectedValue(
			new ConnectError("has store", Code.FailedPrecondition),
		);
		await expect(deleteAccount()).rejects.toMatchObject({
			code: Code.FailedPrecondition,
		});
	});

	it("沒收到回應時以 GetSession 確認：unauthenticated 表示已刪除", async () => {
		rpc.getSession.mockReset();
		rpc.deleteAccount.mockRejectedValue(
			new ConnectError("down", Code.Unavailable),
		);
		rpc.getSession.mockRejectedValue(
			new ConnectError("gone", Code.Unauthenticated),
		);
		expect(await deleteAccount()).toBe(
			DeleteAccountResponse_DeletionState.DELETED,
		);
		expect(rpc.deleteAccount).toHaveBeenCalledOnce();
	});

	it("沒收到回應而且仍在登入：原本的錯誤丟出，不自動重送", async () => {
		rpc.getSession.mockReset();
		rpc.deleteAccount.mockRejectedValue(
			new ConnectError("down", Code.Unavailable),
		);
		rpc.getSession.mockResolvedValue({ account: { id: "7", roles: [] } });
		await expect(deleteAccount()).rejects.toMatchObject({
			code: Code.Unavailable,
		});
		expect(rpc.deleteAccount).toHaveBeenCalledOnce();
	});

	it("有收到回應的錯誤不查 GetSession", async () => {
		rpc.getSession.mockReset();
		rpc.deleteAccount.mockRejectedValue(
			new ConnectError("has store", Code.FailedPrecondition),
		);
		await expect(deleteAccount()).rejects.toBeTruthy();
		expect(rpc.getSession).not.toHaveBeenCalled();
	});
});

describe("ListLinkedIdentities → providers", () => {
	beforeEach(() => rpc.listLinkedIdentities.mockReset());

	it("two identities of one provider are one linked provider", async () => {
		rpc.listLinkedIdentities.mockResolvedValue({
			identities: [
				{ provider: LoginProvider.GOOGLE },
				{ provider: LoginProvider.GOOGLE },
			],
		});
		expect(await fetchLinkedProviders()).toEqual(["google"]);
	});

	it("UNSPECIFIED and unknown providers are ignored", async () => {
		rpc.listLinkedIdentities.mockResolvedValue({
			identities: [
				{ provider: LoginProvider.UNSPECIFIED },
				{ provider: 99 },
				{ provider: LoginProvider.LINE },
			],
		});
		expect(await fetchLinkedProviders()).toEqual(["line"]);
	});
});
