"use client";

import {
	DEFAULT_REGION_CODE,
	findLocality,
	hasRegionDataset,
} from "@hawkr/twaddr/postal-address";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Controller, useForm } from "react-hook-form";
import { AddressFields } from "@/components/shared/address/AddressFields";
import { BackLink } from "@/components/shared/BackLink";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Input } from "@/components/ui";
import Button, { buttonClasses } from "@/components/ui/Button";
import { changedAddressArea } from "@/lib/addresses/repo";
import {
	type AddressFormValues,
	addressErrorRef,
	addressFormResolver,
	normalizePhone,
} from "@/lib/addresses/schema";
import { safeRedirectPath } from "@/lib/auth/redirect";
import { actionErrorText } from "@/lib/connect/error-text";
import type { ErrorCode } from "@/lib/errors/coded";
import { toastActionResult } from "@/lib/feedback/action-toast";
import {
	formActionFailure,
	formActionSuccess,
} from "@/lib/forms/action-result";
import { useAddresses } from "@/lib/hooks/useAddresses";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

interface AddressFormClientProps {
	mode: "create" | "edit";
	initialId?: string;
}

export default function AddressFormClient({
	mode,
	initialId,
}: AddressFormClientProps) {
	return (
		<React.Suspense fallback={null}>
			<Inner mode={mode} initialId={initialId} />
		</React.Suspense>
	);
}

function Inner({ mode, initialId }: AddressFormClientProps) {
	const defaults = useDefaultErrorText();
	const te = useTranslations("errors.account");
	const router = useObservedRouter("address_form");
	const search = useSearchParams();
	const redirect =
		safeRedirectPath(search?.get("redirect")) || "/account/addresses";
	const {
		addresses,
		create,
		update,
		enabledRegionCodes,
		loading: addressesLoading,
		error: addressesError,
	} = useAddresses();
	const editing =
		mode === "edit" ? addresses.find((a) => a.id === initialId) : undefined;
	const editRecordMissing = mode === "edit" && !addressesLoading && !editing;
	const lockedCounty = mode === "create" ? (search?.get("county") ?? "") : "";
	const lockedTown = mode === "create" ? (search?.get("town") ?? "") : "";
	const linkRegion = mode === "create" ? (search?.get("region") ?? "") : "";
	const lockedRegion =
		enabledRegionCodes.length === 0 || enabledRegionCodes.includes(linkRegion)
			? linkRegion
			: "";
	const areaLocked = hasRegionDataset(lockedRegion)
		? Boolean(findLocality(lockedRegion, lockedTown)) && Boolean(lockedCounty)
		: Boolean(lockedRegion);
	const newRegion = areaLocked
		? lockedRegion
		: (enabledRegionCodes[0] ?? DEFAULT_REGION_CODE);
	const form = useForm<AddressFormValues>({
		resolver: addressFormResolver(editing?.addressLines.join(" ")),
		mode: "onChange",
		defaultValues: {
			receiverName: editing?.receiverName ?? "",
			receiverPhone: editing?.receiverPhone ?? "",
			regionCode: editing?.regionCode ?? newRegion,
			countyCode: editing
				? editing.administrativeArea
				: areaLocked
					? lockedCounty
					: "",
			locality: editing?.locality ?? (areaLocked ? lockedTown : ""),
			postalCode: editing?.postalCode ?? "",
			detail: editing?.addressLines.join(" ") ?? "",
			isDefault: editing?.isDefault ?? false,
		},
	});
	const {
		control,
		formState: { errors, isSubmitting, submitCount, touchedFields },
		handleSubmit,
		register,
		reset,
		setValue,
		trigger,
		watch,
	} = form;
	const [regionCode, countyCode, locality, postalCode] = watch([
		"regionCode",
		"countyCode",
		"locality",
		"postalCode",
	]);
	const [formError, setFormError] = React.useState<string | null>(null);

	React.useEffect(() => {
		if (mode !== "edit" || !editing) return;
		reset({
			receiverName: editing.receiverName,
			receiverPhone: editing.receiverPhone,
			regionCode: editing.regionCode,
			countyCode: editing.administrativeArea,
			locality: editing.locality,
			postalCode: editing.postalCode,
			detail: editing.addressLines.join(" "),
			isDefault: editing.isDefault,
		});
	}, [editing, mode, reset]);

	React.useEffect(() => {
		if (mode !== "create" || areaLocked) return;
		if (enabledRegionCodes.length === 0) return;
		if (enabledRegionCodes.includes(regionCode)) return;
		setValue("regionCode", enabledRegionCodes[0]);
		setValue("countyCode", "");
		setValue("locality", "");
		setValue("postalCode", "");
	}, [mode, areaLocked, enabledRegionCodes, regionCode, setValue]);

	const errorFor = (field: keyof AddressFormValues) => {
		const message =
			touchedFields[field] || submitCount > 0
				? errors[field]?.message
				: undefined;
		return message
			? defaults.coded(
					addressErrorRef(message as ErrorCode, {
						regionCode,
						countyCode,
						locality,
					}),
				)
			: undefined;
	};

	const submitAddress = handleSubmit(async (values) => {
		if (editRecordMissing) {
			setFormError(te("addressMissing"));
			return;
		}
		if (mode === "edit" && !editing) return;
		setFormError(null);
		try {
			const receiverName = values.receiverName.trim();
			const receiverPhone = normalizePhone(
				values.receiverPhone,
				values.regionCode,
			);
			if (editing) {
				const address = changedAddressArea(editing, {
					regionCode: values.regionCode,
					administrativeArea: values.countyCode,
					locality: values.locality,
					postalCode: values.postalCode,
					detail: values.detail,
				});
				await update(editing.id, editing.etag, {
					receiverName,
					receiverPhone,
					isDefault: values.isDefault,
					...(address ? { address } : {}),
				});
			} else {
				await create({
					receiverName,
					receiverPhone,
					regionCode: values.regionCode,
					administrativeArea: values.countyCode,
					locality: values.locality,
					postalCode: values.postalCode,
					addressLines: values.detail.trim() ? [values.detail.trim()] : [],
					isDefault: values.isDefault,
				});
			}
			toastActionResult(formActionSuccess(undefined, "地址已儲存"));
			router.push(redirect);
		} catch (e2) {
			const message = actionErrorText(e2, defaults);
			setFormError(message);
			toastActionResult(formActionFailure(message));
		}
	});

	const bannerError =
		formError ??
		addressesError ??
		(editRecordMissing ? te("addressMissing") : null);

	return (
		<div className="addresses-page">
			<SellerPageShell
				title={mode === "edit" ? "編輯地址" : "新增地址"}
				actions={
					<BackLink
						fallbackHref="/account/addresses"
						className={buttonClasses({
							variant: "bordered",
							color: "default",
							size: "sm",
						})}
					>
						← 返回
					</BackLink>
				}
			>
				<section className="seller-card">
					<form
						className="flex flex-col gap-5"
						onSubmit={submitAddress}
						autoComplete="on"
					>
						<Input
							floatingLabel
							variant="bordered"
							size="lg"
							label="收件人姓名"
							isRequired
							maxLength={30}
							autoComplete="shipping name"
							errorMessage={errorFor("receiverName")}
							isInvalid={Boolean(errorFor("receiverName"))}
							{...register("receiverName")}
						/>

						<Input
							floatingLabel
							variant="bordered"
							size="lg"
							label="聯絡電話"
							type="tel"
							isRequired
							placeholder="09xx-xxx-xxx"
							autoComplete="shipping tel-national"
							maxLength={hasRegionDataset(regionCode) ? undefined : 50}
							errorMessage={errorFor("receiverPhone")}
							isInvalid={Boolean(errorFor("receiverPhone"))}
							{...register("receiverPhone")}
						/>

						<div className="grid grid-cols-2 gap-3 max-[600px]:grid-cols-1">
							<Controller
								control={control}
								name="countyCode"
								render={() => (
									<AddressFields
										areaLocked={areaLocked}
										regionCode={regionCode}
										administrativeArea={countyCode}
										locality={locality}
										postalCode={postalCode}
										enabledRegionCodes={enabledRegionCodes}
										onChange={(next) => {
											setValue("regionCode", next.regionCode, {
												shouldDirty: true,
											});
											setValue("countyCode", next.administrativeArea, {
												shouldDirty: true,
												shouldTouch: next.regionCode === regionCode,
												shouldValidate: true,
											});
											setValue("locality", next.locality, {
												shouldDirty: true,
												shouldTouch: Boolean(next.locality),
												shouldValidate: true,
											});
											setValue("postalCode", next.postalCode, {
												shouldDirty: true,
											});
											if (
												next.regionCode !== regionCode &&
												(touchedFields.receiverPhone || submitCount > 0)
											) {
												void trigger("receiverPhone");
											}
										}}
										administrativeAreaError={errorFor("countyCode")}
										localityError={errorFor("locality")}
										postalCodeError={errorFor("postalCode")}
									/>
								)}
							/>
						</div>

						<div>
							<Input
								floatingLabel
								variant="bordered"
								size="lg"
								label="詳細地址"
								isRequired
								placeholder="信義路一段 1 號 5 樓"
								maxLength={255}
								autoComplete="shipping street-address"
								errorMessage={errorFor("detail")}
								isInvalid={Boolean(errorFor("detail"))}
								{...register("detail")}
							/>
						</div>

						<label className="inline-flex items-center gap-2 text-sm text-foreground-muted cursor-pointer select-none">
							<input
								type="checkbox"
								className="w-[18px] h-[18px] accent-hkui-primary cursor-pointer"
								{...register("isDefault")}
							/>
							<span>設為預設地址</span>
						</label>

						{bannerError && (
							<p
								className="my-4 p-[12px_16px] rounded-hkui-md bg-danger-50 text-danger-700 text-sm"
								role="alert"
							>
								{bannerError}
							</p>
						)}

						<div className="flex gap-2 justify-end mt-3">
							<Button
								href="/account/addresses"
								variant="bordered"
								color="default"
							>
								取消
							</Button>
							<Button
								type="submit"
								disabled={isSubmitting || addressesLoading || editRecordMissing}
								isLoading={isSubmitting}
								loadingLabel="儲存地址中…"
							>
								儲存地址
							</Button>
						</div>
					</form>
				</section>
			</SellerPageShell>
		</div>
	);
}
