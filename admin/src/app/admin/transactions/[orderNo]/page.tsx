"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { useQuery } from "@connectrpc/connect-query";
import {
	type AdminOrder,
	type GetOrderResponse,
	OrderingAdminService,
	type RevealRecipientContactResponse,
} from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import {
	OrderCancellationReason,
	OrderSource,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { Field, Section } from "@/app/admin/governance/DetailBits";
import { addressText } from "@/app/admin/merchants/[id]/store-detail";
import { Button, StatusBadge } from "@/components/UI";
import { errorMessage } from "@/lib/error-text";
import {
	amountText,
	movementKindText,
	movementStatusText,
	movementStatusVariant,
	refundStatusText,
	refundStatusVariant,
} from "../../anomalies/payment-lists";
import { LIST_PATH, orderListHref } from "../order-filters";
import {
	cancellationReasonText,
	cancellationRoleText,
	carrierText,
	orderSourceText,
	orderStatusText,
	orderStatusVariant,
	quantityText,
	timeText,
} from "../order-text";
import RevealRecipientDialog from "./RevealRecipientDialog";
import "@/styles/pages/MerchantCertificationDetail.css";

export default function OrderDetailPage() {
	const { orderNo } = useParams<{ orderNo: string }>();
	return <OrderDetail key={orderNo} orderNo={orderNo} />;
}

function BackLink() {
	return (
		<Link className="btn" href={LIST_PATH}>
			<MaterialSymbol name="keyboard_arrow_left" /> 訂單管理
		</Link>
	);
}

function OrderDetail({ orderNo }: { orderNo: string }) {
	const detail = useQuery(OrderingAdminService.method.getOrder, { orderNo });
	if (detail.isLoading) {
		return (
			<div className="certification-detail-page">
				<p role="status">載入中...</p>
			</div>
		);
	}
	if (!detail.data?.order) {
		const missing =
			detail.error && ConnectError.from(detail.error).code === Code.NotFound;
		return (
			<div className="certification-detail-page">
				<div className="mb-24">
					<BackLink />
				</div>
				<div className="adm-operation-error" role="alert">
					<MaterialSymbol name="error" />
					<div>{missing ? "找不到訂單" : errorMessage(detail.error)}</div>
				</div>
				{!missing && (
					<Button variant="outline" onClick={() => void detail.refetch()}>
						重試
					</Button>
				)}
			</div>
		);
	}

	return <OrderView order={detail.data.order} data={detail.data} />;
}

function OrderView({
	order,
	data,
}: {
	order: AdminOrder;
	data: GetOrderResponse;
}) {
	return (
		<div className="certification-detail-page">
			<div className="detail-header">
				<div className="header-left">
					<BackLink />
					<div className="header-info">
						<div className="header-title-row">
							<h1 className="merchant-name">{order.orderNo}</h1>
							<StatusBadge variant={orderStatusVariant(order.status)}>
								{orderStatusText(order.status)}
							</StatusBadge>
						</div>
						<div className="header-meta">
							<span>來源：{orderSourceText(order.source)}</span>
						</div>
					</div>
				</div>
			</div>

			<div className="detail-content-grid mb-24">
				<div className="detail-left-column">
					<Parties order={order} />
					<Lines order={order} />
				</div>
				<div className="detail-right-column">
					<Recipient order={order} />
					<Shipments order={order} />
					<Cancellation order={order} />
					<Timeline order={order} />
				</div>
			</div>

			<div className="detail-left-column">
				<Money data={data} />
				<AfterSales data={data} />
			</div>
		</div>
	);
}

function Parties({ order }: { order: AdminOrder }) {
	const { buyer, store } = order;
	return (
		<Section id="order-parties" icon="storefront" title="買家／商店">
			<div className="info-grid">
				<Field label="買家">
					<Link href={orderListHref({ buyerId: buyer?.buyerId })}>
						{buyer?.displayName || buyer?.buyerId}
					</Link>
					{buyer?.deleted && <StatusBadge variant="gray">已刪除</StatusBadge>}
				</Field>
				<Field label="商店">
					<Link href={`/admin/merchants/${store?.id}`}>
						{store?.name || store?.storeCode || store?.id}
					</Link>
					<div>{store?.storeCode}</div>
					<Link href={orderListHref({ storeId: store?.id })}>此商店的訂單</Link>
				</Field>
			</div>
		</Section>
	);
}

function Lines({ order }: { order: AdminOrder }) {
	const { amounts } = order;
	return (
		<Section id="order-lines" icon="receipt_long" title="明細與金額">
			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th>商品</th>
							<th>單價</th>
							<th>數量</th>
							<th>小計</th>
						</tr>
					</thead>
					<tbody>
						{order.lines.map((line) => (
							<tr key={line.id}>
								<td>
									<div className="cell-main">
										{order.source !== OrderSource.QUOTE && line.productId ? (
											<Link href={`/admin/products/${line.productId}`}>
												{line.productTitle}
											</Link>
										) : (
											line.productTitle
										)}
									</div>
									<div className="cell-sub">{line.skuName}</div>
								</td>
								<td>{line.unitPrice ? amountText(line.unitPrice) : "—"}</td>
								<td>{quantityText(line.quantity, line.unit)}</td>
								<td>{amountText(line.lineTotal)}</td>
							</tr>
						))}
					</tbody>
				</table>
			</div>
			<div className="info-grid">
				<Field label="商品小計">{amountText(amounts?.itemsSubtotal)}</Field>
				<Field label="運費">{amountText(amounts?.shippingFee)}</Field>
				<Field label="優惠折抵">{amountText(amounts?.discountAmount)}</Field>
				<Field label="應付金額">{amountText(amounts?.payableAmount)}</Field>
			</div>
		</Section>
	);
}

function Recipient({ order }: { order: AdminOrder }) {
	const [revealed, setRevealed] =
		useState<RevealRecipientContactResponse | null>(null);
	const [dialogOpen, setDialogOpen] = useState(false);

	useEffect(() => {
		const mask = () => setRevealed(null);
		window.addEventListener("pagehide", mask);
		return () => window.removeEventListener("pagehide", mask);
	}, []);

	const recipient = revealed ? revealed.recipient : order.recipient;
	const address = recipient?.address;
	return (
		<Section id="order-recipient" icon="person" title="收件資料">
			<div className="info-grid">
				<Field label="收件人">{recipient?.name || "—"}</Field>
				<Field label="電話">{recipient?.phone || "—"}</Field>
				<Field label="地址" fullWidth>
					{[address?.postalCode, addressText(address)]
						.filter(Boolean)
						.join(" ")}
				</Field>
				<Field label="買家備註" fullWidth>
					{revealed ? revealed.buyerNote || "無" : "已隱藏"}
				</Field>
			</div>
			{!revealed && (
				<Button variant="outline" onClick={() => setDialogOpen(true)}>
					查看完整資料
				</Button>
			)}
			{dialogOpen && (
				<RevealRecipientDialog
					orderNo={order.orderNo}
					onClose={() => setDialogOpen(false)}
					onRevealed={(result) => {
						setRevealed(result);
						setDialogOpen(false);
					}}
				/>
			)}
		</Section>
	);
}

function Shipments({ order }: { order: AdminOrder }) {
	return (
		<Section id="order-shipments" icon="local_shipping" title="出貨">
			<div className="info-grid">
				<Field label="寄送方式">{order.shippingOptionName || "—"}</Field>
				<Field label="處理天數">{order.handlingDays} 天</Field>
			</div>
			{order.shipments.length === 0 ? (
				<p>尚未出貨</p>
			) : (
				order.shipments.map((shipment) => (
					<div
						className="info-grid"
						key={`${shipment.carrier}:${shipment.trackingNo}`}
					>
						<Field label="承運商">{carrierText(shipment)}</Field>
						<Field label="追蹤號碼">{shipment.trackingNo}</Field>
						<Field label="出貨時間">{timeText(shipment.shippedAt)}</Field>
					</div>
				))
			)}
		</Section>
	);
}

function Cancellation({ order }: { order: AdminOrder }) {
	const { cancellation } = order;
	if (!cancellation) return null;
	return (
		<Section id="order-cancellation" icon="cancel" title="取消">
			<div className="info-grid">
				<Field label="取消角色">
					{cancellationRoleText(cancellation.role)}
				</Field>
				<Field label="取消原因">
					{cancellation.reason === OrderCancellationReason.UNSPECIFIED
						? "—"
						: cancellationReasonText(cancellation.reason)}
				</Field>
				{cancellation.remark && (
					<Field label="取消備註" fullWidth>
						{cancellation.remark}
					</Field>
				)}
				<Field label="取消時間">{timeText(cancellation.cancelledAt)}</Field>
			</div>
		</Section>
	);
}

function Timeline({ order }: { order: AdminOrder }) {
	const timeline = order.timeline;
	const entries = [
		["下單時間", timeline?.placedAt],
		["付款期限", timeline?.paymentDueAt],
		["付款時間", timeline?.paidAt],
		["出貨期限", timeline?.handlingDueAt],
		["出貨時間", timeline?.shippedAt],
		["確認收貨時間", timeline?.receiptConfirmedAt],
		["預計完成時間", timeline?.completionDueAt],
		["完成時間", timeline?.completedAt],
		["取消時間", timeline?.cancelledAt],
	] as const;
	return (
		<Section id="order-timeline" icon="schedule" title="時間軸">
			<div className="info-grid">
				{entries.map(
					([label, at]) =>
						at && (
							<Field key={label} label={label}>
								{timeText(at)}
							</Field>
						),
				)}
			</div>
		</Section>
	);
}

function Money({ data }: { data: GetOrderResponse }) {
	const { refunds, movements } = data;
	return (
		<Section id="order-money" icon="paid" title="退款與轉帳">
			{refunds.length === 0 && movements.length === 0 ? (
				<p>沒有退款或轉帳紀錄</p>
			) : (
				<div className="table-container">
					<table className="data-table">
						<thead>
							<tr>
								<th>類型</th>
								<th>金額</th>
								<th>狀態</th>
								<th>失敗原因</th>
								<th>時間</th>
							</tr>
						</thead>
						<tbody>
							{refunds.map((refund) => (
								<tr key={`refund:${refund.id}`}>
									<td>退款</td>
									<td>{amountText(refund.amount)}</td>
									<td>
										<StatusBadge variant={refundStatusVariant(refund.status)}>
											{refundStatusText(refund.status)}
										</StatusBadge>
									</td>
									<td>{refund.failureReason || "—"}</td>
									<td>{timeText(refund.createTime)}</td>
								</tr>
							))}
							{movements.map((movement) => (
								<tr key={`movement:${movement.id}`}>
									<td>{movementKindText(movement.kind)}</td>
									<td>{amountText(movement.amount)}</td>
									<td>
										<StatusBadge
											variant={movementStatusVariant(movement.status)}
										>
											{movementStatusText(movement.status)}
										</StatusBadge>
									</td>
									<td>{movement.failureReason || "—"}</td>
									<td>{timeText(movement.createTime)}</td>
								</tr>
							))}
						</tbody>
					</table>
				</div>
			)}
		</Section>
	);
}

function AfterSales({ data }: { data: GetOrderResponse }) {
	const { returnRequests, notReceivedReports } = data;
	return (
		<Section id="order-after-sales" icon="assignment_return" title="售後">
			{returnRequests.length === 0 && notReceivedReports.length === 0 ? (
				<p>沒有售後紀錄</p>
			) : (
				<div className="table-container">
					<table className="data-table">
						<thead>
							<tr>
								<th>類型</th>
								<th>申請時間</th>
								<th>說明</th>
								<th>拒絕理由</th>
								<th>退款金額</th>
								<th>回應時間</th>
								<th>結案時間</th>
							</tr>
						</thead>
						<tbody>
							{returnRequests.map((request) => (
								<tr key={`return:${request.id}`}>
									<td>退貨</td>
									<td>{timeText(request.requestedAt)}</td>
									<td>{request.description || "—"}</td>
									<td>{request.rejectReason || "—"}</td>
									<td>
										{request.refundAmount
											? amountText(request.refundAmount)
											: "—"}
									</td>
									<td>{timeText(request.respondedAt)}</td>
									<td>{timeText(request.closedAt)}</td>
								</tr>
							))}
							{notReceivedReports.map((report) => (
								<tr key={`not-received:${report.id}`}>
									<td>未收到回報</td>
									<td>{timeText(report.reportedAt)}</td>
									<td>{report.description || "—"}</td>
									<td>{report.rejectReason || "—"}</td>
									<td>—</td>
									<td>{timeText(report.respondedAt)}</td>
									<td>{timeText(report.closedAt)}</td>
								</tr>
							))}
						</tbody>
					</table>
				</div>
			)}
		</Section>
	);
}
