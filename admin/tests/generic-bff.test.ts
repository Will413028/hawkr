import assert from "node:assert/strict";
import test from "node:test";
import {
	encodeGenericBffPath,
	isAllowedGenericBffRequestHeader,
	isUnsafeProxyPath,
} from "../src/lib/generic-bff";

test("catch-all BFF rejects path traversal and control characters in any encoding", () => {
	for (const segment of [
		".",
		"..",
		"%2e%2e",
		"%252e%252e",
		"a%2Fb",
		"a%5Cb",
		"a%3F",
		"a%23b",
		"a%09",
		"a%0A",
		"a%0D",
		"a%20",
		"a ",
		"%",
	]) {
		assert.equal(isUnsafeProxyPath(["api", segment]), true, segment);
	}
	let overEncoded = "%61";
	for (let pass = 0; pass < 32; pass += 1) {
		overEncoded = overEncoded.replaceAll("%", "%25");
	}
	assert.equal(
		isUnsafeProxyPath(["api", overEncoded]),
		true,
		"decode work over the fixed budget must fail closed",
	);
	assert.equal(
		isUnsafeProxyPath([
			"hawkr.admin.delegation.v1alpha1.DelegationAdminService",
			"ListSessions",
		]),
		false,
	);
});

test("catch-all BFF re-encodes path segments before constructing the target URL", () => {
	assert.equal(
		encodeGenericBffPath(["api", "connect", "a?"]),
		"api/connect/a%3F",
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
		"X-Admin-Actor-Id",
		"X-Delegation-Session",
		"X-HK-Origin-Auth",
		"X-Impersonated-User-Id",
	]) {
		assert.equal(isAllowedGenericBffRequestHeader(header), false, header);
	}
});
