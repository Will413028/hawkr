import {
	DEFAULT_REGION_CODE,
	findAdministrativeArea,
	findLocality,
	hasRegionDataset,
} from "@hawkr/twaddr/postal-address";
import { zodResolver } from "@hookform/resolvers/zod";
import type { Resolver } from "react-hook-form";
import { z } from "zod";
import { type ErrorCode, type ErrorRef, errorRef } from "@/lib/errors/coded";

export function addressFormSchemaFor(
	unchangedDetail?: string,
	regionCode: string = DEFAULT_REGION_CODE,
) {
	const dataset = hasRegionDataset(regionCode);
	const phone = z
		.string()
		.trim()
		.min(1, "account.phoneRequired" satisfies ErrorCode);
	return z
		.object({
			receiverName: z
				.string()
				.trim()
				.min(1, "account.receiverNameRequired" satisfies ErrorCode),
			receiverPhone: dataset
				? phone.regex(
						/^09\d{8}$|^09\d{2}-\d{3}-\d{3}$/,
						"account.mobileInvalid" satisfies ErrorCode,
					)
				: phone.max(50, "account.fieldTooLong" satisfies ErrorCode),
			regionCode: z.string().min(1),
			countyCode: dataset
				? z
						.string()
						.trim()
						.min(1, "account.countyRequired" satisfies ErrorCode)
				: z
						.string()
						.trim()
						.max(100, "account.fieldTooLong" satisfies ErrorCode),
			locality: dataset
				? z
						.string()
						.trim()
						.min(1, "account.localityRequired" satisfies ErrorCode)
				: z
						.string()
						.trim()
						.max(100, "account.fieldTooLong" satisfies ErrorCode),
			postalCode: z
				.string()
				.trim()
				.max(16, "account.fieldTooLong" satisfies ErrorCode),
			detail: z
				.string()
				.trim()
				.min(1, "account.detailRequired" satisfies ErrorCode),
			isDefault: z.boolean(),
		})
		.superRefine((values, ctx) => {
			if (values.detail.length > 255 && values.detail !== unchangedDetail) {
				ctx.addIssue({
					code: "custom",
					path: ["detail"],
					message: "account.detailTooLong" satisfies ErrorCode,
				});
			}
			if (!dataset) return;
			const county = findAdministrativeArea(regionCode, values.countyCode);
			if (values.countyCode && !county) {
				ctx.addIssue({
					code: "custom",
					path: ["countyCode"],
					message: "account.countyUnknown" satisfies ErrorCode,
				});
			}

			if (values.locality) {
				const town = findLocality(regionCode, values.locality);
				if (!town) {
					ctx.addIssue({
						code: "custom",
						path: ["locality"],
						message: "account.localityUnknown" satisfies ErrorCode,
					});
				} else if (
					values.countyCode &&
					town.administrativeArea !== values.countyCode
				) {
					ctx.addIssue({
						code: "custom",
						path: ["locality"],
						message: "account.localityOutsideCounty" satisfies ErrorCode,
					});
				}
			}
		});
}

export const addressFormSchema = addressFormSchemaFor();

export type AddressFormValues = z.infer<typeof addressFormSchema>;

export function addressFormResolver(
	unchangedDetail?: string,
): Resolver<AddressFormValues> {
	return (values, context, options) =>
		zodResolver(addressFormSchemaFor(unchangedDetail, values.regionCode))(
			values,
			context,
			options,
		);
}

export function addressErrorRef(
	code: ErrorCode,
	values: { regionCode: string; countyCode: string; locality: string },
): ErrorRef {
	if (code !== "account.localityOutsideCounty") return errorRef(code);
	const county = findAdministrativeArea(values.regionCode, values.countyCode);
	const town = findLocality(values.regionCode, values.locality);
	return errorRef(code, {
		town: town?.name ?? values.locality,
		county: county?.name ?? values.countyCode,
	});
}

export function normalizePhone(value: string, regionCode: string): string {
	return hasRegionDataset(regionCode)
		? value.replace(/[^\d]/g, "")
		: value.trim();
}
