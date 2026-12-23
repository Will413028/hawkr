"use client";

import type { SellerFacingRfq } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { formatMoney } from "@hawkr/api/proto/money";
import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import AppImage from "@/components/shared/AppImage";
import { Dialog } from "@/components/ui";
import { unitLabel } from "@/features/procurement-assistant/unit-label";
import { useUiText } from "@/lib/i18n/ui-text";
import { calendarDateText, deliveryAreaText, itemTitle } from "./presentation";

function Row({
	label,
	children,
}: {
	label: string;
	children: React.ReactNode;
}) {
	return (
		<div className="grid grid-cols-[7rem_1fr] gap-2">
			<dt className="text-hk-muted">{label}</dt>
			<dd className="m-0 min-w-0 whitespace-pre-wrap break-words">
				{children}
			</dd>
		</div>
	);
}

export default function BuyerRequestCard({ rfq }: { rfq: SellerFacingRfq }) {
	const t = useTranslations("sellerRfqs");
	const locale = useLocale();
	const ut = useUiText();
	const [enlarged, setEnlarged] = React.useState<number | null>(null);
	const unit = unitLabel(ut, rfq.unit);
	const low = rfq.buyerRequestedRange?.lowerBoundAmount;
	const high = rfq.buyerRequestedRange?.upperBoundAmount;
	const enlargedImage =
		enlarged === null ? undefined : rfq.referenceImages[enlarged]?.image;

	return (
		<section className="seller-orders__card p-4" aria-label={t("requestTitle")}>
			<h2 className="m-0 mb-3 text-base font-bold">{t("requestTitle")}</h2>
			<dl className="m-0 flex flex-col gap-2 text-sm">
				<Row label={t("columns.item")}>
					{itemTitle(rfq)}
					{rfq.item && rfq.itemLabel ? ` (${rfq.itemLabel})` : ""}
				</Row>
				{rfq.spec ? <Row label={t("spec")}>{rfq.spec}</Row> : null}
				<Row label={t("columns.quantity")}>
					{rfq.quantity === undefined
						? t("notProvided")
						: `${rfq.quantity} ${unit}`}
				</Row>
				{rfq.referenceImages.length > 0 ? (
					<Row label={t("referenceImages")}>
						<span className="flex flex-wrap gap-2">
							{rfq.referenceImages.map((reference, index) =>
								reference.image ? (
									<button
										key={reference.referenceImageId}
										type="button"
										className="h-16 w-16 overflow-hidden rounded-md border-0 p-0"
										aria-label={t("enlargeImage", { n: index + 1 })}
										onClick={() => setEnlarged(index)}
									>
										<AppImage
											image={reference.image}
											preset="thumb"
											alt=""
											width={64}
											height={64}
											className="h-full w-full object-cover"
										/>
									</button>
								) : (
									<span
										key={reference.referenceImageId}
										className="text-hk-muted"
									>
										{t("imageRemoved")}
									</span>
								),
							)}
						</span>
					</Row>
				) : null}
				<Row label={t("columns.area")}>
					{deliveryAreaText(rfq.deliveryArea, locale) || t("notProvided")}
				</Row>
				{rfq.deliveryDate ? (
					<Row label={t("deliveryDate")}>
						{calendarDateText(rfq.deliveryDate)}
					</Row>
				) : null}
				{low && high ? (
					<Row label={t("budget")}>
						{t("budgetValue", {
							unit,
							low: formatMoney(low),
							high: formatMoney(high),
						})}
					</Row>
				) : null}
				{rfq.responseDeadline ? (
					<Row label={t("columns.deadline")}>
						{calendarDateText(rfq.responseDeadline)}
					</Row>
				) : null}
				<Row label={t("substitutes")}>
					{rfq.exactMatchRequired ? t("exactOnly") : t("substituteOk")}
				</Row>
				{rfq.buyerNote ? <Row label={t("note")}>{rfq.buyerNote}</Row> : null}
			</dl>
			{enlargedImage ? (
				<Dialog
					open
					onClose={() => setEnlarged(null)}
					title={t("referenceImages")}
					closeLabel={t("close")}
					size="lg"
				>
					<AppImage
						image={enlargedImage}
						preset="detail"
						alt={t("referenceImages")}
						width={800}
						height={800}
						className="h-auto w-full"
					/>
				</Dialog>
			) : null}
		</section>
	);
}
