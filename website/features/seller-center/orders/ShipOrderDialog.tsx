"use client";

import { fieldMessage, submitError } from "@hawkr/api/connect/submit";
import { Carrier } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingCarrier,
	orderingSellerOrderCarrierNameLabel,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Dialog, Dropdown, Input } from "@/components/ui";
import Button from "@/components/ui/Button";
import { useShipOrder } from "@/lib/hooks/useSellerOrders";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { useNotificationToast } from "@/lib/notifications/toast-context";

const CARRIERS: readonly Carrier[] = [
	Carrier.BLACK_CAT,
	Carrier.HSINCHU_LOGISTICS,
	Carrier.CHUNGHWA_POST,
	Carrier.KERRY_TJ_LOGISTICS,
	Carrier.ECAN,
	Carrier.SEVEN_ELEVEN,
	Carrier.FAMILY_MART,
	Carrier.HILIFE,
	Carrier.OK_MART,
	Carrier.OTHER,
];

interface Props {
	orderNo: string;
	onClose: () => void;
	onShipped?: () => void;
}

export default function ShipOrderDialog({
	orderNo,
	onClose,
	onShipped,
}: Props) {
	const t = useTranslations("sellerOrders.dialog");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const toast = useNotificationToast();
	const ship = useShipOrder();
	const [carrier, setCarrier] = React.useState<Carrier>(Carrier.UNSPECIFIED);
	const [carrierName, setCarrierName] = React.useState("");
	const [trackingNo, setTrackingNo] = React.useState("");
	const [fields, setFields] = React.useState<Record<string, string>>({});
	const [message, setMessage] = React.useState("");
	const other = carrier === Carrier.OTHER;
	const attempt = React.useRef({ content: "", requestId: "" });

	const submit = async (event: React.FormEvent) => {
		event.preventDefault();
		if (ship.isPending) return;
		setFields({});
		setMessage("");
		const input = {
			orderNo,
			carrier,
			carrierName: other ? carrierName : "",
			trackingNo,
		};
		const content = JSON.stringify(input);
		if (attempt.current.content !== content) {
			attempt.current = { content, requestId: crypto.randomUUID() };
		}
		try {
			await ship.mutateAsync({
				...input,
				requestId: attempt.current.requestId,
			});
		} catch (err) {
			const failure = submitError(err, defaults);
			if (failure.kind === "fields") {
				setFields(failure.fields);
				const shown = ["carrier", "carrier_name", "tracking_no"].some((path) =>
					fieldMessage(failure.fields, path),
				);
				if (!shown) setMessage(failure.message ?? "");
			} else if (failure.kind === "message") {
				setMessage(failure.message);
			}
			return;
		}
		toast.show({ title: t("shipped") });
		onShipped?.();
		onClose();
	};

	return (
		<Dialog
			open
			onClose={onClose}
			title={t("title")}
			isDismissable={!ship.isPending}
			className="max-sm:max-w-full"
		>
			<form
				noValidate
				className="flex flex-col gap-3"
				onSubmit={(event) => void submit(event)}
			>
				<Dropdown
					label={t("carrier")}
					placeholder={t("carrierPlaceholder")}
					value={carrier === Carrier.UNSPECIFIED ? undefined : String(carrier)}
					onChange={(value) => setCarrier(Number(value) as Carrier)}
					items={CARRIERS.map((value) => ({
						value: String(value),
						label: optionalText(ut, orderingCarrier(value)) ?? "",
					}))}
					errorMessage={fieldMessage(fields, "carrier")}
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
					onChange={(event) => setTrackingNo(event.target.value)}
					errorMessage={fieldMessage(fields, "tracking_no")}
					isInvalid={Boolean(fieldMessage(fields, "tracking_no"))}
				/>
				<p className="m-0 text-[0.8125rem] text-hk-muted">
					{t("irreversible")}
				</p>
				{message ? (
					<p className="m-0 text-sm text-danger-700" role="alert">
						{message}
					</p>
				) : null}
				<div className="flex justify-end gap-2">
					<Button
						type="button"
						variant="bordered"
						color="default"
						onClick={onClose}
						disabled={ship.isPending}
					>
						{t("cancel")}
					</Button>
					<Button
						type="submit"
						isLoading={ship.isPending}
						loadingLabel={t("pending")}
					>
						{t("submit")}
					</Button>
				</div>
			</form>
		</Dialog>
	);
}
