import { defineConfig, devices } from "@playwright/test";

const PORT = process.env.PLAYWRIGHT_PORT || "3100";

export default defineConfig({
	testDir: "./tests/e2e",
	testMatch: "**/*.spec.ts",
	fullyParallel: true,
	forbidOnly: Boolean(process.env.CI),
	retries: 0,
	workers: process.env.CI ? 2 : 1,
	reporter: [["list"], ["html", { open: "never" }]],
	expect: {
		timeout: 15_000,
	},
	use: {
		baseURL: `http://localhost:${PORT}`,
		locale: "zh-TW",
		timezoneId: "Asia/Taipei",
		trace: "retain-on-failure",
		actionTimeout: 15_000,
		navigationTimeout: 15_000,
	},
	projects: [
		{ name: "desktop", use: { ...devices["Desktop Chrome"] } },
		{ name: "mobile", use: { ...devices["Pixel 5"] } },
	],
	webServer: {
		command: process.env.CI ? "pnpm start" : "pnpm dev",
		url: `http://localhost:${PORT}`,
		reuseExistingServer: !process.env.CI,
		env: { PORT, API_BASE_URL: "http://127.0.0.1:9" },
		timeout: 120_000,
	},
});
