"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { PayoutTransferKind } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import type { PayoutTransfer } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { formatDate } from "@hawkr/api/proto/date";
import { useTranslations } from "next-intl";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { usePayoutTransfers } from "@/lib/hooks/useSellerEarnings";
import { amountText } from "./money";
import PayoutViewSection from "./PayoutViewSection";
import RecordList, { type EarningsRecord } from "./RecordList";

export default function TransferRecords({
	storeId,
	canOpenOrders,
}: {
	storeId: string;
	canOpenOrders: boolean;
}) {
	const t = useTranslations("sellerCenter.earnings.transfer");
	const tabs = useTranslations("sellerCenter.earnings.tabs");
	const list = usePayoutTransfers(storeId);

	const kindLabel = (kind: PayoutTransferKind) => {
		switch (kind) {
			case PayoutTransferKind.TRANSFER:
				return t("transfer");
			case PayoutTransferKind.REVERSAL:
				return t("reversal");
			case PayoutTransferKind.EXTERNAL:
				return t("external");
			default:
				return t("other");
		}
	};

	const toRecord = (transfer: PayoutTransfer): EarningsRecord => ({
		id: transfer.id,
		label: kindLabel(transfer.kind),
		detail: transfer.sentDate
			? t("sentDate", {
					date: formatTaipeiDate(formatDate(transfer.sentDate)),
				})
			: undefined,
		date: transfer.transferTime
			? formatTaipeiDate(timestampDate(transfer.transferTime))
			: "",
		orderNo: transfer.orderNo,
		amount: amountText(transfer.amount),
	});

	return (
		<div className="flex flex-col gap-5">
			<RecordList
				ariaLabel={tabs("transfers")}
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
			<PayoutViewSection storeId={storeId} />
		</div>
	);
}
