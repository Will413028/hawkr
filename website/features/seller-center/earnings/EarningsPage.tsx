"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	OnboardingTaskState,
	type PayoutStore,
	SellerCapability,
	StoreStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Card } from "@/components/ui/Card";
import { Select } from "@/components/ui/Input";
import { Tabs } from "@/components/ui/Tabs";
import { PaymentAccountSection } from "@/features/seller-center/profile/certifications/PaymentAccountSection";
import { taipeiParts } from "@/lib/date/taipei";
import { usePayoutStores } from "@/lib/hooks/useSellerEarnings";
import { useSellerSelf } from "@/lib/hooks/useSellerSelf";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { CERT_PAGE_HREF } from "@/lib/seller/cert-gate";
import { selectPayoutStore } from "@/lib/seller/earnings";
import {
	EARNINGS_PATH,
	EARNINGS_STORE_PARAM,
} from "@/lib/seller/earnings-path";
import { hasCapability, isStoreCertified } from "@/lib/seller/store";
import EarningsBalances from "./EarningsBalances";
import EarningsSummarySection, {
	type YearMonth,
} from "./EarningsSummarySection";
import EntryRecords from "./EntryRecords";
import LoadFailure from "./LoadFailure";
import TransferRecords from "./TransferRecords";

const NEW_STORE_PATH = "/seller/onboarding";

function taipeiMonth(time: number | Date): YearMonth {
	const parts = taipeiParts(time);
	if (!parts) throw new Error("the month is unreadable");
	return { year: parts.year, month: parts.month };
}

function currentMonth(): YearMonth {
	return taipeiMonth(Date.now());
}

export default function EarningsPage() {
	const t = useTranslations("sellerCenter.earnings");
	const router = useObservedRouter("seller_earnings");
	const searchParams = useSearchParams();
	const { stores, error, refetch } = usePayoutStores();
	const noStore = stores !== null && stores.length === 0;
	const selected = selectPayoutStore(
		stores ?? [],
		searchParams?.get(EARNINGS_STORE_PARAM) ?? null,
	);
	const [latestMonth] = React.useState(currentMonth);
	const [month, setMonth] = React.useState(latestMonth);
	const [tab, setTab] = React.useState("entries");

	React.useEffect(() => {
		if (noStore) router.replace(NEW_STORE_PATH);
	}, [noStore, router]);

	const switcher =
		stores && stores.length > 1 && selected ? (
			<div className="w-56">
				<Select
					label={t("storeLabel")}
					value={selected.storeId}
					onChange={(event) =>
						router.replace(
							`${EARNINGS_PATH}?${EARNINGS_STORE_PARAM}=${encodeURIComponent(event.target.value)}`,
							{ scroll: false },
						)
					}
				>
					{stores.map((store) => (
						<option key={store.storeId} value={store.storeId}>
							{store.status !== StoreStatus.CLOSED
								? store.storeName
								: store.storeName
									? t("closedStore", { name: store.storeName })
									: t("closedStoreUnnamed", { code: store.storeCode })}
						</option>
					))}
				</Select>
			</div>
		) : null;

	return (
		<SellerPageShell
			title={t("title")}
			subtitle={t("subtitle")}
			actions={switcher}
		>
			{error || selected ? (
				<span data-hk-page-content-ready="seller-earnings" hidden />
			) : null}
			{error ? (
				<Card className="p-5">
					<LoadFailure onRetry={() => void refetch()} />
				</Card>
			) : !selected ? (
				<p className="m-0 text-sm text-hk-muted">{t("loading")}</p>
			) : (
				<StoreEarnings
					key={selected.storeId}
					store={selected}
					month={month}
					latestMonth={latestMonth}
					onMonthChange={setMonth}
					tab={tab}
					onTabChange={setTab}
					refetchStores={refetch}
				/>
			)}
		</SellerPageShell>
	);
}

function StoreEarnings({
	store,
	month,
	latestMonth,
	onMonthChange,
	tab,
	onTabChange,
	refetchStores,
}: {
	store: PayoutStore;
	month: YearMonth;
	latestMonth: YearMonth;
	onMonthChange: (next: YearMonth) => void;
	tab: string;
	onTabChange: (next: string) => void;
	refetchStores: () => unknown;
}) {
	const t = useTranslations("sellerCenter.earnings.tabs");
	const { data: self } = useSellerSelf();
	const isCurrentStore =
		self?.store?.id === store.storeId && store.status !== StoreStatus.CLOSED;
	const canOpenOrders =
		isCurrentStore && hasCapability(self, SellerCapability.ORDER_FULFILL);
	const task = store.paymentTask;
	const firstMonth = store.createTime
		? taipeiMonth(timestampDate(store.createTime))
		: latestMonth;

	return (
		<>
			<EarningsBalances storeId={store.storeId} />
			<PaymentAccountSection
				store={store}
				platformApproved={
					task !== undefined && task.state !== OnboardingTaskState.LOCKED
				}
				task={task}
				summary={{ loading: false, error: null, refetch: refetchStores }}
				viewHref={
					isCurrentStore && !isStoreCertified(self) ? CERT_PAGE_HREF : undefined
				}
			/>
			<EarningsSummarySection
				storeId={store.storeId}
				value={month}
				first={firstMonth}
				latest={latestMonth}
				onChange={onMonthChange}
			/>
			<Tabs
				aria-label={t("label")}
				variant="underlined"
				selectedKey={tab}
				onSelectionChange={onTabChange}
				items={[
					{
						key: "entries",
						label: t("entries"),
						content: (
							<EntryRecords
								storeId={store.storeId}
								canOpenOrders={canOpenOrders}
							/>
						),
					},
					{
						key: "transfers",
						label: t("transfers"),
						content: (
							<TransferRecords
								storeId={store.storeId}
								canOpenOrders={canOpenOrders}
							/>
						),
					},
				]}
			/>
		</>
	);
}
