"use client";

import * as React from "react";
import Link from "@/components/shared/Link";
import { useSellerIdentity } from "@/components/shared/useSellerIdentity";
import Button from "@/components/ui/Button";
import { Chip } from "@/components/ui/Chip";
import {
	INVOICE_FULFILLMENT_MODE_LABEL,
	INVOICE_MANUAL_REASON_LABEL,
	InvoiceFulfillmentMode,
} from "@/lib/codemeta/enums";
import { formatTaipeiDate, formatTaipeiDateTime } from "@/lib/date/taipei";
import {
	useOrderExternalIssuances,
	useReportExternalIssuance,
} from "@/lib/hooks/useSellerInvoiceRemedy";
import {
	useSellerInvoiceDocument,
	useSellerInvoiceDocuments,
} from "@/lib/hooks/useSellerInvoices";
import { invoiceFileUnavailableHint } from "@/lib/invoices/orderInvoiceState";
import { sellerInvoiceFileUrl } from "@/lib/invoices/seller-repo";
import type {
	InvoiceJobInfo,
	SellerInvoiceDocumentDetail,
	SellerInvoiceDocumentItem,
} from "@/lib/invoices/seller-types";
import { InvoiceSnapshotBreakdown } from "./components/InvoiceSnapshotBreakdown";
import {
	invoiceDocumentDisplay,
	isInvoiceDocumentAbnormal,
	isInvoiceDocumentProcessing,
} from "./invoiceDocumentDisplay";
import { ReportExternalIssuanceDialog } from "./jobs/ReportExternalIssuanceDialog";
import { pickPrimaryInvoiceDocument } from "./pickPrimaryInvoiceDocument";

interface Props {
	orderNo: string;
}

export function SellerOrderInvoiceCard({ orderNo }: Props) {
	const { isSuspended } = useSellerIdentity();

	const listParams = React.useMemo(
		() => ({ orderNo, page: 1, pageSize: 10 }),
		[orderNo],
	);
	const { page: list, loading: listLoading } =
		useSellerInvoiceDocuments(listParams);

	const items = list?.records ?? [];
	const primary: SellerInvoiceDocumentItem | null =
		pickPrimaryInvoiceDocument(items);

	const { detail, loading: detailLoading } = useSellerInvoiceDocument(
		primary?.summary.documentId ?? "",
	);

	const { records: issuances } = useOrderExternalIssuances(orderNo);
	const reported = issuances.find((job) => job.reportedAt !== "");
	const reportable = issuances.find((job) => job.canReportExternal);

	const mode = primary?.invoiceMode ?? "";
	const isReceipt = mode === InvoiceFulfillmentMode.PLATFORM_RECEIPT;
	const isSelfIssue = mode === InvoiceFulfillmentMode.SELLER_SELF_ISSUE;
	const status = primary?.summary.status ?? "";
	const display = invoiceDocumentDisplay(status);
	const jobId = detail?.latestJobId || primary?.latestJobId || "";

	return (
		<section className="seller-card">
			<header className="seller-card__head flex items-center justify-between gap-3">
				<h2>{isReceipt ? "收據" : "發票與收據"}</h2>
				{primary ? (
					<Chip variant="flat" color={display.color} size="sm">
						{display.label}
					</Chip>
				) : null}
			</header>

			{isSuspended ? (
				<p role="status" className="m-0 p-4 text-sm">
					帳號停權期間無法查看發票明細。已開立的發票仍會正常寄送給買家。
				</p>
			) : listLoading ? (
				<p className="m-0 p-4 text-sm text-[var(--hkui-foreground-soft)]">
					載入中…
				</p>
			) : !primary ? (
				<p className="m-0 p-4 text-sm text-[var(--hkui-foreground-soft)]">
					這張訂單尚未付款；發票會在付款成功後開立。
				</p>
			) : (
				<div className="flex flex-col gap-[var(--hkui-space-3)] p-4 pt-0">
					{isInvoiceDocumentAbnormal(status) ? (
						<section
							role="alert"
							className="flex flex-col gap-1 rounded-hkui-lg border border-[var(--hkui-warning-200)] bg-warning-50 p-3 text-warning-700"
						>
							<strong className="text-sm font-bold">
								{display.label}
								{detail?.manualReasonCode
									? `：${INVOICE_MANUAL_REASON_LABEL[detail.manualReasonCode] ?? detail.manualReasonCode}`
									: ""}
							</strong>
							<p className="m-0 text-[0.8125rem]">
								平台會繼續處理這筆發票，你不需要重新開立。
							</p>

							{jobId ? (
								<Link
									href={`/seller-center/invoices/jobs/${encodeURIComponent(jobId)}`}
									className="text-sm underline"
								>
									查看異常
								</Link>
							) : null}
						</section>
					) : null}

					{isInvoiceDocumentProcessing(status) ? (
						<p
							role="status"
							className="m-0 text-[0.8125rem] text-[var(--hkui-foreground-soft)]"
						>
							系統正在開立發票，完成後會通知買家。
						</p>
					) : null}

					{isSelfIssue ? (
						<p
							role="status"
							className="m-0 text-[0.8125rem] text-[var(--hkui-foreground-soft)]"
						>
							這張訂單由你自行開立發票。平台不會替你開立或交付。
						</p>
					) : null}

					<p
						role="status"
						className="m-0 text-[0.8125rem] text-[var(--hkui-foreground-soft)]"
					>
						此狀態不影響這張訂單的出貨流程。
					</p>

					<dl className="seller-order-detail__info">
						<Row
							label="開票方式"
							value={INVOICE_FULFILLMENT_MODE_LABEL[mode] ?? mode}
						/>

						<Row label="發票號碼" value={primary.summary.invoiceNumber} />
						<Row
							label="開立時間"
							value={formatTaipeiDateTime(primary.summary.issuedAt)}
						/>
						{detailLoading ? (
							<div>
								<dt>連線版本</dt>
								<dd>
									<span className="block h-3 w-16 animate-pulse rounded bg-[var(--hkui-default-200)] motion-reduce:animate-none motion-reduce:opacity-70" />
								</dd>
							</div>
						) : (
							<Row label="連線版本" value={detail?.cutoverVersion ?? ""} />
						)}
					</dl>

					{detail ? (
						<details className="text-sm">
							<summary className="cursor-pointer font-bold">
								金額與稅額明細
							</summary>
							<div className="pt-3">
								<InvoiceSnapshotBreakdown detail={detail} />
							</div>
						</details>
					) : null}

					{reported ? <ReportedIssuance job={reported} /> : null}

					{reportable ? (
						<ReportExternalIssuance job={reportable} orderNo={orderNo} />
					) : null}

					<ViewDocumentLink detail={detail} primary={primary} />
				</div>
			)}
		</section>
	);
}

function ReportedIssuance({ job }: { job: InvoiceJobInfo }) {
	return (
		<section
			role="status"
			className="flex flex-col gap-2 rounded-hkui-lg border border-divider bg-content2 p-3"
		>
			<strong className="text-sm font-bold">自行開立的發票</strong>
			<dl className="m-0 flex flex-col gap-1 text-[0.8125rem]">
				<Row label="發票號碼" value={job.externalInvoiceNo} inline />
				<Row
					label="發票日期"
					value={formatTaipeiDate(job.externalInvoiceDate)}
					inline
				/>
				<Row
					label="回報時間"
					value={formatTaipeiDateTime(job.reportedAt)}
					inline
				/>
			</dl>
			<p className="m-0 text-[0.75rem] text-[var(--hkui-foreground-soft)]">
				這筆已由你自行開立並回報完成，平台不會再次開立。
			</p>
		</section>
	);
}

function ReportExternalIssuance({
	job,
	orderNo,
}: {
	job: InvoiceJobInfo;
	orderNo: string;
}) {
	const [open, setOpen] = React.useState(false);
	const { report, reporting, error, succeeded, inProgress, reset } =
		useReportExternalIssuance({
			jobId: job.jobId,
			orderNo,
			expectedVersion: job.version,
		});

	React.useEffect(() => {
		if (succeeded) setOpen(false);
	}, [succeeded]);

	return (
		<section className="flex flex-col gap-2 rounded-hkui-lg border border-divider bg-content2 p-3">
			<strong className="text-sm font-bold">回報自行開立的發票</strong>
			<p className="m-0 text-[0.75rem] text-[var(--hkui-foreground-soft)]">
				{"如果你已經自己開好這張發票，把號碼回報進來，平台就不會再開一次。"}
			</p>
			<div>
				<Button
					size="sm"
					variant="bordered"
					onClick={() => {
						reset();
						setOpen(true);
					}}
				>
					回報發票號碼
				</Button>
			</div>
			<ReportExternalIssuanceDialog
				open={open}
				onClose={() => setOpen(false)}
				onSubmit={report}
				submitting={reporting}
				inProgress={inProgress}
				error={error}
			/>
		</section>
	);
}

function ViewDocumentLink({
	detail,
	primary,
}: {
	detail: SellerInvoiceDocumentDetail | null;
	primary: SellerInvoiceDocumentItem;
}) {
	const available =
		detail?.summary.fileAvailable ?? primary.summary.fileAvailable;
	const reason =
		detail?.summary.fileUnavailableReason ??
		primary.summary.fileUnavailableReason;

	if (!available) {
		return reason ? (
			<p className="m-0 text-[0.75rem] text-[var(--hkui-foreground-soft)]">
				{invoiceFileUnavailableHint(reason)}
			</p>
		) : null;
	}

	return (
		<div className="flex flex-col gap-1">
			<a
				href={sellerInvoiceFileUrl(primary.summary.documentId)}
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

function Row({
	label,
	value,
	inline,
}: {
	label: string;
	value: string;
	inline?: boolean;
}) {
	if (!value) return null;
	if (inline) {
		return (
			<div className="flex items-center justify-between gap-3">
				<dt className="text-[var(--hkui-foreground-soft)]">{label}</dt>
				<dd className="m-0">{value}</dd>
			</div>
		);
	}
	return (
		<div>
			<dt>{label}</dt>
			<dd>{value}</dd>
		</div>
	);
}

export default SellerOrderInvoiceCard;
