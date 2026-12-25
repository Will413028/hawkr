import { describe, expect, it } from "vitest";
import {
	addressErrorRef,
	addressFormSchema,
	addressFormSchemaFor,
} from "@/lib/addresses/schema";

describe("addressFormSchema", () => {
	it("accepts a valid Taiwan mobile and town pair", () => {
		const result = addressFormSchema.safeParse({
			receiverName: "王小明",
			receiverPhone: "0912-345-678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "63000",
			locality: "63000020",
			detail: "信義路一段 1 號",
			isDefault: true,
		});

		expect(result.success).toBe(true);
	});

	it("rejects a town that does not belong to the selected county", () => {
		const result = addressFormSchema.safeParse({
			receiverName: "王小明",
			receiverPhone: "0912345678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "63000",
			locality: "66000060",
			detail: "信義路一段 1 號",
			isDefault: false,
		});

		expect(result.success).toBe(false);
		expect(result.error?.flatten().fieldErrors.locality).toContain(
			"account.localityOutsideCounty",
		);
		expect(
			addressErrorRef("account.localityOutsideCounty", {
				regionCode: "TW",
				countyCode: "63000",
				locality: "66000060",
			}).values,
		).toEqual({ town: "西屯區", county: "臺北市" });
	});

	it("rejects an unknown county and an unknown town code", () => {
		const result = addressFormSchema.safeParse({
			receiverName: "王小明",
			receiverPhone: "0912345678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "99999",
			locality: "99999999",
			detail: "信義路一段 1 號",
			isDefault: false,
		});

		expect(result.success).toBe(false);
		const errors = result.error?.flatten().fieldErrors;
		expect(errors?.countyCode).toContain("account.countyUnknown");
		expect(errors?.locality).toContain("account.localityUnknown");
	});

	it("rejects an empty town code instead of sending it", () => {
		const result = addressFormSchema.safeParse({
			receiverName: "王小明",
			receiverPhone: "0912345678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "63000",
			locality: "",
			detail: "信義路一段 1 號",
			isDefault: false,
		});

		expect(result.success).toBe(false);
		expect(result.error?.flatten().fieldErrors.locality).toContain(
			"account.localityRequired",
		);
	});

	it("rejects a detail longer than 255", () => {
		const result = addressFormSchema.safeParse({
			receiverName: "王小明",
			receiverPhone: "0912345678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "63000",
			locality: "63000020",
			detail: "路".repeat(256),
			isDefault: false,
		});

		expect(result.success).toBe(false);
		expect(result.error?.flatten().fieldErrors.detail).toContain(
			"account.detailTooLong",
		);
	});

	it("rejects non-mobile Taiwan phone numbers", () => {
		const result = addressFormSchema.safeParse({
			receiverName: "王小明",
			receiverPhone: "0212345678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "63000",
			locality: "63000020",
			detail: "信義路一段 1 號",
			isDefault: false,
		});

		expect(result.success).toBe(false);
		expect(result.error?.flatten().fieldErrors.receiverPhone).toContain(
			"account.mobileInvalid",
		);
	});

	it("accepts a one-character detail and rejects an empty one", () => {
		const base = {
			receiverName: "王小明",
			receiverPhone: "0912345678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "63000",
			locality: "63000020",
			isDefault: false,
		};
		expect(addressFormSchema.safeParse({ ...base, detail: "1" }).success).toBe(
			true,
		);
		for (const detail of ["", "   "]) {
			const result = addressFormSchema.safeParse({ ...base, detail });
			expect(result.success).toBe(false);
			expect(result.error?.flatten().fieldErrors.detail).toContain(
				"account.detailRequired",
			);
		}
	});
	it("accepts one-character and long receiver names; the length cap is the server's", () => {
		const base = {
			receiverPhone: "0912-345-678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "63000",
			locality: "63000020",
			detail: "信義路一段 1 號",
			isDefault: false,
		};
		expect(
			addressFormSchema.safeParse({ ...base, receiverName: "王" }).success,
		).toBe(true);
		expect(
			addressFormSchema.safeParse({ ...base, receiverName: "王".repeat(100) })
				.success,
		).toBe(true);
	});

	it("applies the 255 cap to a changed detail but not to an unchanged merged one", () => {
		const long = `${"一".repeat(150)} ${"二".repeat(150)}`;
		const base = {
			receiverName: "王小明",
			receiverPhone: "0912345678",
			regionCode: "TW",
			postalCode: "",
			countyCode: "63000",
			locality: "63000020",
			isDefault: false,
			detail: long,
		};
		expect(addressFormSchemaFor(long).safeParse(base).success).toBe(true);
		expect(addressFormSchemaFor().safeParse(base).success).toBe(false);
		expect(
			addressFormSchemaFor(long).safeParse({ ...base, detail: `${long}三` })
				.success,
		).toBe(false);
	});

	it("requires only the name, phone and line for a country without a dataset", () => {
		const base = {
			receiverName: "佐藤",
			receiverPhone: "+81 90 1234 5678",
			regionCode: "JP",
			countyCode: "",
			locality: "",
			postalCode: "",
			detail: "千代田 1-1",
			isDefault: false,
		};
		const schema = addressFormSchemaFor(undefined, "JP");
		expect(schema.safeParse(base).success).toBe(true);
		for (const patch of [
			{ receiverPhone: "" },
			{ receiverPhone: "1".repeat(51) },
			{ countyCode: "字".repeat(101) },
			{ locality: "字".repeat(101) },
			{ postalCode: "1".repeat(17) },
			{ detail: "" },
		]) {
			expect(schema.safeParse({ ...base, ...patch }).success).toBe(false);
		}
	});
});
