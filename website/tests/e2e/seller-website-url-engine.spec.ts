import { expect, test } from "@playwright/test";
import {
	isValidHostname,
	isValidWebsiteUrl,
} from "../../lib/seller/website-url";

const REJECTED = [
	"https://not a url",
	"https://exa mple.com/x",
	"https://not%20a%20url",
	"https://not!a!url",
	"https://a*b",
];

const ACCEPTED = [
	"https://example.com",
	"http://example.com/shop",
	"https://例子.tw",
	"https://example.com.",
	"https://my_site.example.com",
	"http://[::1]",
	"https://example.com/my page",
];

const SHIPPED_SOURCE = [
	isValidHostname.toString(),
	isValidWebsiteUrl.toString(),
	"window.__sellerWebsiteUrl = { isValidWebsiteUrl };",
].join("\n");

declare global {
	interface Window {
		__sellerWebsiteUrl?: { isValidWebsiteUrl: (raw: string) => boolean };
	}
}

test.describe("官方網站驗證在真實瀏覽器引擎下成立", { tag: ["@ui"] }, () => {
	test("shipped isValidWebsiteUrl agrees with Node inside the browser", async ({
		page,
	}) => {
		await page.goto("about:blank");
		await page.addScriptTag({ content: SHIPPED_SOURCE });

		const result = await page.evaluate(
			({ rejected, accepted }) => {
				const shipped = window.__sellerWebsiteUrl;
				if (!shipped) throw new Error("shipped source failed to load");
				const parse = (raw: string) => {
					try {
						return new URL(raw).hostname;
					} catch {
						return "THROW";
					}
				};
				return {
					rejectedVerdicts: rejected.map((c) => shipped.isValidWebsiteUrl(c)),
					acceptedVerdicts: accepted.map((c) => shipped.isValidWebsiteUrl(c)),
					parsedHosts: rejected.map(parse),
				};
			},
			{ rejected: REJECTED, accepted: ACCEPTED },
		);

		expect(result.parsedHosts).toEqual([
			"not%20a%20url",
			"exa%20mple.com",
			"not%20a%20url",
			"not!a!url",
			"a%2Ab",
		]);

		expect(REJECTED.filter((_, i) => result.rejectedVerdicts[i])).toEqual([]);
		expect(ACCEPTED.filter((_, i) => !result.acceptedVerdicts[i])).toEqual([]);
		for (const raw of REJECTED) expect(isValidWebsiteUrl(raw)).toBe(false);
		for (const raw of ACCEPTED) expect(isValidWebsiteUrl(raw)).toBe(true);
	});
});
