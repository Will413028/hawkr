import { describe, expect, it } from "vitest";
import { messagesFor } from "@/lib/intl/config";
import { supportedLocales } from "@/lib/intl/locales";

const KEYS = [
	"homeDescription",
	"marketDescription",
	"feedDescription",
	"aboutDescription",
	"sellerDescription",
	"pricingDescription",
] as const;

describe.each(supportedLocales)("%s page descriptions", (locale) => {
	it.each(KEYS)("%s is 120 to 160 characters", (key) => {
		const { length } = messagesFor(locale).content.meta[key];
		expect(length).toBeGreaterThanOrEqual(120);
		expect(length).toBeLessThanOrEqual(160);
	});
});
