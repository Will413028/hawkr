"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	EarningsEntryKind,
	EarningsEntrySource,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import type { EarningsEntry } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useTranslations } from "next-intl";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useEarningsEntries } from "@/lib/hooks/useSellerEarnings";
import { amountText, isNegative, signedAmountText } from "./money";
import RecordList, { type EarningsRecord } from "./RecordList";

export default function EntryRecords({
	storeId,
	canOpenOrders,
}: {
	storeId: string;
	canOpenOrders: boolean;
}) {
	const t = useTranslations("sellerCenter.earnings.entry");
	const tabs = useTranslations("sellerCenter.earnings.tabs");
	const list = useEarningsEntries(storeId);

	const toRecord = (entry: EarningsEntry): EarningsRecord => {
		const returned =
			entry.source === EarningsEntrySource.DISPUTE &&
			!isNegative(entry.netAmount);
		let label: string;
		let detail: string | undefined;
		switch (entry.source) {
			case EarningsEntrySource.CAPTURE:
				label = t("capture");
				detail = t("captureDetail", {
					gross: amountText(entry.orderAmount),
					fee: amountText(entry.feeAmount),
				});
				break;
			case EarningsEntrySource.REFUND:
				label = t("refund");
				break;
			case EarningsEntrySource.DISPUTE:
				label = t(returned ? "disputeReturn" : "disputeDebit");
				break;
			case EarningsEntrySource.PLATFORM:
				label = t("platform");
				detail = t("platformDetail");
				break;
			default:
				label = t("other");
		}
		const corrected =
			!returned &&
			(entry.kind === EarningsEntryKind.ADJUSTMENT ||
				entry.kind === EarningsEntryKind.REVERSAL);
		const time = entry.recordTime;
		return {
			id: entry.id,
			label: corrected ? t("adjusted", { label }) : label,
			detail,
			date: time ? formatTaipeiDate(timestampDate(time)) : "",
			orderNo: entry.orderNo,
			amount: signedAmountText(entry.netAmount),
		};
	};

	return (
		<RecordList
			ariaLabel={tabs("entries")}
			records={list.items?.map(toRecord) ?? null}
			loading={list.loading}
			error={list.error}
			moreFailed={list.moreFailed}
			hasMore={list.hasMore}
			loadingMore={list.loadingMore}
			canOpenOrders={canOpenOrders}
			onLoadMore={() => void list.loadMore()}
			onRetry={() => void list.refetch()}
		/>
	);
}
