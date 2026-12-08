"use client";

import { useSearchParams } from "next/navigation";
import * as React from "react";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { useSellerIdentity } from "@/components/shared/useSellerIdentity";
import Button from "@/components/ui/Button";
import { Chip } from "@/components/ui/Chip";
import { carrierRowKindOf } from "@/features/invoices/carrierDisplay";
import { INVOICE_DOCUMENT_KIND_LABEL } from "@/lib/codemeta/enums";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { useSellerInvoiceDocument } from "@/lib/hooks/useSellerInvoices";
import { formatInvoiceAmount, hasRecipientTaxId } from "@/lib/invoices/display";
import { isInvoiceBizCode } from "@/lib/invoices/errorCopy";
import { invoiceFileUnavailableHint } from "@/lib/invoices/orderInvoiceState";
import {
	resendSellerInvoiceNotification,
	SELLER_INVOICE_BIZ_CODE,
	sellerInvoiceFileUrl,
} from "@/lib/invoices/seller-repo";
import type { SellerInvoiceDocumentDetail } from "@/lib/invoices/seller-types";
import { InvoiceSnapshotBreakdown } from "./components/InvoiceSnapshotBreakdown";
import { invoiceDocumentDisplay } from "./invoiceDocumentDisplay";

const DOCUMENTS_HREF = "/seller-center/invoices/documents";
const RECEIVED_HREF = "/seller-center/invoices/documents?tab=received";

function dash(value: string): string {
	return value || "—";
}

export function SellerInvoiceDetailPage({
	documentId,
}: {
	documentId: string;
}) {
	const searchParams = useSearchParams();
	const { isSuspended } = useSellerIdentity();
	const { detail, loading, error, refresh } =
		useSellerInvoiceDocument(documentId);

	const received = searchParams?.get("kind") === "received";
	const backHref = received ? RECEIVED_HREF : DOCUMENTS_HREF;

	return (
		<SellerPageShell
			title="發票詳情"
			eyebrow="發票與稅籍"
			subtitle={received ? "平台開立給你的憑證，唯讀。" : undefined}
			actions={
				<Link href={backHref} className="text-sm underline">
					返回紀錄
				</Link>
			}
		>
			{isSuspended ? (
				<section role="status" className="seller-card flex flex-col gap-2 p-6">
					<strong className="text-base font-bold">
						帳號停權期間無法查看發票明細。
					</strong>
					<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
						已開立的發票仍會正常寄送給買家。
					</p>
				</section>
			) : loading && !detail ? (
				<DocumentSkeleton />
			) : !detail ? (
				<section
					role="alert"
					className="seller-card flex flex-col items-center gap-[var(--hkui-space-3)] p-6 text-center"
				>
					<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
						找不到這份發票文件。
					</p>
					<div className="flex flex-wrap items-center justify-center gap-[var(--hkui-space-3)]">
						{error ? (
							<Button
								size="lg"
								variant="bordered"
								onClick={() => void refresh()}
							>
								重試
							</Button>
						) : null}
						<Link href={backHref} className="text-sm underline">
							返回紀錄
						</Link>
					</div>
				</section>
			) : (
				<DocumentBody
					detail={detail}
					documentId={documentId}
					received={received}
				/>
			)}
		</SellerPageShell>
	);
}

function DocumentSkeleton() {
	return (
		<div
			role="status"
			aria-busy="true"
			aria-label="載入中"
			className="flex flex-col gap-[var(--hkui-space-4)]"
		>
			{["a", "b", "c"].map((key) => (
				<section
					key={key}
					className="seller-card flex flex-col gap-2 p-[var(--hkui-space-4)]"
				>
					<span className="block h-3 w-1/3 animate-pulse rounded bg-[var(--hkui-default-200)] motion-reduce:animate-none motion-reduce:opacity-70" />
					<span className="block h-3 w-2/3 animate-pulse rounded bg-[var(--hkui-default-200)] motion-reduce:animate-none motion-reduce:opacity-70" />
				</section>
			))}
			<span className="visually-hidden">資料載入中</span>
		</div>
	);
}

function DocumentBody({
	detail,
	documentId,
	received,
}: {
	detail: SellerInvoiceDocumentDetail;
	documentId: string;
	received: boolean;
}) {
	const { summary } = detail;
	const display = invoiceDocumentDisplay(summary.status);

	return (
		<div className="flex flex-col gap-[var(--hkui-space-4)]">
			<section className="seller-card flex flex-col gap-2 p-[var(--hkui-space-4)]">
				<div className="flex flex-wrap items-center justify-between gap-2">
					<h2 className="m-0 text-sm font-bold">文件資訊</h2>
					<span className="flex flex-wrap items-center gap-2">
						<Chip variant="flat" size="sm">
							{received ? "進項" : "銷項"}
						</Chip>
						<Chip variant="flat" color={display.color} size="sm">
							{display.label}
						</Chip>
					</span>
				</div>
				<dl className="seller-order-detail__info">
					<div>
						<dt>文件種類</dt>
						<dd>
							{INVOICE_DOCUMENT_KIND_LABEL[summary.documentKind] ??
								dash(summary.documentKind)}
						</dd>
					</div>
					<div>
						<dt>發票號碼</dt>
						<dd className="tabular-nums">{dash(summary.invoiceNumber)}</dd>
					</div>
					<div>
						<dt>開立時間</dt>
						<dd>{dash(formatTaipeiDateTime(summary.issuedAt))}</dd>
					</div>

					<div>
						<dt>開立人</dt>
						<dd>{dash(detail.issuerName)}</dd>
					</div>
					{detail.issuerTaxId ? (
						<div>
							<dt>開立人統編</dt>
							<dd className="tabular-nums">{detail.issuerTaxId}</dd>
						</div>
					) : null}
					{detail.recipientName ? (
						<div>
							<dt>買受人</dt>
							<dd>{detail.recipientName}</dd>
						</div>
					) : null}

					{hasRecipientTaxId(summary.documentKind, detail.recipientTaxId) ? (
						<div>
							<dt>買受人統編</dt>
							<dd className="tabular-nums">{detail.recipientTaxId}</dd>
						</div>
					) : null}

					{carrierRowKindOf(summary.carrierSummary, summary.carrierType) ===
					"carrier" ? (
						<div>
							<dt>載具</dt>

							<dd>
								<span>{summary.carrierSummary}</span>
							</dd>
						</div>
					) : null}
					<div>
						<dt>金額</dt>
						<dd className="tabular-nums">
							{formatInvoiceAmount(summary.totalAmount) || "—"}
						</dd>
					</div>
				</dl>
				{summary.relatedDocumentId ? (
					<Link
						href={`/seller-center/invoices/${encodeURIComponent(summary.relatedDocumentId)}`}
						className="text-sm underline"
					>
						查看關聯文件
					</Link>
				) : null}
			</section>

			<section className="seller-card flex flex-col gap-3 p-[var(--hkui-space-4)]">
				<h2 className="m-0 text-sm font-bold">金額與稅額明細</h2>
				<InvoiceSnapshotBreakdown detail={detail} />
			</section>

			{received ? null : <ResendNotice documentId={documentId} />}

			{detail.timeline.length > 0 ? (
				<section className="seller-card flex flex-col gap-2 p-[var(--hkui-space-4)]">
					<h2 className="m-0 text-sm font-bold">處理歷程</h2>
					<ol className="m-0 flex list-none flex-col gap-2 p-0">
						{detail.timeline.map((item) => (
							<li
								key={`${item.occurredAt}-${item.event}`}
								className="flex flex-wrap items-baseline gap-2 border-b border-divider pb-2 text-sm last:border-b-0 last:pb-0"
							>
								<time
									dateTime={item.occurredAt}
									className="text-[0.75rem] text-[var(--hkui-foreground-soft)]"
								>
									{formatTaipeiDateTime(item.occurredAt)}
								</time>
								<span>{dash(item.note || item.event)}</span>
							</li>
						))}
					</ol>
				</section>
			) : null}

			<FileRow detail={detail} documentId={documentId} />
		</div>
	);
}

function FileRow({
	detail,
	documentId,
}: {
	detail: SellerInvoiceDocumentDetail;
	documentId: string;
}) {
	if (!detail.summary.fileAvailable) {
		return detail.summary.fileUnavailableReason ? (
			<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
				{invoiceFileUnavailableHint(detail.summary.fileUnavailableReason)}
			</p>
		) : null;
	}

	return (
		<div className="flex flex-col gap-1">
			<a
				href={sellerInvoiceFileUrl(documentId)}
				target="_blank"
				rel="noopener noreferrer"
				className="text-sm underline"
			>
				查看文件
			</a>
			<small className="text-[var(--hkui-foreground-soft)]">
				請允許瀏覽器彈出新分頁。
			</small>
		</div>
	);
}

export default SellerInvoiceDetailPage;

function ResendNotice({ documentId }: { documentId: string }) {
	const [state, setState] = React.useState<
		| { kind: "idle" }
		| { kind: "sending" }
		| { kind: "sent"; toMasked: string }
		| { kind: "throttled" }
		| { kind: "failed" }
	>({ kind: "idle" });

	const send = async () => {
		setState({ kind: "sending" });
		try {
			const r = await resendSellerInvoiceNotification(documentId);
			setState(
				r.resent
					? { kind: "sent", toMasked: r.toMasked }
					: { kind: "throttled" },
			);
		} catch (e) {
			setState(
				isInvoiceBizCode(
					e,
					SELLER_INVOICE_BIZ_CODE.NOTIFICATION_RESEND_THROTTLED,
				)
					? { kind: "throttled" }
					: { kind: "failed" },
			);
		}
	};

	return (
		<section className="seller-card flex flex-col gap-2 p-[var(--hkui-space-4)]">
			<h2 className="m-0 text-sm font-bold">重寄通知</h2>
			<p className="m-0 text-[0.8125rem] text-[var(--hkui-foreground-soft)]">
				{"買家說沒收到發票通知時，可以在這裡重寄一次。"}
			</p>
			<div className="mt-1">
				<Button
					size="lg"
					variant="bordered"
					isLoading={state.kind === "sending"}
					loadingLabel="寄送中…"
					onClick={() => void send()}
				>
					重寄通知
				</Button>
			</div>
			{state.kind === "sent" ? (
				<p role="status" className="m-0 text-[0.75rem] text-success-700">
					{`已重新寄出到 ${state.toMasked || "買家的信箱"}。`}
				</p>
			) : null}
			{state.kind === "throttled" ? (
				<p role="status" className="m-0 text-[0.75rem] text-warning-700">
					{"剛剛才寄過，暫時不會重複寄送。請稍後再試。"}
				</p>
			) : null}
			{state.kind === "failed" ? (
				<p role="alert" className="m-0 text-[0.75rem] text-danger-700">
					{"寄送失敗，請稍後再試。"}
				</p>
			) : null}
		</section>
	);
}
