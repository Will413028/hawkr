import { defineConfig, devices } from "@playwright/test";

process.env.NEXT_PUBLIC_FLAVOR ??= "prod";
process.env.NEXT_PUBLIC_SEO_INDEXABLE ??= "true";
process.env.NEXT_PUBLIC_HAWKR_AGENT_ENABLED ??= "false";
process.env.NEXT_PUBLIC_WEB_ORIGIN ??= "https://example.com";
process.env.NEXT_PUBLIC_ADM_ORIGIN ??= "https://admin.example.com";
process.env.WORKSPACE_ORIGIN ??= "https://workspace.example.com";
process.env.API_BASE_URL ??= "http://127.0.0.1:9";
process.env.APP_VERSION ??= "seo-build";

export default defineConfig({
	testDir: "./tests/seo",
	testMatch: "**/*.spec.ts",
	fullyParallel: true,
	retries: process.env.CI ? 2 : 0,
	workers: 1,
	reporter: "list",
	use: {
		baseURL: "http://localhost:3000",
		trace: "on-first-retry",
		actionTimeout: 15_000,
		navigationTimeout: 15_000,
	},
	projects: [
		{
			name: "chromium",
			use: {
				...devices["Desktop Chrome"],
				...(process.env.PW_CHANNEL ? { channel: process.env.PW_CHANNEL } : {}),
			},
		},
	],
	webServer: {
		command: "pnpm build:seo && pnpm start",
		url: "http://localhost:3000",
		reuseExistingServer: !process.env.CI,
		timeout: 300_000,
	},
});
