"use client";

import type {
	OrderRecipient,
	OrderShipment,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { orderingOrderRecipientRemovedNotice } from "@hawkr/ui-text/keys";
import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { useUiText } from "@/lib/i18n/ui-text";
import { addressText, carrierText, formatOrderTime } from "./orderPresentation";

const TERM = "m-0 text-[0.8125rem] text-hk-muted";
const VALUE = "m-0 break-words text-sm text-hk-body";

export default function OrderShippingInfo({
	recipient,
	recipientRemoved,
	shippingOptionName,
	shipments,
	copyableContact = false,
	contactAction,
}: {
	recipient?: OrderRecipient;
	recipientRemoved: boolean;
	shippingOptionName: string;
	shipments: readonly OrderShipment[];
	copyableContact?: boolean;
	contactAction?: React.ReactNode;
}) {
	const t = useTranslations("orders.shipping");
	const ut = useUiText();
	const locale = useLocale();
	const [copied, setCopied] = React.useState<string | null>(null);
	const address = addressText(recipient?.address, locale);

	const copy = async (value: string) => {
		try {
			await navigator.clipboard.writeText(value);
			setCopied(value);
		} catch {
			setCopied(null);
		}
	};
	const copyButton = (value: string) => (
		<Button
			size="sm"
			variant="bordered"
			color="default"
			onClick={() => void copy(value)}
		>
			{copied === value ? t("copied") : t("copy")}
		</Button>
	);
	const contactValue = (value: string) =>
		copyableContact && value ? (
			<dd className={`${VALUE} flex flex-wrap items-center gap-2`}>
				<span>{value}</span>
				{copyButton(value)}
			</dd>
		) : (
			<dd className={VALUE}>{value}</dd>
		);

	return (
		<section className="bg-content1 border border-divider rounded-hkui-lg p-5">
			<h2 className="text-base font-semibold mb-3">{t("title")}</h2>
			<dl className="m-0 grid grid-cols-[72px_minmax(0,1fr)] gap-x-4 gap-y-2">
				{recipientRemoved ? (
					address ? (
						<>
							<dt className={TERM}>{t("address")}</dt>
							<dd className={VALUE}>{address}</dd>
						</>
					) : null
				) : recipient ? (
					<>
						<dt className={TERM}>{t("recipient")}</dt>
						<dd className={VALUE}>{recipient.name}</dd>
						<dt className={TERM}>{t("phone")}</dt>
						{contactValue(recipient.phone)}
						{address ? (
							<>
								<dt className={TERM}>{t("address")}</dt>
								{contactValue(address)}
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
			{recipientRemoved ? (
				<p className="m-0 mt-2 text-sm text-hk-muted">
					{ut(orderingOrderRecipientRemovedNotice())}
				</p>
			) : null}
			{contactAction}
			{shipments.map((shipment) => (
				<div
					key={`${shipment.carrier}-${shipment.trackingNo}`}
					className="mt-3 pt-3 border-t border-divider flex flex-wrap items-center gap-2 text-sm text-hk-body"
				>
					<span>{carrierText(ut, shipment)}</span>
					<span className="break-all font-semibold">{shipment.trackingNo}</span>
					{copyButton(shipment.trackingNo)}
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
