"use client";

import { Carrier } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { orderingReturnRequestShipBackAction } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import AfterSaleSubmitError from "@/features/after-sales/components/AfterSaleSubmitError";
import {
	CarrierFields,
	EMPTY_CARRIER_VALUE,
	missingCarrierFields,
} from "@/features/after-sales/components/CarrierFields";
import {
	useRefreshBuyerAfterSales,
	useShipReturn,
} from "@/lib/hooks/useAfterSales";
import { useUiText } from "@/lib/i18n/ui-text";
import { afterSaleFailure } from "@/lib/orders/after-sale-error";

export default function ShipmentForm({
	returnRequestId,
	fromLabel = false,
}: {
	returnRequestId: string;
	fromLabel?: boolean;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const ship = useShipReturn();
	const refresh = useRefreshBuyerAfterSales();
	const [value, setValue] = React.useState(EMPTY_CARRIER_VALUE);
	const [checked, setChecked] = React.useState(false);
	const failure = ship.error ? afterSaleFailure(ship.error) : null;
	const fields = failure?.kind === "fields" ? failure.fields : {};
	const busy = ship.isPending || ship.isSuccess;

	const submit = (event: React.FormEvent) => {
		event.preventDefault();
		if (busy) return;
		if (fromLabel) {
			ship.mutate({ returnRequestId });
			return;
		}
		setChecked(true);
		const missing = missingCarrierFields(value);
		if (missing.carrier || missing.trackingNo) return;
		ship.mutate({
			returnRequestId,
			carrier: value.carrier,
			carrierName: value.carrier === Carrier.OTHER ? value.carrierName : "",
			trackingNo: value.trackingNo,
		});
	};

	return (
		<form noValidate className="flex flex-col gap-3" onSubmit={submit}>
			{fromLabel ? null : (
				<CarrierFields
					value={value}
					onChange={(next) => {
						setValue(next);
						setChecked(false);
					}}
					checked={checked}
					fields={fields}
				/>
			)}
			<AfterSaleSubmitError
				error={ship.error}
				onRefresh={() => {
					ship.reset();
					void refresh();
				}}
				shownFields={
					fromLabel ? [] : ["carrier", "carrier_name", "tracking_no"]
				}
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
