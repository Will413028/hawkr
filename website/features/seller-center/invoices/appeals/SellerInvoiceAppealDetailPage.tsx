"use client";

import * as React from "react";
import { BackLink } from "@/components/shared/BackLink";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { Chip } from "@/components/ui/Chip";
import { SlaCountdown } from "@/features/invoices/components/SlaCountdown";
import { INVOICE_COMPLAINT_ACTION_LABEL } from "@/lib/codemeta/enums";
import { formatTaipeiDate, formatTaipeiDateTime } from "@/lib/date/taipei";
import {
	useRespondSellerInvoiceComplaint,
	useSellerInvoiceComplaint,
} from "@/lib/hooks/useSellerInvoiceRemedy";
import type {
	SellerInvoiceComplaint,
	SellerInvoiceComplaintResponse,
} from "@/lib/invoices/seller-types";
import {
	invoiceComplaintDisplay,
	isComplaintClosed,
	isComplaintOverdue,
} from "../invoiceComplaintDisplay";
import { InvoiceComplaintRespondDialog } from "./InvoiceComplaintRespondDialog";

const APPEALS_HREF = "/seller-center/invoices/appeals";

function dash(value: string): string {
	return value || "—";
}

const ACTOR_LABEL: Record<string, string> = {
	SELLER: "你",
	ADMIN: "平台",
	BUYER: "買家",
	SYSTEM: "系統",
};

export function SellerInvoiceAppealDetailPage({
	complaintId,
}: {
	complaintId: string;
}) {
	const { complaint, loading, error, refresh } =
		useSellerInvoiceComplaint(complaintId);

	return (
		<SellerPageShell
			title="申訴詳情"
			eyebrow="買家發票申訴"
			subtitle={
				complaint ? (
					<CopyableCaseNo value={complaint.caseNo || complaint.complaintId} />
				) : undefined
			}
			actions={
				<BackLink fallbackHref={APPEALS_HREF} className="text-sm underline">
					返回列表
				</BackLink>
			}
		>
			<Link href={APPEALS_HREF} className="text-sm underline">
				返回買家發票申訴
			</Link>

			{loading ? (
				<DetailSkeleton />
			) : !complaint ? (
				<section
					role="alert"
					className="seller-card flex flex-col items-center gap-[var(--hkui-space-3)] p-6 text-center"
				>
					<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
						找不到這件申訴。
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
						<Link href={APPEALS_HREF} className="text-sm underline">
							返回列表
						</Link>
					</div>
				</section>
			) : (
				<ComplaintBody complaint={complaint} />
			)}
		</SellerPageShell>
	);
}

function DetailSkeleton() {
	return (
		<div
			role="status"
			aria-busy="true"
			aria-label="載入中"
			className="flex flex-col gap-[var(--hkui-space-4)]"
		>
			{["a", "b", "c", "d"].map((key) => (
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

function ComplaintBody({ complaint }: { complaint: SellerInvoiceComplaint }) {
	const display = invoiceComplaintDisplay(complaint.status);
	const [respondOpen, setRespondOpen] = React.useState(false);
	const respond = useRespondSellerInvoiceComplaint(
		complaint.complaintId,
		complaint.version,
	);

	React.useEffect(() => {
		if (respond.succeeded) {
			setRespondOpen(false);
			respond.reset();
		}
	}, [respond.succeeded, respond.reset]);
	const closed = isComplaintClosed(complaint.status);
	const overdue = isComplaintOverdue(
		complaint.status,
		complaint.remainingBusinessDays,
	);
	const reopened =
		complaint.reopenCount !== "" && Number(complaint.reopenCount) > 0;
	const orderHref = complaint.orderNo
		? `/seller-center/orders/${encodeURIComponent(complaint.orderNo)}`
		: "";

	return (
		<div className="flex flex-col gap-[var(--hkui-space-4)]">
			<section
				role="status"
				className={[
					"flex flex-wrap items-center justify-between gap-2 rounded-hkui-lg border p-[var(--hkui-space-4)]",
					closed
						? "border-divider bg-content2 text-[var(--hkui-foreground-soft)]"
						: overdue
							? "border-[var(--hkui-danger-200)] bg-danger-50 text-danger-700"
							: "border-[var(--hkui-warning-200)] bg-warning-50 text-warning-700",
				].join(" ")}
			>
				<strong className="text-sm font-bold">
					{closed
						? "這件申訴已結案。"
						: overdue
							? "已逾期，請儘快回覆。"
							: "請在期限內回覆這件申訴。"}
				</strong>
				{closed ? null : (
					<SlaCountdown
						remainingBusinessDays={complaint.remainingBusinessDays}
						overdueBusinessDays={complaint.overdueBusinessDays}
					/>
				)}
			</section>

			{closed ? null : (
				<section className="seller-card flex flex-col gap-2 p-[var(--hkui-space-4)]">
					<strong className="text-sm font-bold">回覆這件申訴</strong>
					<p className="m-0 text-[0.8125rem] text-[var(--hkui-foreground-soft)]">
						{"處理完成後在這裡回報，買家會收到通知。逾期未回覆會累積違規記錄。"}
					</p>
					<div className="mt-1">
						<Button
							size="lg"
							variant="solid"
							onClick={() => setRespondOpen(true)}
						>
							{complaint.responses.length > 0 ? "補充說明" : "回覆申訴"}
						</Button>
					</div>
				</section>
			)}

			<InvoiceComplaintRespondDialog
				open={respondOpen}
				onClose={() => {
					setRespondOpen(false);
					respond.reset();
				}}
				submitting={respond.responding}
				error={respond.error}
				onSubmit={(args) => respond.respond(args)}
			/>

			<section className="seller-card flex flex-col gap-2 p-[var(--hkui-space-4)]">
				<div className="flex flex-wrap items-center justify-between gap-2">
					<h2 className="m-0 text-sm font-bold">申訴內容</h2>
					<span className="flex flex-wrap items-center gap-2">
						<Chip variant="flat" color={display.color} size="sm">
							{display.label}
						</Chip>

						{reopened ? (
							<Chip variant="flat" color="warning" size="sm">
								{`已重開 ${complaint.reopenCount} 次`}
							</Chip>
						) : null}
					</span>
				</div>
				<dl className="seller-order-detail__info">
					<div>
						<dt>訂單編號</dt>
						<dd>
							{orderHref ? (
								<Link href={orderHref} className="underline">
									<code>{complaint.orderNo}</code>
								</Link>
							) : (
								"—"
							)}
						</dd>
					</div>
					<div>
						<dt>申訴時間</dt>
						<dd>{dash(formatTaipeiDateTime(complaint.createdAt))}</dd>
					</div>
					{complaint.buyerMaskedName ? (
						<div>
							<dt>買家</dt>
							<dd>{complaint.buyerMaskedName}</dd>
						</div>
					) : null}
					{complaint.buyerReviewDueAt ? (
						<div>
							<dt>買家確認期限</dt>
							<dd>{dash(formatTaipeiDate(complaint.buyerReviewDueAt))}</dd>
						</div>
					) : null}
				</dl>
				{complaint.description ? (
					<p className="m-0 whitespace-pre-wrap text-sm">
						{complaint.description}
					</p>
				) : null}
				{orderHref ? (
					<Link href={orderHref} className="text-sm underline">
						查看這張訂單的發票狀態
					</Link>
				) : null}
			</section>

			<section className="seller-card flex flex-col gap-2 p-[var(--hkui-space-4)]">
				<h2 className="m-0 text-sm font-bold">處理紀錄</h2>
				{complaint.responses.length === 0 ? (
					<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
						尚未有任何處理紀錄。
					</p>
				) : (
					<ol className="m-0 flex list-none flex-col gap-3 p-0">
						{[...complaint.responses]
							.sort((a, b) => a.occurredAt.localeCompare(b.occurredAt))
							.map((item) => (
								<ResponseRow key={item.responseId} item={item} />
							))}
					</ol>
				)}
			</section>
		</div>
	);
}

function ResponseRow({ item }: { item: SellerInvoiceComplaintResponse }) {
	return (
		<li className="flex flex-col gap-1 border-b border-divider pb-3 last:border-b-0 last:pb-0">
			<span className="flex flex-wrap items-baseline gap-2">
				<strong className="text-sm font-bold">
					{ACTOR_LABEL[item.actor] ?? dash(item.actor)}
				</strong>
				<span className="text-sm">
					{INVOICE_COMPLAINT_ACTION_LABEL[item.action] ?? dash(item.action)}
				</span>
				{item.occurredAt ? (
					<time
						dateTime={item.occurredAt}
						className="text-[0.75rem] text-[var(--hkui-foreground-soft)]"
					>
						{formatTaipeiDateTime(item.occurredAt)}
					</time>
				) : null}
			</span>
			{item.note ? (
				<p className="m-0 whitespace-pre-wrap text-[0.8125rem] text-[var(--hkui-foreground-soft)]">
					{item.note}
				</p>
			) : null}
		</li>
	);
}

function CopyableCaseNo({ value }: { value: string }) {
	const [copied, setCopied] = React.useState(false);

	return (
		<span className="flex flex-wrap items-center gap-2">
			<code className="break-all">{value}</code>
			<Button
				size="sm"
				variant="bordered"
				onClick={() => {
					void navigator.clipboard?.writeText(value).then(() => {
						setCopied(true);
						window.setTimeout(() => setCopied(false), 2000);
					});
				}}
			>
				{copied ? "已複製" : "複製"}
			</Button>
		</span>
	);
}

export default SellerInvoiceAppealDetailPage;
