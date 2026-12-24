import {
	DEFAULT_REGION_CODE,
	findAdministrativeArea,
	findLocality,
	hasRegionDataset,
} from "@hawkr/twaddr/postal-address";
import { zodResolver } from "@hookform/resolvers/zod";
import type { Resolver } from "react-hook-form";
import { z } from "zod";

export function addressFormSchemaFor(
	unchangedDetail?: string,
	regionCode: string = DEFAULT_REGION_CODE,
) {
	const dataset = hasRegionDataset(regionCode);
	const phone = z.string().trim().min(1, "請輸入聯絡電話");
	return z
		.object({
			receiverName: z.string().trim().min(1, "請輸入收件人姓名"),
			receiverPhone: dataset
				? phone.regex(
						/^09\d{8}$|^09\d{2}-\d{3}-\d{3}$/,
						"請輸入 09 開頭的台灣手機號碼",
					)
				: phone.max(50),
			regionCode: z.string().min(1),
			countyCode: dataset
				? z.string().trim().min(1, "請選擇縣市")
				: z.string().trim().max(100),
			locality: dataset
				? z.string().trim().min(1, "請選擇鄉鎮市區")
				: z.string().trim().max(100),
			postalCode: z.string().trim().max(16),
			detail: z.string().trim().min(1, "請輸入詳細地址"),
			isDefault: z.boolean(),
		})
		.superRefine((values, ctx) => {
			if (values.detail.length > 255 && values.detail !== unchangedDetail) {
				ctx.addIssue({
					code: "custom",
					path: ["detail"],
					message: "詳細地址最長 255 字",
				});
			}
			if (!dataset) return;
			const county = findAdministrativeArea(regionCode, values.countyCode);
			if (values.countyCode && !county) {
				ctx.addIssue({
					code: "custom",
					path: ["countyCode"],
					message: "縣市不在台灣行政區清單內",
				});
			}

			if (values.locality) {
				const town = findLocality(regionCode, values.locality);
				if (!town) {
					ctx.addIssue({
						code: "custom",
						path: ["locality"],
						message: "鄉鎮市區不在台灣行政區清單內",
					});
				} else if (
					values.countyCode &&
					town.administrativeArea !== values.countyCode
				) {
					ctx.addIssue({
						code: "custom",
						path: ["locality"],
						message: `「${town.name}」不屬於「${county?.name ?? values.countyCode}」`,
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

export function normalizePhone(value: string, regionCode: string): string {
	return hasRegionDataset(regionCode)
		? value.replace(/[^\d]/g, "")
		: value.trim();
}
