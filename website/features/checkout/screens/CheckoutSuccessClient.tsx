"use client";

import { errorText } from "@hawkr/api/connect/errors";
import {
	type BuyerOrder,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { PaymentStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { useQueries, useQuery } from "@tanstack/react-query";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import PurchaseTracker from "@/components/analytics/PurchaseTracker";
import AppIcon from "@/components/shared/AppIcon";
import Button from "@/components/ui/Button";
import { formatOrderMoney } from "@/features/orders/components/orderPresentation";
import { readPendingPurchase } from "@/lib/analytics/purchase-store";
import { orderingAppClient } from "@/lib/connect/ordering";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { minorUnitsOrZero } from "@/lib/money/minor-units";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { findPayment } from "@/lib/payments/api";
import { queryKeys } from "@/lib/query/keys";

export default function CheckoutSuccessClient() {
	return (
		<React.Suspense fallback={null}>
			<Inner />
		</React.Suspense>
	);
}

function Inner() {
	const t = useTranslations("checkoutSuccess");
	const commonText = useTranslations("common");
	const defaults = useDefaultErrorText();
	const router = useObservedRouter("checkout_success");
	const identity = useQueryIdentity();
	const orderNo = useSearchParams()?.get("order") || "";
	const [pending] = React.useState(() => {
		const stored = readPendingPurchase().orderNos;
		return stored.includes(orderNo) ? stored : [];
	});
	const payment = useQuery({
		queryKey: queryKeys.checkout.payment(identity, orderNo),
		queryFn: async () => (await findPayment(orderNo)) ?? null,
		enabled: orderNo !== "",
		gcTime: 0,
	});
	const orderNos = payment.isSuccess
		? [...new Set([orderNo, ...(payment.data?.orderNos ?? []), ...pending])]
		: [];
	const results = useQueries({
		queries: orderNos.filter(Boolean).map((no) => ({
			queryKey: queryKeys.buyer.orderingOrder(identity, no),
			queryFn: async (): Promise<BuyerOrder> => {
				const res = await orderingAppClient().getOrder({ orderNo: no });
				if (!res.order) throw new Error("GetOrder returned no order");
				return res.order;
			},
		})),
	});
	const orders = results.flatMap((result) =>
		result.data ? [result.data] : [],
	);
	const settled =
		payment.isSuccess && orders.length > 0 && orders.length === results.length;

	const awaiting = settled
		? orders.find(
				(order) =>
					order.status === OrderStatus.CANCELLED ||
					(order.status === OrderStatus.PENDING_PAYMENT &&
						!(
							payment.data?.status === PaymentStatus.SUCCEEDED &&
							payment.data.orderNos.includes(order.orderNo)
						)),
			)
		: undefined;
	const redirect = awaiting
		? awaiting.status === OrderStatus.CANCELLED
			? `/account/orders/${encodeURIComponent(awaiting.orderNo)}`
			: `/orders/${encodeURIComponent(awaiting.orderNo)}`
		: "";
	React.useEffect(() => {
		if (redirect) router.replace(redirect);
	}, [redirect, router]);

	const readError =
		payment.error ?? results.find((result) => result.isError)?.error;
	const failed = !orderNo || Boolean(readError);
	const retry = () => {
		if (payment.isError) void payment.refetch();
		for (const result of results) {
			if (result.isError) void result.refetch();
		}
	};
	const total = orders.reduce(
		(sum, order) => sum + minorUnitsOrZero(order.amounts?.payableAmount),
		BigInt(0),
	);

	return (
		<div className="min-h-[calc(100vh-200px)] max-w-[580px] mx-auto py-10 px-5 pb-12 flex items-center justify-center">
			{settled && !redirect ? (
				<PurchaseTracker fallbackOrderNo={orderNo} />
			) : null}
			<div className="relative w-full bg-content1/90 border border-divider rounded-3xl p-10 px-7 pb-8 text-center flex flex-col items-center gap-3 shadow-[0_1px_0_rgba(255,255,255,0.6)_inset,0_18px_40px_-22px_rgb(var(--color-ink-700-rgb)/0.28),0_6px_18px_-12px_rgb(var(--color-ink-950-rgb)/0.18)] backdrop-blur-md overflow-hidden dark:bg-content1/86 animate-checkout-pop">
				<div
					className="w-[148px] h-[148px] -mt-1.5 mb-[-4px] flex items-center justify-center relative z-1"
					aria-hidden="true"
				>
					<AppIcon
						name="check"
						size={148}
						className="text-[var(--hkui-success)]"
					/>
				</div>
				<h1 className="relative z-1 font-display text-xl md:text-2xl m-0 text-foreground">
					{t("placedTitle")}
				</h1>
				<p className="relative z-1 m-0 text-foreground-soft text-sm max-w-[38ch]">
					{t("thanks")}
				</p>
				{settled && !redirect ? (
					<div className="relative z-1 w-full max-w-[360px] mt-3 flex flex-col gap-3">
						<p className="m-0 text-sm font-bold text-foreground">
							{t("ordersSummary", {
								count: orders.length,
								amount: formatOrderMoney({
									currencyCode:
										orders[0].amounts?.payableAmount?.currencyCode ?? "TWD",
									units: total,
									nanos: 0,
								}),
							})}
						</p>
						<ul className="list-none m-0 p-0 flex flex-col gap-2">
							{orders.map((order) => (
								<OrderRow key={order.orderNo} order={order} />
							))}
						</ul>
					</div>
				) : null}
				{failed && orderNo ? (
					<p className="relative z-1 m-0 text-sm font-bold text-foreground">
						{orderNo}
					</p>
				) : null}
				{readError ? (
					<div className="relative z-1 flex flex-col items-center gap-2">
						<p role="alert" className="m-0 text-sm text-danger-600">
							{errorText(readError, defaults)}
						</p>
						<Button type="button" variant="bordered" size="sm" onClick={retry}>
							{commonText("retry")}
						</Button>
					</div>
				) : null}
				<div className="relative z-1 flex gap-2 flex-wrap justify-center mt-4 w-full">
					<Button href="/account/orders">{t("viewMyOrders")}</Button>
					<Button href="/market/products" variant="bordered" color="default">
						{t("keepShopping")}
					</Button>
				</div>
			</div>
		</div>
	);
}

function OrderRow({ order }: { order: BuyerOrder }) {
	const t = useTranslations("checkoutSuccess");
	const [copied, setCopied] = React.useState(false);
	const copy = async () => {
		try {
			await navigator.clipboard.writeText(order.orderNo);
			setCopied(true);
			window.setTimeout(() => setCopied(false), 1600);
		} catch {}
	};
	return (
		<li className="p-3 rounded-2xl bg-content2 border border-divider text-left flex flex-col gap-1">
			<div className="flex justify-between items-center gap-3">
				<strong className="text-sm text-foreground">{order.store?.name}</strong>
				<span className="text-sm font-black text-hk-accent">
					{formatOrderMoney(order.amounts?.payableAmount)}
				</span>
			</div>
			<div className="flex justify-between items-center gap-3">
				<span className="text-xs font-bold text-foreground-soft flex items-center gap-2">
					{order.orderNo}
					<button
						type="button"
						className="text-xs font-bold px-2 py-0.5 rounded-full border border-divider bg-content1 text-hk-primary-strong cursor-pointer"
						onClick={copy}
						aria-label={t("copyOrderNo")}
					>
						{copied ? t("copied") : t("copy")}
					</button>
				</span>
				<Button
					href={`/account/orders/${encodeURIComponent(order.orderNo)}`}
					variant="bordered"
					size="sm"
				>
					{t("viewOrder")}
				</Button>
			</div>
		</li>
	);
}
