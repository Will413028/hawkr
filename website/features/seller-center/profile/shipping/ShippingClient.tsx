"use client";

import { fieldMessage, submitError } from "@hawkr/api/connect/submit";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { Dropdown } from "@/components/ui/Dropdown";
import { Input } from "@/components/ui/Input";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import {
	fetchMyShippingFee,
	saveMyShippingFee,
} from "@/lib/seller/shipping-fee";

export default function ShippingClient() {
	const t = useTranslations("sellerShippingFee");
	const defaults = useDefaultErrorText();
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const query = useQuery({
		queryKey: queryKeys.seller.shippingFee(identity),
		queryFn: fetchMyShippingFee,
		staleTime: 30_000,
	});
	const settings = query.data;
	const [flatFee, setFlatFee] = React.useState("");
	const [threshold, setThreshold] = React.useState("");
	const [handlingDays, setHandlingDays] = React.useState("3");
	const [fieldErrors, setFieldErrors] = React.useState<Record<string, string>>(
		{},
	);
	const [submitFailure, setSubmitFailure] = React.useState<string | null>(null);
	const [latestComparison, setLatestComparison] = React.useState<string | null>(
		null,
	);
	const [saving, setSaving] = React.useState(false);
	const [etag, setEtag] = React.useState<string | undefined>();

	React.useEffect(() => {
		if (query.data === undefined) return;
		setFlatFee(query.data?.flatFee?.toString() ?? "");
		setThreshold(query.data?.freeShippingThreshold?.toString() ?? "");
		setHandlingDays(query.data?.handlingDays.toString() ?? "3");
		setEtag(query.data?.etag);
	}, [query.data]);

	const submit = async (event: React.FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		setFieldErrors({});
		setSubmitFailure(null);
		setLatestComparison(null);
		setSaving(true);
		try {
			const saved = await saveMyShippingFee({
				flatFee: BigInt(flatFee),
				freeShippingThreshold: threshold === "" ? undefined : BigInt(threshold),
				handlingDays: Number(handlingDays),
				etag: etag ?? "",
			});
			setEtag(saved.etag);
			queryClient.setQueryData(queryKeys.seller.shippingFee(identity), saved);
			void queryClient.invalidateQueries({
				queryKey: queryKeys.seller.onboarding(identity),
			});
		} catch (error) {
			const failure = submitError(
				error,
				defaults,
				SellerAppService.method.saveMyShippingFee,
			);
			if (failure.kind === "fields") {
				setFieldErrors(failure.fields);
				setSubmitFailure(failure.message ?? null);
			} else if (failure.kind === "message") setSubmitFailure(failure.message);
			else {
				try {
					const latest = await fetchMyShippingFee();
					const comparison = latest
						? latest.freeShippingThreshold !== undefined
							? t("latestWithThreshold", {
									flatFee: latest.flatFee?.toLocaleString("en-US") ?? "0",
									threshold:
										latest.freeShippingThreshold.toLocaleString("en-US"),
									days: latest.handlingDays,
								})
							: t("latestWithoutThreshold", {
									flatFee: latest.flatFee?.toLocaleString("en-US") ?? "0",
									days: latest.handlingDays,
								})
						: t("latestUnconfigured");
					setLatestComparison(comparison);
					setEtag(latest?.etag);
					setSubmitFailure(t("versionConflict"));
				} catch {
					setLatestComparison(null);
					setSubmitFailure(t("loadFailed"));
				}
			}
		} finally {
			setSaving(false);
		}
	};

	return (
		<SellerPageShell title={t("title")}>
			{query.isLoading ? <p role="status">{t("loading")}</p> : null}
			{query.error ? (
				<div role="alert">
					<p>{t("loadFailed")}</p>
					<Button onClick={() => void query.refetch()}>{t("retry")}</Button>
				</div>
			) : null}
			{!query.isLoading && !query.error ? (
				<form className="seller-card space-y-5" onSubmit={submit}>
					<div>
						<Input
							id="shipping-flat-fee"
							label={t("flatFee")}
							type="number"
							inputMode="numeric"
							min="0"
							step="1"
							required
							value={flatFee}
							onChange={(event) => setFlatFee(event.target.value)}
							isInvalid={Boolean(
								fieldMessage(fieldErrors, "settings.flat_fee", "flat_fee"),
							)}
							errorMessage={fieldMessage(
								fieldErrors,
								"settings.flat_fee",
								"flat_fee",
							)}
						/>
					</div>
					<div>
						<Input
							id="shipping-threshold"
							label={t("threshold")}
							description={t("thresholdHelp")}
							type="number"
							inputMode="numeric"
							min="1"
							step="1"
							value={threshold}
							onChange={(event) => setThreshold(event.target.value)}
							isInvalid={Boolean(
								fieldMessage(
									fieldErrors,
									"settings.free_shipping_threshold",
									"free_shipping_threshold",
								),
							)}
							errorMessage={fieldMessage(
								fieldErrors,
								"settings.free_shipping_threshold",
								"free_shipping_threshold",
							)}
						/>
					</div>
					<div>
						<Dropdown
							id="shipping-handling-days"
							label={t("handlingDays")}
							value={handlingDays}
							onChange={setHandlingDays}
							items={Array.from({ length: 7 }, (_, index) => {
								const days = index + 1;
								return { value: String(days), label: t("days", { days }) };
							})}
							description={t("handlingDaysHelp")}
							isInvalid={Boolean(
								fieldMessage(
									fieldErrors,
									"settings.handling_days",
									"handling_days",
								),
							)}
							errorMessage={fieldMessage(
								fieldErrors,
								"settings.handling_days",
								"handling_days",
							)}
						/>
					</div>
					{latestComparison ? <p role="status">{latestComparison}</p> : null}
					{submitFailure ? <p role="alert">{submitFailure}</p> : null}
					<Button
						type="submit"
						disabled={
							saving ||
							!/^\d+$/.test(flatFee) ||
							(threshold !== "" &&
								(!/^[1-9]\d*$/.test(threshold) || Number(flatFee) === 0))
						}
						isLoading={saving}
						loadingLabel={t("saving")}
					>
						{t("save")}
					</Button>
					{settings ? <span className="sr-only">{t("configured")}</span> : null}
				</form>
			) : null}
		</SellerPageShell>
	);
}
