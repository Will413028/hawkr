"use client";

import {
	type AfterSale,
	NotReceivedReportStatus,
	type OrderRefund,
	OrderRefundState,
	ReturnRequestStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import { useUiText } from "@/lib/i18n/ui-text";
import { afterSaleStatusText } from "../presentation";

export type AfterSaleStepState = "done" | "current" | "upcoming" | "failed";

export type AfterSaleStepKey =
	| "progressRequested"
	| "progressApproved"
	| "progressShippedBack"
	| "progressRefunded";

export interface AfterSaleStep {
	key: AfterSaleStepKey;
	state: AfterSaleStepState;
}

function stepsUpTo(
	keys: readonly AfterSaleStepKey[],
	reached: number,
	failed: boolean,
): AfterSaleStep[] {
	return keys.map((key, index) => {
		if (index < reached) return { key, state: "done" };
		if (index === reached) {
			return { key, state: failed ? "failed" : "current" };
		}
		return { key, state: "upcoming" };
	});
}

const RETURN_STEPS: readonly AfterSaleStepKey[] = [
	"progressRequested",
	"progressApproved",
	"progressShippedBack",
	"progressRefunded",
];

const NOT_RECEIVED_STEPS: readonly AfterSaleStepKey[] = [
	"progressRequested",
	"progressApproved",
	"progressRefunded",
];

function settledSteps(
	keys: readonly AfterSaleStepKey[],
	refund: OrderRefund | undefined,
): AfterSaleStep[] {
	if (refund?.state === OrderRefundState.REFUNDED) {
		return stepsUpTo(keys, keys.length, false);
	}
	return stepsUpTo(
		keys,
		keys.length - 1,
		refund?.state === OrderRefundState.NOT_COMPLETED ||
			refund?.state === OrderRefundState.REVOKED,
	);
}

export function afterSaleSteps(entry: AfterSale): AfterSaleStep[] {
	const detail = entry.detail;
	if (detail.case === "notReceivedReport") {
		const status = detail.value.status;
		if (status === NotReceivedReportStatus.APPROVED) {
			return settledSteps(NOT_RECEIVED_STEPS, detail.value.refund);
		}
		return stepsUpTo(
			NOT_RECEIVED_STEPS,
			1,
			status !== NotReceivedReportStatus.REPORTED,
		);
	}
	if (detail.case !== "returnRequest") return [];
	const { status, approved } = {
		status: detail.value.status,
		approved: detail.value.shipBackDueAt !== undefined,
	};
	switch (status) {
		case ReturnRequestStatus.REQUESTED:
			return stepsUpTo(RETURN_STEPS, 1, false);
		case ReturnRequestStatus.APPROVED:
			return stepsUpTo(RETURN_STEPS, 2, false);
		case ReturnRequestStatus.SHIPPED_BACK:
			return stepsUpTo(RETURN_STEPS, 3, false);
		case ReturnRequestStatus.RECEIVED:
			return settledSteps(
				detail.value.shippedBackAt
					? RETURN_STEPS
					: RETURN_STEPS.filter((key) => key !== "progressShippedBack"),
				detail.value.refund,
			);
		default:
			return stepsUpTo(RETURN_STEPS, approved ? 2 : 1, true);
	}
}

const NODE_CLASS: Record<AfterSaleStepState, string> = {
	done: "bg-hkui-primary text-white border-hkui-primary",
	current: "bg-warning-50 text-warning-700 border-warning-700",
	upcoming: "bg-content2 text-foreground-soft border-divider",
	failed: "bg-danger-50 text-danger-700 border-danger-700",
};

const LABEL_CLASS: Record<AfterSaleStepState, string> = {
	done: "text-foreground",
	current: "text-foreground font-semibold",
	upcoming: "text-foreground-soft",
	failed: "text-danger-700 font-semibold",
};

export function AfterSaleProgress({ entry }: { entry: AfterSale }) {
	const t = useTranslations("afterSales");
	const ut = useUiText();
	const steps = afterSaleSteps(entry);
	return (
		<ol className="m-0 flex list-none items-start p-0">
			{steps.map((step, i) => (
				<li
					key={step.key}
					className="relative flex min-w-0 flex-1 flex-col items-center"
				>
					{i < steps.length - 1 ? (
						<span
							className={`absolute top-4 left-[calc(50%+1rem)] right-[calc(-50%+1rem)] h-0.5 ${step.state === "done" ? "bg-hkui-primary" : "bg-divider"}`}
							aria-hidden="true"
						/>
					) : null}
					<span
						className={`relative z-10 inline-flex w-8 h-8 shrink-0 items-center justify-center rounded-full border text-xs font-bold ${NODE_CLASS[step.state]}`}
					>
						{step.state === "failed" ? "!" : i + 1}
					</span>
					<span
						className={`mt-1.5 max-w-full truncate px-1 text-center text-xs ${LABEL_CLASS[step.state]}`}
					>
						{entry.refundRevoked && step.key === "progressRefunded"
							? afterSaleStatusText(ut, entry, "buyer")
							: t(step.key)}
					</span>
				</li>
			))}
		</ol>
	);
}
