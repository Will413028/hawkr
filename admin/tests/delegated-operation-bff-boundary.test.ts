import assert from "node:assert/strict";
import test from "node:test";
import {
	encodeGenericBffPath,
	isAllowedGenericBffRequestHeader,
	isDelegatedOperationNamespace,
	isReservedDelegatedOperationHeader,
} from "../src/features/delegated-operations/server/bff-boundary";

test("catch-all BFF rejects all delegated operation namespace variants", () => {
	for (const path of [
		["api", "v1", "admin", "delegated-operations"],
		["api", "v1", "admin", "sellers", "s1", "delegated-operation"],
		["api", "v1", "admin", "%64elegated-operations"],
		["api", "v1", "admin", "%2564elegated-operations"],
		["api", "v1", "admin", "%252564elegated-operations"],
		["api", "v1", "admin", "%25252564elegated-operations"],
		["api", "v1", "admin", "delegated-operation%2Fpreflight"],
		["api", "v1", "admin", "delegated-operations%3F"],
		["api", "v1", "admin", "delegated-operations%23fragment"],
		["api", "v1", "admin", "delegated-operations%09"],
		["api", "v1", "admin", "delegated-operations%0A"],
		["api", "v1", "admin", "delegated-operations%0D"],
		["api", "v1", "admin", "delegated-operations%20"],
		["api", "v1", "admin", "delegated-operations "],
		["api", "v1", "admin", ".."],
		["api", "v1", "admin", "%"],
	]) {
		assert.equal(isDelegatedOperationNamespace(path), true, path.join("/"));
	}
	assert.equal(
		isDelegatedOperationNamespace(["api", "v1", "admin", "sellers"]),
		false,
	);
	let overEncoded = "%64elegated-operations";
	for (let pass = 0; pass < 32; pass += 1) {
		overEncoded = overEncoded.replaceAll("%", "%25");
	}
	assert.equal(
		isDelegatedOperationNamespace(["api", "v1", "admin", overEncoded]),
		true,
		"decode work over the fixed budget must fail closed",
	);
});

test("catch-all BFF re-encodes path segments before constructing the target URL", () => {
	assert.equal(
		encodeGenericBffPath(["api", "v1", "delegated-operations?"]),
		"api/v1/delegated-operations%3F",
	);
});

test("catch-all BFF forwards representation metadata but not browser identity", () => {
	for (const header of [
		"Accept",
		"Content-Type",
		"Idempotency-Key",
		"If-Match",
		"Range",
		"Sentry-Trace",
	]) {
		assert.equal(isAllowedGenericBffRequestHeader(header), true, header);
	}
	for (const header of [
		"Authorization",
		"Cookie",
		"Origin",
		"X-Requested-With",
		"X-Active-Role",
		"x-active-role",
		"X-Admin-Actor-Id",
		"X-HK-Operation-Session",
	]) {
		assert.equal(isAllowedGenericBffRequestHeader(header), false, header);
	}
});

test("catch-all BFF rejects operation and identity-context headers case-insensitively", () => {
	for (const header of [
		"X-HK-Operation-Session",
		"x-hk-operation-revision",
		"X-Delegated-Operation-Id",
		"X-Active-Store",
		"X-Target-Seller-Id",
		"X-Admin-Actor-Id",
		"X-Operation-Session",
		"X-Impersonated-User-Id",
		"X-HK-Origin-Auth",
		"x-hk-origin-auth",
	]) {
		assert.equal(isReservedDelegatedOperationHeader(header), true, header);
	}
	assert.equal(isReservedDelegatedOperationHeader("X-Requested-With"), false);
	assert.equal(isReservedDelegatedOperationHeader("Content-Type"), false);
});

test("catch-all BFF lets the delegation governance Connect procedures through while the legacy REST namespace stays blocked", () => {
	for (const method of [
		"PreflightDelegation",
		"StartDelegation",
		"ListSessions",
		"RevokeSession",
		"GetSessionSummary",
		"ListAuditLogs",
		"ListCapabilities",
		"ListAuthorizations",
		"GetAuthorization",
		"GrantAuthorization",
		"UpdateAuthorization",
		"RevokeAuthorization",
		"ListAuthorizationHistory",
	]) {
		assert.equal(
			isDelegatedOperationNamespace([
				"hawkr.admin.delegation.v1alpha1.DelegationAdminService",
				method,
			]),
			false,
			method,
		);
	}
	assert.equal(
		isDelegatedOperationNamespace([
			"api",
			"v1",
			"admin",
			"delegated-operations",
		]),
		true,
	);
});
