"use client";

import { fieldMessage } from "@hawkr/api/connect/submit";
import {
	orderingAfterSaleAlreadyOpen,
	orderingAfterSaleNotAllowed,
	orderingNotReceivedReportTooEarly,
	orderingOrderCancellationStatusChangedNotice,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import { actionErrorText } from "@/lib/connect/error-text";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { afterSaleFailure } from "@/lib/orders/after-sale-error";

export default function AfterSaleSubmitError({
	error,
	onRefresh,
	viewHref,
	shownFields = [],
}: {
	error: unknown;
	onRefresh: () => void;
	viewHref?: string;
	shownFields?: readonly string[];
}) {
	const t = useTranslations("orderCancel");
	const tAfter = useTranslations("afterSales");
	const defaults = useDefaultErrorText();
	const ut = useUiText();
	if (!error) return null;

	const failure = afterSaleFailure(error);
	if (
		failure.kind === "fields" &&
		shownFields.some((field) => fieldMessage(failure.fields, field))
	) {
		return null;
	}
	const text = () => {
		switch (failure.kind) {
			case "unknown":
				return t("unknownResult");
			case "changed":
				return ut(orderingOrderCancellationStatusChangedNotice());
			case "alreadyOpen":
				return ut(orderingAfterSaleAlreadyOpen());
			case "notAllowed":
				return ut(orderingAfterSaleNotAllowed());
			case "tooEarly":
				return failure.reportableAt
					? ut(
							orderingNotReceivedReportTooEarly({
								date: formatTaipeiDate(failure.reportableAt),
							}),
						)
					: actionErrorText(error, defaults);
			default:
				return actionErrorText(error, defaults);
		}
	};

	return (
		<div className="flex flex-wrap items-center gap-3">
			<p className="m-0 text-sm font-semibold text-danger-700" role="alert">
				{text()}
			</p>
			{failure.kind === "unknown" ? (
				<Button
					type="button"
					size="sm"
					variant="bordered"
					color="default"
					onClick={onRefresh}
				>
					{t("refresh")}
				</Button>
			) : null}
			{failure.kind === "alreadyOpen" && viewHref ? (
				<Link href={viewHref} className="text-sm font-semibold">
					{tAfter("view")}
				</Link>
			) : null}
		</div>
	);
}
