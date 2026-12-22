"use client";

import type {
	OrderRecipient,
	OrderShipment,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { useUiText } from "@/lib/i18n/ui-text";
import { addressText, carrierText, formatOrderTime } from "./orderPresentation";

const TERM = "m-0 text-[0.8125rem] text-hk-muted";
const VALUE = "m-0 break-words text-sm text-hk-body";

export default function OrderShippingInfo({
	recipient,
	shippingOptionName,
	shipments,
}: {
	recipient?: OrderRecipient;
	shippingOptionName: string;
	shipments: readonly OrderShipment[];
}) {
	const t = useTranslations("orders.shipping");
	const ut = useUiText();
	const [copied, setCopied] = React.useState<string | null>(null);
	const address = addressText(recipient?.address);

	const copy = async (trackingNo: string) => {
		try {
			await navigator.clipboard.writeText(trackingNo);
			setCopied(trackingNo);
		} catch {
			setCopied(null);
		}
	};

	return (
		<section className="bg-content1 border border-divider rounded-hkui-lg p-5">
			<h2 className="text-base font-semibold mb-3">{t("title")}</h2>
			<dl className="m-0 grid grid-cols-[72px_minmax(0,1fr)] gap-x-4 gap-y-2">
				{recipient ? (
					<>
						<dt className={TERM}>{t("recipient")}</dt>
						<dd className={VALUE}>{recipient.name}</dd>
						<dt className={TERM}>{t("phone")}</dt>
						<dd className={VALUE}>{recipient.phone}</dd>
						{address ? (
							<>
								<dt className={TERM}>{t("address")}</dt>
								<dd className={VALUE}>{address}</dd>
							</>
						) : null}
					</>
				) : null}
				{shippingOptionName ? (
					<>
						<dt className={TERM}>{t("option")}</dt>
						<dd className={VALUE}>{shippingOptionName}</dd>
					</>
				) : null}
			</dl>
			{shipments.map((shipment) => (
				<div
					key={`${shipment.carrier}-${shipment.trackingNo}`}
					className="mt-3 pt-3 border-t border-divider flex flex-wrap items-center gap-2 text-sm text-hk-body"
				>
					<span>{carrierText(ut, shipment)}</span>
					<span className="break-all font-semibold">{shipment.trackingNo}</span>
					<Button
						size="sm"
						variant="bordered"
						color="default"
						onClick={() => void copy(shipment.trackingNo)}
					>
						{copied === shipment.trackingNo ? t("copied") : t("copy")}
					</Button>
					{shipment.shippedAt ? (
						<time className="basis-full text-xs text-hk-muted">
							{formatOrderTime(shipment.shippedAt)}
						</time>
					) : null}
				</div>
			))}
		</section>
	);
}
