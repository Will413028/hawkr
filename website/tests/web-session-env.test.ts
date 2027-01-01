import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { __setEnvForTest, getEnv } from "../lib/config/env";
import { __setFlavorForTest } from "../lib/config/flavor";

const saved = process.env.API_BASE_URL;
const globals = globalThis as { window?: unknown };

process.env.NEXT_PUBLIC_WEB_ORIGIN = "https://www.example.com";
process.env.NEXT_PUBLIC_ADM_ORIGIN = "https://admin.example.com";

function resolve(flavor: "dev" | "prod", apiBaseUrl: string | undefined) {
	if (apiBaseUrl === undefined) delete process.env.API_BASE_URL;
	else process.env.API_BASE_URL = apiBaseUrl;
	__setFlavorForTest(flavor);
	__setEnvForTest(null);
	return getEnv();
}

afterEach(() => {
	delete globals.window;
	if (saved === undefined) delete process.env.API_BASE_URL;
	else process.env.API_BASE_URL = saved;
	__setFlavorForTest(null);
	__setEnvForTest(null);
});

test("prod without API_BASE_URL stops the start and names the variable", () => {
	assert.throws(
		() => resolve("prod", undefined),
		/^Error: API_BASE_URL is required for the production flavor/,
	);
});

for (const flavor of ["dev", "prod"] as const) {
	test(`${flavor} server calls go to API_BASE_URL`, () => {
		assert.equal(
			resolve(flavor, "https://api.example.com/").serverApiBase,
			"https://api.example.com",
		);
	});
}

test("dev without API_BASE_URL uses the local monolith", () => {
	assert.equal(
		resolve("dev", undefined).serverApiBase,
		"http://localhost:8080",
	);
});

test("the browser bundle of a prod build does not need API_BASE_URL", () => {
	globals.window = {};
	assert.doesNotThrow(() => resolve("prod", undefined));
});
