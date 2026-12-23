"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { SellerResponseVersion } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { formatMoney } from "@hawkr/api/proto/money";
import { useTranslations } from "next-intl";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { calendarDateText } from "./presentation";
import QuoteLine from "./QuoteLine";
import { unitPriceText } from "./unitPrice";

export default function QuoteSummary({
	response,
	unit,
}: {
	response: SellerResponseVersion;
	unit: string;
}) {
	const t = useTranslations("sellerRfqs");
	const quote = response.quote;
	if (!quote) return null;
	const price = unitPriceText(quote.goodsAmount, quote.offeredQuantity);
	return (
		<dl className="m-0 flex flex-col gap-2 text-sm">
			<QuoteLine label={t("quantity")}>
				{`${quote.offeredQuantity} ${unit}`}
			</QuoteLine>
			<QuoteLine label={t("goods")}>
				{quote.goodsAmount ? formatMoney(quote.goodsAmount) : ""}
				{price ? (
					<span className="block text-hk-muted">
						{t("unitPrice", { price, unit })}
					</span>
				) : null}
			</QuoteLine>
			<QuoteLine label={t("shipping")}>
				{quote.shippingAmount ? formatMoney(quote.shippingAmount) : ""}
			</QuoteLine>
			<QuoteLine label={t("total")}>
				<strong>
					{quote.totalAmount ? formatMoney(quote.totalAmount) : ""}
				</strong>
				<span className="block text-hk-muted">{t("totalHint")}</span>
			</QuoteLine>
			{response.outsideBuyerRequestedRange ? (
				<p className="m-0 text-hk-muted">{t("outsideBudget")}</p>
			) : null}
			{quote.handlingDays === undefined ? null : (
				<QuoteLine label={t("handlingDays")}>{quote.handlingDays}</QuoteLine>
			)}
			{quote.promisedDeliveryDate ? (
				<QuoteLine label={t("promisedDateLabel")}>
					{calendarDateText(quote.promisedDeliveryDate)}
				</QuoteLine>
			) : null}
			{quote.validUntilTime ? (
				<QuoteLine label={t("validUntil")}>
					{formatTaipeiDateTime(timestampDate(quote.validUntilTime))}
				</QuoteLine>
			) : null}
			{quote.specNote ? (
				<QuoteLine label={t("specNoteLabel")}>{quote.specNote}</QuoteLine>
			) : null}
			{quote.deviationDisclosure ? (
				<QuoteLine label={t("deviationLabel")}>
					{quote.deviationDisclosure}
				</QuoteLine>
			) : null}
			{quote.termsNote ? (
				<QuoteLine label={t("termsLabel")}>{quote.termsNote}</QuoteLine>
			) : null}
		</dl>
	);
}
