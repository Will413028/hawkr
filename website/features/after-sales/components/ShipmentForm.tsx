"use client";

import { fieldMessage } from "@hawkr/api/connect/submit";
import { Carrier } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingCarrier,
	orderingReturnRequestShipBackAction,
	orderingSellerOrderCarrierNameLabel,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Dropdown, Input } from "@/components/ui";
import Button from "@/components/ui/Button";
import AfterSaleSubmitError from "@/features/after-sales/components/AfterSaleSubmitError";
import { CARRIERS } from "@/features/orders/components/orderPresentation";
import {
	useRefreshBuyerAfterSales,
	useShipReturn,
} from "@/lib/hooks/useAfterSales";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import { afterSaleFailure } from "@/lib/orders/after-sale-error";

export default function ShipmentForm({
	returnRequestId,
}: {
	returnRequestId: string;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const ship = useShipReturn();
	const refresh = useRefreshBuyerAfterSales();
	const [carrier, setCarrier] = React.useState<Carrier>(Carrier.UNSPECIFIED);
	const [carrierName, setCarrierName] = React.useState("");
	const [trackingNo, setTrackingNo] = React.useState("");
	const [errors, setErrors] = React.useState({ carrier: "", tracking: "" });
	const other = carrier === Carrier.OTHER;
	const failure = ship.error ? afterSaleFailure(ship.error) : null;
	const fields = failure?.kind === "fields" ? failure.fields : {};
	const busy = ship.isPending || ship.isSuccess;

	const submit = (event: React.FormEvent) => {
		event.preventDefault();
		if (busy) return;
		const next = {
			carrier: carrier === Carrier.UNSPECIFIED ? t("carrierRequired") : "",
			tracking: trackingNo.trim() === "" ? t("trackingRequired") : "",
		};
		setErrors(next);
		if (next.carrier || next.tracking) return;
		ship.mutate({
			returnRequestId,
			carrier,
			carrierName: other ? carrierName : "",
			trackingNo,
		});
	};

	return (
		<form noValidate className="flex flex-col gap-3" onSubmit={submit}>
			<Dropdown
				label={t("carrier")}
				placeholder={t("carrierPlaceholder")}
				value={carrier === Carrier.UNSPECIFIED ? undefined : String(carrier)}
				onChange={(value) => {
					setCarrier(Number(value) as Carrier);
					setErrors((current) => ({ ...current, carrier: "" }));
				}}
				items={CARRIERS.map((value) => ({
					value: String(value),
					label: optionalText(ut, orderingCarrier(value)) ?? "",
				}))}
				errorMessage={errors.carrier || fieldMessage(fields, "carrier")}
				isInvalid={Boolean(errors.carrier)}
			/>
			{other ? (
				<Input
					label={ut(orderingSellerOrderCarrierNameLabel())}
					value={carrierName}
					onChange={(event) => setCarrierName(event.target.value)}
					errorMessage={fieldMessage(fields, "carrier_name")}
					isInvalid={Boolean(fieldMessage(fields, "carrier_name"))}
				/>
			) : null}
			<Input
				label={t("trackingNo")}
				value={trackingNo}
				onChange={(event) => {
					setTrackingNo(event.target.value);
					setErrors((current) => ({ ...current, tracking: "" }));
				}}
				errorMessage={errors.tracking || fieldMessage(fields, "tracking_no")}
				isInvalid={Boolean(
					errors.tracking || fieldMessage(fields, "tracking_no"),
				)}
			/>
			<AfterSaleSubmitError
				error={ship.error}
				onRefresh={() => {
					ship.reset();
					void refresh();
				}}
				shownFields={["carrier", "carrier_name", "tracking_no"]}
			/>
			<div className="flex justify-end">
				<Button
					type="submit"
					disabled={busy}
					isLoading={ship.isPending}
					loadingLabel={t("submitting")}
				>
					{ut(orderingReturnRequestShipBackAction())}
				</Button>
			</div>
		</form>
	);
}
