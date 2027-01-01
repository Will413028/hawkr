import assert from "node:assert/strict";
import test from "node:test";
import { resolveBackendBaseUrl } from "../src/services/backend";

test("uses BACKEND_BASE_URL when set", () => {
	assert.equal(
		resolveBackendBaseUrl({ BACKEND_BASE_URL: "https://api.example.test" }),
		"https://api.example.test",
	);
});

test("trims trailing slash", () => {
	assert.equal(
		resolveBackendBaseUrl({ BACKEND_BASE_URL: "https://api.example.test/" }),
		"https://api.example.test",
	);
});

test("falls back to the local monolith when unset", () => {
	assert.equal(resolveBackendBaseUrl({}), "http://localhost:8080");
});

test("falls back to the local monolith when empty string", () => {
	assert.equal(
		resolveBackendBaseUrl({ BACKEND_BASE_URL: "" }),
		"http://localhost:8080",
	);
});

test("refuses a base that is not a bare origin and says why", () => {
	for (const bad of [
		"https://api.example.test/api/v1",
		"https://api.example.test/edge",
		"https://api.example.test?x=1",
		"https://user:pass@api.example.test",
		"api.example.test",
		"/api/connect",
		"ftp://api.example.test",
	]) {
		assert.throws(
			() => resolveBackendBaseUrl({ BACKEND_BASE_URL: bad }),
			/BACKEND_BASE_URL must be a credential-free http\(s\) origin/,
			bad,
		);
	}
});
