"use client";

import { OrderStatus } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { createParser, useQueryState } from "nuqs";
import * as React from "react";
import Link from "@/components/shared/Link";
import {
	ScEmpty,
	ScEmptyDesc,
	ScEmptyTitle,
	ScFilters,
	ScPillCount,
} from "@/components/shared/ScPrimitives";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { AccountEmptyStateIcon } from "@/features/account/components/AccountEmptyIcon";
import BuyerOrderRow from "@/features/account/screens/orders/BuyerOrderRow";
import OrderQuickActionDrawer from "@/features/account/screens/orders/OrderQuickActionDrawer";
import { orderStatusText } from "@/features/orders/components/orderPresentation";
import { actionErrorText } from "@/lib/connect/error-text";
import {
	useBuyerOrderCounts,
	useBuyerOrderList,
} from "@/lib/hooks/useBuyerOrders";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";

const PILL_BASE =
	"inline-flex items-center gap-1.5 h-8 px-[14px] border rounded-[var(--radius-pill)] text-[0.8125rem] font-bold no-underline cursor-pointer transition-[background,color,border-color] duration-[160ms] ease-out";
const PILL_INACTIVE =
	"border-divider bg-content1 text-foreground-soft hover:bg-content2 hover:text-foreground";
const PILL_ACTIVE =
	"border-transparent bg-hkui-primary text-hk-cream hover:bg-hkui-primary hover:text-hk-cream";

const STATUS_TABS: ReadonlyArray<{ value: string; status?: OrderStatus }> = [
	{ value: "" },
	{ value: "pending_payment", status: OrderStatus.PENDING_PAYMENT },
	{ value: "preparing", status: OrderStatus.PAID },
	{ value: "shipping", status: OrderStatus.SHIPPED },
	{ value: "completed", status: OrderStatus.COMPLETED },
	{ value: "cancelled", status: OrderStatus.CANCELLED },
];

const statusTabParser = createParser({
	parse: (value) =>
		STATUS_TABS.find((tab) => tab.value === value.trim())?.value ?? "",
	serialize: (value: string) => value,
}).withDefault("");

function hrefForStatusTab(
	status: string,
	searchParams: ReturnType<typeof useSearchParams>,
) {
	const params = new URLSearchParams(searchParams?.toString());
	if (status) {
		params.set("status", status);
	} else {
		params.delete("status");
	}
	const query = params.toString();
	return query ? `/account/orders?${query}` : "/account/orders";
}

export default function OrdersClient() {
	const t = useTranslations("buyerOrders.list");
	const tCommon = useTranslations("common");
	const ut = useUiText();
	const defaultErrors = useDefaultErrorText();
	const searchParams = useSearchParams();
	const [status] = useQueryState("status", statusTabParser);
	const activeTab =
		STATUS_TABS.find((tab) => tab.value === status) ?? STATUS_TABS[0];
	const statuses = React.useMemo(
		() => (activeTab.status === undefined ? [] : [activeTab.status]),
		[activeTab.status],
	);
	const list = useBuyerOrderList(statuses);
	const counts = useBuyerOrderCounts();
	const [activeOrderNo, setActiveOrderNo] = React.useState<string | null>(null);

	const countFor = (value: OrderStatus | undefined) => {
		if (!counts) return undefined;
		if (value !== undefined) return counts[value];
		return Object.values(counts).reduce((sum, n) => sum + n, 0);
	};
	const labelFor = (value: OrderStatus | undefined) =>
		value === undefined ? t("all") : orderStatusText(ut, value);
	const total = countFor(activeTab.status);
	const subtitle =
		total === undefined
			? undefined
			: activeTab.status === undefined
				? t("subtitleAll", { count: total })
				: t("subtitleFiltered", {
						status: labelFor(activeTab.status),
						count: total,
					});

	return (
		<div className="orders-page">
			<SellerPageShell
				title={t("title")}
				subtitle={subtitle}
				toolbar={
					<ScFilters aria-label={t("filterLabel")}>
						{STATUS_TABS.map((tab) => {
							const active = status === tab.value;
							const count = countFor(tab.status);
							return (
								<Link
									aria-current={active ? "page" : undefined}
									className={[PILL_BASE, active ? PILL_ACTIVE : PILL_INACTIVE]
										.filter(Boolean)
										.join(" ")}
									href={hrefForStatusTab(tab.value, searchParams)}
									key={tab.value || "all"}
									prefetch={false}
								>
									{labelFor(tab.status)}
									{typeof count === "number" && count > 0 ? (
										<ScPillCount active={active}>{count}</ScPillCount>
									) : null}
								</Link>
							);
						})}
					</ScFilters>
				}
			>
				{list.error ? (
					<div className="flex flex-wrap items-center gap-3 mb-3">
						<p className="m-0 text-sm text-danger-700" role="alert">
							{actionErrorText(list.error, defaultErrors)}
						</p>
						<Button
							size="sm"
							variant="bordered"
							color="default"
							onClick={() => void list.retry()}
						>
							{tCommon("retry")}
						</Button>
					</div>
				) : null}

				{list.loading && list.orders.length === 0 ? (
					<p className="text-foreground-soft text-sm">{t("loading")}</p>
				) : list.orders.length === 0 ? (
					list.error ? null : (
						<EmptyOrders
							title={
								activeTab.status === undefined
									? t("empty")
									: t("emptyFiltered", { status: labelFor(activeTab.status) })
							}
						/>
					)
				) : (
					<ul className="list-none m-0 p-0 flex flex-col gap-3">
						{list.orders.map((order) => (
							<BuyerOrderRow
								key={order.orderNo}
								order={order}
								onOpen={setActiveOrderNo}
							/>
						))}
					</ul>
				)}

				{list.hasMore ? (
					<div className="flex justify-center mt-5">
						<Button
							variant="bordered"
							color="default"
							onClick={() => void list.loadMore()}
							disabled={list.loadingMore}
							isLoading={list.loadingMore}
							loadingLabel={t("loadingMore")}
						>
							{t("loadMore")}
						</Button>
					</div>
				) : null}
			</SellerPageShell>

			<OrderQuickActionDrawer
				orderNo={activeOrderNo}
				onClose={() => setActiveOrderNo(null)}
			/>
		</div>
	);
}

function EmptyOrders({ title }: { title: string }) {
	const t = useTranslations("buyerOrders.list");
	return (
		<ScEmpty>
			<AccountEmptyStateIcon variant="orders" />
			<ScEmptyTitle>{title}</ScEmptyTitle>
			<ScEmptyDesc>{t("emptyHint")}</ScEmptyDesc>
			<Button href="/market/products" size="lg" radius="full">
				{t("shop")}
			</Button>
		</ScEmpty>
	);
}
