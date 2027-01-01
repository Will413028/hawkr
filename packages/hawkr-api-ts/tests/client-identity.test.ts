import { describe, expect, it } from "vitest";
import {
	CLIENT_HEADER,
	clientIdentityHeaders,
	resolveAppVersion,
} from "../src/connect/client-identity";

describe("client identity header", () => {
	it("is the name and the version joined by a slash", () => {
		expect(CLIENT_HEADER).toBe("X-Hawkr-Client");
		expect(clientIdentityHeaders("web-server", "0a1b2c3d4")).toEqual({
			"X-Hawkr-Client": "web-server/0a1b2c3d4",
		});
	});
});

describe("resolveAppVersion", () => {
	const sha = "0a1b2c3d4e5f60718293a4b5c6d7e8f901234567";

	it.each([
		["the Vercel commit", { VERCEL_GIT_COMMIT_SHA: sha }],
		["an explicit version", { APP_VERSION: sha }],
		[
			"the explicit version before the Vercel commit",
			{ APP_VERSION: sha, VERCEL_GIT_COMMIT_SHA: "f".repeat(40) },
		],
	])("takes the first nine characters of %s", (_name, env) => {
		expect(resolveAppVersion(env, true)).toBe("0a1b2c3d4");
	});

	it.each([
		["nothing", {}],
		["blank values", { APP_VERSION: " ", VERCEL_GIT_COMMIT_SHA: "" }],
	])("fails a production build given %s", (_name, env) => {
		expect(() => resolveAppVersion(env, true)).toThrow(/APP_VERSION/);
	});

	it("is dev outside production when nothing is given", () => {
		expect(resolveAppVersion({}, false)).toBe("dev");
	});

	it("refuses a value the backend would record as invalid", () => {
		expect(() => resolveAppVersion({ APP_VERSION: "v 1/2" }, false)).toThrow(
			/APP_VERSION/,
		);
	});
});
