import assert from "node:assert/strict";
import { test } from "node:test";
import {
	PHASE_PRODUCTION_BUILD,
	PHASE_PRODUCTION_SERVER,
} from "next/constants";

const env = process.env as Record<string, string | undefined>;
env.NEXT_PUBLIC_FLAVOR = "prod";
env.NEXT_PUBLIC_WEB_ORIGIN = "https://web.example.com";
env.NEXT_PUBLIC_ADM_ORIGIN = "https://admin.example.com";
env.WORKSPACE_ORIGIN = "https://workspace.example.com";
env.API_BASE_URL = "https://api.example.org";

async function loadConfig(name: string, phase = PHASE_PRODUCTION_BUILD) {
	const module = await import(`../next.config.ts?version=${name}`);
	return module.default(phase);
}

test("a production build without a version fails", async () => {
	delete env.APP_VERSION;
	delete env.VERCEL_GIT_COMMIT_SHA;
	await assert.rejects(loadConfig("missing"), /APP_VERSION/);
});

test("starting an already built production server needs no version", async () => {
	delete env.APP_VERSION;
	delete env.VERCEL_GIT_COMMIT_SHA;
	await assert.doesNotReject(loadConfig("start", PHASE_PRODUCTION_SERVER));
});

test("the build's commit reaches the bundles and Sentry under one value", async () => {
	env.VERCEL_GIT_COMMIT_SHA = "0a1b2c3d4e5f60718293a4b5c6d7e8f901234567";
	const config = await loadConfig("sha");
	assert.equal(config.env.NEXT_PUBLIC_APP_VERSION, "0a1b2c3d4");
	assert.equal(config.env._sentryRelease, "0a1b2c3d4");
});
