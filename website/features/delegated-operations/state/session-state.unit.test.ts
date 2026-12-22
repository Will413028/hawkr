import { describe, expect, it } from "vitest";
import {
	type DelegatedSessionSummary,
	resolveDelegatedSessionState,
} from "./session";

const STORE_ID = "2685914682";
const SESSION_ID = "0196a2b0-0000-7000-8000-000000000001";
const ISSUED_AT = "2026-08-16T04:00:00.000Z";
const EXPIRES_AT = "2026-08-16T04:30:00.000Z";

function summaryOf(
	patch: Partial<DelegatedSessionSummary> = {},
): DelegatedSessionSummary {
	return {
		sessionId: SESSION_ID,
		displayCode: "OPS-ABCDEFGHIJKLM",
		target: {
			storeId: STORE_ID,
			sellerAccountId: "2685914682",
			storeName: "梨山盛花園",
		},
		actor: { adminId: "1", displayName: "alexis" },
		reason: { code: "SUPPORT" },
		caseReference: null,
		capabilities: ["products.read"],
		issuedAt: ISSUED_AT,
		expiresAt: EXPIRES_AT,
		status: "active",
		revision: 0,
		...patch,
	};
}

const during = Date.parse("2026-08-16T04:10:00.000Z");
const after = Date.parse("2026-08-16T04:30:01.000Z");

describe("resolveDelegatedSessionState", () => {
	it("沒有失敗時照 summary 推導", () => {
		expect(
			resolveDelegatedSessionState({
				summary: summaryOf(),
				failed: false,
				signedOut: false,
				expectedSessionId: SESSION_ID,
				now: during,
			}),
		).toBe("active");
	});

	it("上游回報已撤銷就是 revoked", () => {
		expect(
			resolveDelegatedSessionState({
				summary: summaryOf({ status: "revoked" }),
				failed: false,
				signedOut: false,
				expectedSessionId: SESSION_ID,
				now: during,
			}),
		).toBe("revoked");
	});

	it("登入失效一律是 signed_out，即使手上的摘要還在", () => {
		for (const summary of [summaryOf(), null]) {
			expect(
				resolveDelegatedSessionState({
					summary,
					failed: true,
					signedOut: true,
					expectedSessionId: SESSION_ID,
					now: during,
				}),
			).toBe("signed_out");
		}
	});

	it("重新讀取失敗時，已到期的工作階段仍然是 expired", () => {
		expect(
			resolveDelegatedSessionState({
				summary: summaryOf(),
				failed: true,
				signedOut: false,
				expectedSessionId: SESSION_ID,
				now: after,
			}),
		).toBe("expired");
	});

	it("已撤銷／目標不符同樣不因傳輸失敗而退回 invalid", () => {
		expect(
			resolveDelegatedSessionState({
				summary: summaryOf({ status: "revoked" }),
				failed: true,
				signedOut: false,
				expectedSessionId: SESSION_ID,
				now: during,
			}),
		).toBe("revoked");
		expect(
			resolveDelegatedSessionState({
				summary: summaryOf(),
				failed: true,
				signedOut: false,
				expectedSessionId: "0196a2b0-0000-7000-8000-000000000002",
				now: during,
			}),
		).toBe("target_mismatch");
	});

	it("尚未到期時的傳輸失敗仍是 invalid（不得把不知道講成有效）", () => {
		expect(
			resolveDelegatedSessionState({
				summary: summaryOf(),
				failed: true,
				signedOut: false,
				expectedSessionId: SESSION_ID,
				now: during,
			}),
		).toBe("invalid");
	});

	it("連 summary 都沒有就是 invalid", () => {
		expect(
			resolveDelegatedSessionState({
				summary: null,
				failed: false,
				signedOut: false,
				expectedSessionId: SESSION_ID,
				now: during,
			}),
		).toBe("invalid");
	});
});
