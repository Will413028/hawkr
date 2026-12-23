"use client";

import { fieldMessage } from "@hawkr/api/connect/submit";
import { Carrier } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingCarrier,
	orderingSellerOrderCarrierNameLabel,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import { Dropdown, Input } from "@/components/ui";
import { CARRIERS } from "@/features/orders/components/orderPresentation";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";

export interface CarrierValue {
	carrier: Carrier;
	carrierName: string;
	trackingNo: string;
}

export const EMPTY_CARRIER_VALUE: CarrierValue = {
	carrier: Carrier.UNSPECIFIED,
	carrierName: "",
	trackingNo: "",
};

export function missingCarrierFields(value: CarrierValue) {
	return {
		carrier: value.carrier === Carrier.UNSPECIFIED,
		trackingNo: value.trackingNo.trim() === "",
	};
}

export function CarrierFields({
	value,
	onChange,
	checked,
	fields,
	pathPrefix = "",
}: {
	value: CarrierValue;
	onChange: (next: CarrierValue) => void;
	checked: boolean;
	fields: Parameters<typeof fieldMessage>[0];
	pathPrefix?: string;
}) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const missing = missingCarrierFields(value);
	const carrierError =
		checked && missing.carrier
			? t("carrierRequired")
			: fieldMessage(fields, `${pathPrefix}carrier`);
	const nameError = fieldMessage(fields, `${pathPrefix}carrier_name`);
	const trackingError =
		checked && missing.trackingNo
			? t("trackingRequired")
			: fieldMessage(fields, `${pathPrefix}tracking_no`);

	return (
		<>
			<Dropdown
				label={t("carrier")}
				placeholder={t("carrierPlaceholder")}
				value={
					value.carrier === Carrier.UNSPECIFIED
						? undefined
						: String(value.carrier)
				}
				onChange={(next) =>
					onChange({ ...value, carrier: Number(next) as Carrier })
				}
				items={CARRIERS.map((carrier) => ({
					value: String(carrier),
					label: optionalText(ut, orderingCarrier(carrier)) ?? "",
				}))}
				errorMessage={carrierError}
				isInvalid={Boolean(carrierError)}
			/>
			{value.carrier === Carrier.OTHER ? (
				<Input
					label={ut(orderingSellerOrderCarrierNameLabel())}
					value={value.carrierName}
					onChange={(event) =>
						onChange({ ...value, carrierName: event.target.value })
					}
					errorMessage={nameError}
					isInvalid={Boolean(nameError)}
				/>
			) : null}
			<Input
				label={t("trackingNo")}
				value={value.trackingNo}
				onChange={(event) =>
					onChange({ ...value, trackingNo: event.target.value })
				}
				errorMessage={trackingError}
				isInvalid={Boolean(trackingError)}
			/>
		</>
	);
}
