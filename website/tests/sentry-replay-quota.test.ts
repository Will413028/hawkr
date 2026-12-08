import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const testDir = dirname(fileURLToPath(import.meta.url));
const projectRoot = dirname(testDir);

const clientConfig = () =>
	readFileSync(join(projectRoot, "instrumentation-client.ts"), "utf8");

test("session replay sampling stays off so the 50/period cap is reserved for errors", () => {
	const config = clientConfig();
	const sessionRate = config.match(
		/replaysSessionSampleRate:\s*([^,\n]+)/,
	)?.[1];

	assert.ok(sessionRate, "replaysSessionSampleRate must be set explicitly");
	assert.equal(
		sessionRate.trim(),
		"0",
		"Session replay must stay at 0 — the org reserves only 50 replays per " +
			"billing period, and background session recording consumes the entire " +
			"allowance (dev burned it in one day on 07-28), leaving prod blind. " +
			"Buy quota before raising this.",
	);
});

test("error-triggered replay stays at full sampling", () => {
	const config = clientConfig();
	const errorRate = config.match(/replaysOnErrorSampleRate:\s*([^,\n]+)/)?.[1];

	assert.equal(
		errorRate?.trim(),
		"1.0",
		"The whole point of reserving the quota is that a real incident always " +
			"produces a replay.",
	);
});

test("both replay rates stay explicit on the replay integration", () => {
	const config = clientConfig();
	const integration = config.match(
		/Sentry\.replayIntegration\(\{([\s\S]*?)\}\)/,
	)?.[1];

	assert.ok(integration, "the replay integration must remain configured");
	assert.match(integration, /maskAllText:\s*true/);
	assert.match(integration, /maskAllInputs:\s*true/);
	assert.match(integration, /blockAllMedia:\s*true/);
	assert.match(config, /replaysSessionSampleRate:\s*0/);
	assert.match(config, /replaysOnErrorSampleRate:\s*1\.0/);
});
