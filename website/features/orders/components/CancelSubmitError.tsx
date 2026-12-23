"use client";

import { ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { orderingOrderCancellationStatusChangedNotice } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import Button from "@/components/ui/Button";
import { actionErrorText } from "@/lib/connect/error-text";
import { isResultUnknown } from "@/lib/connect/result-unknown";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";

export default function CancelSubmitError({
	error,
	onRefresh,
}: {
	error: unknown;
	onRefresh: () => void;
}) {
	const t = useTranslations("orderCancel");
	const defaults = useDefaultErrorText();
	const ut = useUiText();
	if (!error) return null;

	const unknown = isResultUnknown(error);
	const changed =
		!unknown &&
		classifyError(factsFromError(ConnectError.from(error))).reason ===
			ErrorReason.ORDER_STATUS_INVALID;

	return (
		<div className="mt-3 flex flex-wrap items-center gap-3">
			<p className="m-0 text-sm font-semibold text-danger-700" role="alert">
				{unknown
					? t("unknownResult")
					: changed
						? ut(orderingOrderCancellationStatusChangedNotice())
						: actionErrorText(error, defaults)}
			</p>
			{unknown ? (
				<Button
					size="sm"
					variant="bordered"
					color="default"
					onClick={onRefresh}
				>
					{t("refresh")}
				</Button>
			) : null}
		</div>
	);
}
