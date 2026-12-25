"use client";

import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import {
	type GetOrderResponse,
	type NotReceivedReport,
	OrderingAdminService,
	type ReturnRequest,
	type RevealReturnDetailsResponse,
} from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import {
	AfterSaleEvidenceRole,
	AfterSaleType,
	Carrier,
	NotReceivedReportStatus,
	type OrderRefund,
	OrderRefundState,
	type ReturnAddress,
	ReturnRequestStatus,
	type SellerRefund,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	adminOrderingReturnRequestRefundNeedsHandling,
	orderingAfterSalePersonalDataRemovedNotice,
	orderingAfterSaleType,
	orderingCarrier,
	orderingNotReceivedReportStatus,
	orderingOrderRefundState,
	orderingReturnReason,
	orderingReturnRequestStatus,
	orderingReturnShippingPayer,
} from "@hawkr/ui-text/keys";
import Link from "next/link";
import { useState } from "react";
import { Field, Section } from "@/app/admin/governance/DetailBits";
import { documentSrc } from "@/app/admin/merchants/[id]/kyc-application";
import { addressText } from "@/app/admin/merchants/[id]/store-detail";
import { Button, StatusBadge } from "@/components/UI";
import RevealDialog from "@/components/UI/RevealDialog";
import { isPersonalDataCleared } from "@/lib/personal-data";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { useRevealed } from "@/lib/use-revealed";
import { amountText } from "../../anomalies/payment-lists";
import { timeText } from "../order-text";
import { recipientRevealReasons } from "./RevealRecipientDialog";

type Due = ReturnRequest["respondDueAt"];

function returnDue(request: ReturnRequest): Due {
	switch (request.status) {
		case ReturnRequestStatus.REQUESTED:
			return request.respondDueAt;
		case ReturnRequestStatus.APPROVED:
			return request.shipBackDueAt;
		case ReturnRequestStatus.SHIPPED_BACK:
			return request.confirmDueAt;
		default:
			return undefined;
	}
}

function DueCell({ due }: { due: Due }) {
	if (!due) return <td>—</td>;
	const overdue = Number(due.seconds) * 1000 < Date.now();
	return (
		<td>
			{timeText(due)}
			{overdue && (
				<div>
					<StatusBadge variant="danger">已逾期（等待系統處理）</StatusBadge>
				</div>
			)}
		</td>
	);
}

function RefundCell({
	orderNo,
	refund,
}: {
	orderNo: string;
	refund: OrderRefund | undefined;
}) {
	if (!refund) return <td>—</td>;
	return (
		<td>
			{staffTextOrUnknown(orderingOrderRefundState(refund.state))}
			{refund.state === OrderRefundState.NOT_COMPLETED && (
				<div>
					<Link
						href={`/admin/anomalies?tab=refunds&order_no=${encodeURIComponent(orderNo)}`}
					>
						{staffTextOrUnknown(
							adminOrderingReturnRequestRefundNeedsHandling(),
						)}
					</Link>
				</div>
			)}
		</td>
	);
}

function shippingText(request: ReturnRequest): string {
	if (request.returnCarrier === Carrier.UNSPECIFIED) return "—";
	const carrier =
		request.returnCarrier === Carrier.OTHER && request.returnCarrierName
			? request.returnCarrierName
			: staffTextOrUnknown(orderingCarrier(request.returnCarrier));
	return [carrier, request.returnTrackingNo].filter(Boolean).join(" ");
}

function ReturnDetails({
	request,
	reload,
}: {
	request: ReturnRequest;
	reload: () => void;
}) {
	const removed = request.personalDataClearedAt !== undefined;
	const [stored, setRevealed] = useRevealed<RevealReturnDetailsResponse>();
	const revealed = removed ? null : stored;
	const [dialogOpen, setDialogOpen] = useState(false);
	const transport = useTransport();
	const address: ReturnAddress | undefined = revealed
		? revealed.returnAddress
		: request.returnAddress;
	const photos = request.buyerEvidenceCount + request.sellerEvidenceCount;
	const labelHref = revealed ? documentSrc(revealed.returnLabelUrl) : undefined;
	return (
		<>
			<div className="info-grid">
				{!removed && (
					<Field label="說明" fullWidth>
						{request.description || "—"}
					</Field>
				)}
				<Field label="拒絕理由" fullWidth>
					{request.rejectReason || "—"}
				</Field>
				<Field label="扣款原因" fullWidth>
					{request.shortRefundReason || "—"}
				</Field>
				<Field label="回應時間">{timeText(request.respondedAt)}</Field>
				<Field label="寄回時間">{timeText(request.shippedBackAt)}</Field>
				<Field label="收貨時間">{timeText(request.receivedAt)}</Field>
				<Field label="結案時間">{timeText(request.closedAt)}</Field>
				<Field label="賣家延長確認">
					{timeText(request.confirmExtendedAt)}
				</Field>
				<Field label="退貨運費">
					{staffTextOrUnknown(
						orderingReturnShippingPayer(request.shippingPayer),
					)}
				</Field>
				{!removed && address && (
					<>
						<Field label="退貨收件人">{address.receiverName || "—"}</Field>
						<Field label="退貨電話">{address.receiverPhone || "—"}</Field>
						<Field label="退貨地址" fullWidth>
							{[address.address?.postalCode, addressText(address.address)]
								.filter(Boolean)
								.join(" ")}
						</Field>
					</>
				)}
				{!removed && (
					<>
						<Field label="退貨單">{request.hasReturnLabel ? "有" : "無"}</Field>
						<Field label="證據照片" fullWidth>
							買家 {request.buyerEvidenceCount} 張、賣家{" "}
							{request.sellerEvidenceCount} 張
						</Field>
					</>
				)}
			</div>
			{labelHref && (
				<div>
					<a href={labelHref} target="_blank" rel="noreferrer">
						開啟退貨單
					</a>
				</div>
			)}
			{revealed?.evidence.map((photo, index) => {
				const href = documentSrc(photo.url);
				const owner =
					photo.role === AfterSaleEvidenceRole.SELLER_INSPECTION
						? "賣家"
						: "買家";
				return (
					href && (
						<div key={photo.id}>
							<a href={href} target="_blank" rel="noreferrer">
								查看{owner}照片 {index + 1}
							</a>
						</div>
					)
				);
			})}
			{!removed &&
				!revealed &&
				(address || photos > 0 || request.hasReturnLabel) && (
					<Button variant="outline" onClick={() => setDialogOpen(true)}>
						查看完整寄回資料與照片
					</Button>
				)}
			{dialogOpen && (
				<RevealDialog
					idPrefix="return-reveal"
					title="查看完整寄回資料與照片"
					reasons={recipientRevealReasons()}
					onClose={() => setDialogOpen(false)}
					onReveal={async (reason, caseReference) => {
						try {
							setRevealed(
								await createClient(
									OrderingAdminService,
									transport,
								).revealReturnDetails({
									returnRequestId: request.id,
									reason,
									caseReference,
								}),
							);
						} catch (error) {
							if (isPersonalDataCleared(error)) reload();
							throw error;
						}
						setDialogOpen(false);
					}}
				/>
			)}
		</>
	);
}

function Row({
	cells,
	children,
}: {
	cells: React.ReactNode;
	children: React.ReactNode;
}) {
	return (
		<>
			<tr>{cells}</tr>
			<tr>
				<td colSpan={8}>
					<details>
						<summary>展開詳情</summary>
						{children}
					</details>
				</td>
			</tr>
		</>
	);
}

function ReturnRow({
	orderNo,
	request,
	reload,
}: {
	orderNo: string;
	request: ReturnRequest;
	reload: () => void;
}) {
	return (
		<Row
			cells={
				<>
					<td>
						{staffTextOrUnknown(orderingAfterSaleType(AfterSaleType.RETURN))}
					</td>
					<td>
						<StatusBadge variant="gray">
							{staffTextOrUnknown(orderingReturnRequestStatus(request.status))}
						</StatusBadge>
					</td>
					<td>{staffTextOrUnknown(orderingReturnReason(request.reason))}</td>
					<td>{timeText(request.requestedAt)}</td>
					<DueCell due={returnDue(request)} />
					<td>{shippingText(request)}</td>
					<td>
						{request.refundAmount ? amountText(request.refundAmount) : "—"}
					</td>
					<RefundCell orderNo={orderNo} refund={request.refund} />
				</>
			}
		>
			<ReturnDetails request={request} reload={reload} />
		</Row>
	);
}

function NotReceivedRow({
	orderNo,
	report,
}: {
	orderNo: string;
	report: NotReceivedReport;
}) {
	return (
		<Row
			cells={
				<>
					<td>
						{staffTextOrUnknown(
							orderingAfterSaleType(AfterSaleType.NOT_RECEIVED),
						)}
					</td>
					<td>
						<StatusBadge variant="gray">
							{staffTextOrUnknown(
								orderingNotReceivedReportStatus(report.status),
							)}
						</StatusBadge>
					</td>
					<td>—</td>
					<td>{timeText(report.reportedAt)}</td>
					<DueCell
						due={
							report.status === NotReceivedReportStatus.REPORTED
								? report.respondDueAt
								: undefined
						}
					/>
					<td>—</td>
					<td>{report.refundAmount ? amountText(report.refundAmount) : "—"}</td>
					<RefundCell orderNo={orderNo} refund={report.refund} />
				</>
			}
		>
			<div className="info-grid">
				{report.personalDataClearedAt === undefined && (
					<Field label="說明" fullWidth>
						{report.description || "—"}
					</Field>
				)}
				<Field label="拒絕理由" fullWidth>
					{report.rejectReason || "—"}
				</Field>
				<Field label="回應時間">{timeText(report.respondedAt)}</Field>
				<Field label="結案時間">{timeText(report.closedAt)}</Field>
			</div>
		</Row>
	);
}

function SellerRefundRow({
	orderNo,
	refund,
}: {
	orderNo: string;
	refund: SellerRefund;
}) {
	return (
		<tr>
			<td>賣家主動退款</td>
			<td>—</td>
			<td>{refund.reason || "—"}</td>
			<td>{timeText(refund.createdAt)}</td>
			<td>—</td>
			<td>—</td>
			<td>{refund.amount ? amountText(refund.amount) : "—"}</td>
			<RefundCell orderNo={orderNo} refund={refund.refund} />
		</tr>
	);
}

export default function AfterSales({
	data,
	reload,
}: {
	data: GetOrderResponse;
	reload: () => void;
}) {
	const { returnRequests, notReceivedReports, sellerRefunds } = data;
	const orderNo = data.order?.orderNo ?? "";
	const empty =
		returnRequests.length === 0 &&
		notReceivedReports.length === 0 &&
		sellerRefunds.length === 0;
	const removed = [...returnRequests, ...notReceivedReports].some(
		(entry) => entry.personalDataClearedAt !== undefined,
	);
	return (
		<Section id="order-after-sales" icon="assignment_return" title="售後">
			{removed && (
				<p>
					{staffTextOrUnknown(orderingAfterSalePersonalDataRemovedNotice())}
				</p>
			)}
			{empty ? (
				<p>沒有售後紀錄</p>
			) : (
				<div className="table-container">
					<table className="data-table">
						<thead>
							<tr>
								<th>類型</th>
								<th>狀態</th>
								<th>原因</th>
								<th>申請時間</th>
								<th>下一步期限</th>
								<th>寄回物流</th>
								<th>退款金額</th>
								<th>退款結果</th>
							</tr>
						</thead>
						<tbody>
							{returnRequests.map((request) => (
								<ReturnRow
									orderNo={orderNo}
									key={`return:${request.id}`}
									request={request}
									reload={reload}
								/>
							))}
							{notReceivedReports.map((report) => (
								<NotReceivedRow
									orderNo={orderNo}
									key={`not-received:${report.id}`}
									report={report}
								/>
							))}
							{sellerRefunds.map((refund) => (
								<SellerRefundRow
									orderNo={orderNo}
									key={`seller:${refund.id}`}
									refund={refund}
								/>
							))}
						</tbody>
					</table>
				</div>
			)}
		</Section>
	);
}
