"use client";

import type { Timestamp } from "@bufbuild/protobuf/wkt";
import {
	type OrderCancellation,
	type OrderRefund,
	OrderStatus,
	type OrderTimeline as OrderTimelineTimes,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { orderingOrderCancellationReason } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import AppIcon, { type AppIconName } from "@/components/shared/AppIcon";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import {
	formatOrderTime,
	orderStatusText,
	refundDetailText,
} from "./orderPresentation";

const STEPS: ReadonlyArray<{
	key: "placed" | "paid" | "shipped" | "completed";
	status: OrderStatus;
	icon: AppIconName;
	at: (times: OrderTimelineTimes) => Timestamp | undefined;
}> = [
	{
		key: "placed",
		status: OrderStatus.PENDING_PAYMENT,
		icon: "clock",
		at: (times) => times.placedAt,
	},
	{
		key: "paid",
		status: OrderStatus.PAID,
		icon: "coin",
		at: (times) => times.paidAt,
	},
	{
		key: "shipped",
		status: OrderStatus.SHIPPED,
		icon: "truck",
		at: (times) => times.shippedAt,
	},
	{
		key: "completed",
		status: OrderStatus.COMPLETED,
		icon: "party",
		at: (times) => times.completedAt,
	},
];

const STEP_DOT = {
	done: "bg-hk-primary/14 text-hk-accent-on-tint dark:bg-hk-ink-500/22 dark:!text-hk-ink-200",
	current:
		"bg-hk-primary text-hk-inverse shadow-[0_0_0_4px_rgb(var(--color-brand-primary-rgb)/0.16)] dark:bg-hk-ink-400 dark:text-[#081119]",
	idle: "bg-hk-primary/8 text-hk-muted dark:bg-white/6",
};

interface OrderTimelineProps {
	status: OrderStatus;
	timeline?: OrderTimelineTimes;
	cancellation?: OrderCancellation;
	refunds?: readonly OrderRefund[];
}

export default function OrderTimeline({
	status,
	timeline,
	cancellation,
	refunds = [],
}: OrderTimelineProps) {
	const t = useTranslations("orders.timeline");
	const ut = useUiText();

	if (status === OrderStatus.CANCELLED) {
		const reason = cancellation
			? optionalText(ut, orderingOrderCancellationReason(cancellation.reason))
			: undefined;
		const cancelledAt = formatOrderTime(
			cancellation?.cancelledAt ?? timeline?.cancelledAt,
		);
		return (
			<div
				className="flex items-center gap-3.5 p-[16px_22px] rounded-hk-lg border border-danger-200 bg-danger-50 text-danger-700"
				role="status"
			>
				<span
					className="w-[34px] h-[34px] rounded-full grid place-items-center shrink-0 bg-hk-danger text-hk-cream font-extrabold"
					aria-hidden="true"
				>
					×
				</span>
				<span className="flex min-w-0 flex-col gap-0.5">
					<strong className="text-base">{orderStatusText(ut, status)}</strong>
					{reason ? <span className="text-sm">{reason}</span> : null}
					{cancellation?.remark ? (
						<span className="text-sm">{cancellation.remark}</span>
					) : null}
					{refunds.map((refund, index) => (
						// biome-ignore lint/suspicious/noArrayIndexKey: refunds carry no id and are never reordered
						<span key={index} className="text-sm font-semibold">
							{refundDetailText(ut, refund)}
						</span>
					))}
					{cancelledAt ? (
						<time className="text-xs opacity-85">{cancelledAt}</time>
					) : null}
				</span>
			</div>
		);
	}

	const current = STEPS.findIndex((step) => step.status === status);

	return (
		<ol className="m-0 flex list-none items-start p-0" aria-label={t("label")}>
			{STEPS.map((step, i) => {
				const isDone = i < current;
				const isCurrent = i === current;
				const stamp = timeline ? formatOrderTime(step.at(timeline)) : "";
				return (
					<li
						key={step.key}
						className="relative flex flex-1 flex-col items-center gap-1.5 text-[0.8125rem]"
						aria-current={isCurrent ? "step" : undefined}
					>
						<span
							className={`relative z-[1] grid size-[30px] place-items-center rounded-full ${
								STEP_DOT[isCurrent ? "current" : isDone ? "done" : "idle"]
							}`}
							aria-hidden="true"
						>
							<AppIcon name={step.icon} size={20} />
						</span>
						<span
							className={
								isCurrent
									? "font-bold text-hk-body dark:!text-[#f5e9c3]"
									: isDone
										? "font-semibold text-hk-primary dark:!text-hk-ink-200"
										: "font-semibold text-hk-muted dark:!text-hk-ink-100/50"
							}
						>
							{t(step.key)}
						</span>
						{stamp ? (
							<time className="text-[0.6875rem] text-hk-muted dark:!text-hk-ink-100/50">
								{stamp}
							</time>
						) : null}
						{i < STEPS.length - 1 ? (
							<span
								className={`absolute top-[15px] left-[calc(50%+18px)] right-[calc(-50%+18px)] h-[2px] z-0 ${
									isDone
										? "bg-hk-primary/55 dark:bg-hk-ink-400/42"
										: "bg-hk-border-soft dark:bg-white/10"
								}`}
								aria-hidden="true"
							/>
						) : null}
					</li>
				);
			})}
		</ol>
	);
}
