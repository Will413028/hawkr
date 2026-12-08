"use client";

import * as React from "react";
import Button from "@/components/ui/Button";
import { InvoiceComplaintSection } from "@/features/invoices/components/InvoiceComplaintSection";
import { InvoiceDocumentCard } from "@/features/invoices/components/InvoiceDocumentCard";
import { InvoiceModeBadge } from "@/features/invoices/components/InvoiceModeBadge";
import { InvoiceStateBanner } from "@/features/invoices/components/InvoiceStateBanner";
import {
	INVOICE_COMPLAINT_ERROR_TEXT,
	INVOICE_COMPLAINT_TEXT,
	INVOICE_ORDER_TEXT,
} from "@/features/invoices/i18n";
import { InvoiceComplaintDialog } from "@/features/invoices/screens/InvoiceComplaintDialog";
import {
	INVOICE_DOCUMENT_KIND_LABEL,
	InvoiceDocumentStatus,
} from "@/lib/codemeta/generated";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { useOrderInvoice } from "@/lib/hooks/useOrderInvoice";
import {
	complaintIdFromError,
	createInvoiceComplaint,
	createInvoiceCorrection,
	fetchInvoiceCorrection,
	INVOICE_BIZ_CODE,
	INVOICE_COMPLAINT_REASON_NOT_RECEIVED,
	invoiceBizCode,
	invoiceErrorMessage,
	listOrderInvoiceComplaints,
	newIdempotencyKey,
} from "@/lib/invoices/buyer-repo";
import { correctionEntry } from "@/lib/invoices/correctionEntry";
import { correctionResultNotice } from "@/lib/invoices/correctionRejectNotice";
import { orderInvoiceEmptyHint } from "@/lib/invoices/orderInvoiceState";
import type {
	InvoiceCorrection,
	InvoiceCorrectionInput,
	InvoiceDocumentSummary,
} from "@/lib/invoices/types";
import { useNotificationToast } from "@/lib/notifications/toast-context";
import {
	InvoiceLoadingLines,
	ORDER_INVOICE_HEADER_CLASS,
} from "../components/InvoiceSectionLoading";
import { InvoiceCorrectionDialog } from "./InvoiceCorrectionDialog";

const T = INVOICE_ORDER_TEXT;
const C = INVOICE_COMPLAINT_TEXT;

const SECTION_CLASS =
	"bg-content1 border border-divider rounded-hkui-lg p-5 mb-0";

const COMPLAINT_REASONS = [
	{
		value: INVOICE_COMPLAINT_REASON_NOT_RECEIVED,
		label: INVOICE_COMPLAINT_TEXT.reasonNotReceived,
	},
];

function currentDocument(
	documents: InvoiceDocumentSummary[],
): InvoiceDocumentSummary | null {
	for (let i = documents.length - 1; i >= 0; i -= 1) {
		const candidate = documents[i];
		if (candidate && candidate.status === InvoiceDocumentStatus.ISSUED) {
			return candidate;
		}
	}
	return null;
}

interface OrderInvoiceSectionProps {
	orderNo: string;

	sellerName?: string;
}

export function OrderInvoiceSection({
	orderNo,
	sellerName = "",
}: OrderInvoiceSectionProps) {
	const { invoice, loading, notFound, error, refresh } =
		useOrderInvoice(orderNo);
	const toast = useNotificationToast();

	const [dialogOpen, setDialogOpen] = React.useState(false);

	const correction = correctionEntry(invoice);

	const [correctionOpen, setCorrectionOpen] = React.useState(false);
	const [correctionSubmitting, setCorrectionSubmitting] = React.useState(false);
	const [correctionError, setCorrectionError] = React.useState("");
	const [correctionNotice, setCorrectionNotice] = React.useState("");
	const correctionIdem = React.useRef("");

	const latestCorrectionId = invoice?.latestCorrectionId ?? "";
	const [latestCorrection, setLatestCorrection] =
		React.useState<InvoiceCorrection | null>(null);
	React.useEffect(() => {
		if (!latestCorrectionId) {
			setLatestCorrection(null);
			return;
		}
		let alive = true;
		void fetchInvoiceCorrection(orderNo, latestCorrectionId)
			.then((c) => {
				if (alive) setLatestCorrection(c);
			})
			.catch(() => {
				if (alive) setLatestCorrection(null);
			});
		return () => {
			alive = false;
		};
	}, [orderNo, latestCorrectionId]);

	const submitCorrection = async (
		input: InvoiceCorrectionInput,
		reason: string,
	) => {
		if (!invoice) return;
		setCorrectionSubmitting(true);
		setCorrectionError("");
		try {
			const result = await createInvoiceCorrection(
				orderNo,
				input,
				correction.expectedSnapshotVersion,
				reason,
				correctionIdem.current,
			);
			setCorrectionNotice(correctionResultNotice(result));
			await refresh();
		} catch (e) {
			setCorrectionError(invoiceErrorMessage(e));
		} finally {
			setCorrectionSubmitting(false);
		}
	};
	const [submitting, setSubmitting] = React.useState(false);
	const [dialogError, setDialogError] = React.useState("");

	const [foundComplaintId, setFoundComplaintId] = React.useState("");
	const idemKeyRef = React.useRef("");
	const complaintRef = React.useRef<HTMLElement | null>(null);
	const [focusComplaint, setFocusComplaint] = React.useState(false);

	React.useEffect(() => {
		if (!focusComplaint) return;
		const node = complaintRef.current;
		if (node) {
			node.scrollIntoView({ block: "center", behavior: "smooth" });
			node.focus({ preventScroll: true });
		}
		setFocusComplaint(false);
	}, [focusComplaint]);

	if (notFound) return null;

	if (loading && !invoice) {
		return (
			<section className={SECTION_CLASS} role="status" aria-busy="true">
				<div className={ORDER_INVOICE_HEADER_CLASS}>
					<h2 className="m-0 text-base font-semibold">{T.cardTitle}</h2>
					<span
						aria-hidden="true"
						className="h-6 w-20 animate-pulse rounded-full bg-content2 motion-reduce:animate-none"
					/>
				</div>
				<InvoiceLoadingLines />
			</section>
		);
	}

	if (!invoice) {
		if (!error) return null;
		return (
			<section className={SECTION_CLASS}>
				<h2 className="text-base font-semibold mb-3">{T.cardTitle}</h2>
				<p className="m-0 text-sm font-semibold text-danger-700" role="alert">
					{error}
				</p>
				<button
					type="button"
					className="mt-2 inline-flex min-h-[44px] items-center bg-transparent p-0 text-sm font-semibold text-hk-primary underline underline-offset-2"
					onClick={() => void refresh()}
				>
					{T.retry}
				</button>
			</section>
		);
	}

	const current = currentDocument(invoice.documents);
	const complaintId = invoice.existingComplaintId || foundComplaintId;
	const showEntry = invoice.canFileComplaint && !complaintId;
	const showOpensAt =
		!invoice.canFileComplaint &&
		!complaintId &&
		invoice.complaintOpensAt !== "";

	const openDialog = () => {
		idemKeyRef.current = newIdempotencyKey();
		setDialogError("");
		setDialogOpen(true);
	};

	const submitComplaint = async (reasonCode: string, description: string) => {
		setSubmitting(true);
		setDialogError("");
		try {
			const created = await createInvoiceComplaint(
				orderNo,
				{ reasonCode, description },
				idemKeyRef.current,
			);
			setFoundComplaintId(created.complaintId);
			setDialogOpen(false);
			await refresh();
			toast.show({
				variant: "success",
				title: C.createdToastTitle,
				body: C.createdToastBody(created.caseNo),
				dedupeKey: `invoice-complaint-created:${orderNo}`,
			});
			setFocusComplaint(true);
		} catch (err) {
			const code = invoiceBizCode(err);
			if (code === INVOICE_BIZ_CODE.COMPLAINT_DUPLICATE) {
				let existing = complaintIdFromError(err);
				if (!existing) {
					try {
						const records = await listOrderInvoiceComplaints(orderNo);
						existing = records[0]?.complaintId ?? "";
					} catch {}
				}
				if (existing) setFoundComplaintId(existing);
				setDialogOpen(false);
				await refresh();
				setFocusComplaint(true);
				return;
			}
			if (code === INVOICE_BIZ_CODE.IDEMPOTENCY_PAYLOAD_MISMATCH) {
				console.error("invoice complaint idempotency mismatch", err);
				idemKeyRef.current = newIdempotencyKey();
				setDialogError(INVOICE_COMPLAINT_ERROR_TEXT.idempotencyMismatch);
				return;
			}
			if (code === INVOICE_BIZ_CODE.COMPLAINT_NOT_OPEN_YET) {
				setDialogError(INVOICE_COMPLAINT_ERROR_TEXT.notOpenYet);
				await refresh();
				return;
			}
			if (code === INVOICE_BIZ_CODE.DOCUMENT_NOT_FOUND) {
				setDialogError(INVOICE_COMPLAINT_ERROR_TEXT.notFound);
				return;
			}
			setDialogError(INVOICE_COMPLAINT_ERROR_TEXT.generic);
		} finally {
			setSubmitting(false);
		}
	};

	return (
		<section className={SECTION_CLASS}>
			<div className={ORDER_INVOICE_HEADER_CLASS}>
				<h2 className="m-0 text-base font-semibold">{T.cardTitle}</h2>
				<InvoiceModeBadge mode={invoice.invoiceMode} />
			</div>

			<InvoiceStateBanner
				state={invoice.state}
				notice={invoice.stateNotice}
				onRefresh={() => void refresh()}
			/>

			{invoice.documents.length > 0 ? (
				<ul className="mt-3 flex list-none flex-col gap-3 p-0">
					{invoice.documents.map((document) => (
						<InvoiceDocumentCard
							key={document.documentId}
							orderNo={invoice.orderNo}
							document={document}
							siblings={invoice.documents}
							isCurrent={current?.documentId === document.documentId}
							notifiedEmailMasked={invoice.notifiedEmailMasked}
						/>
					))}
				</ul>
			) : (
				<p className="m-0 mt-3 text-sm text-hk-muted">
					{orderInvoiceEmptyHint(invoice.state)}
				</p>
			)}

			{invoice.documents.length > 0 ? (
				<p
					className="m-0 mt-4 rounded-hkui-md border border-info-200 bg-info-50 p-3 text-xs leading-relaxed text-info-700"
					role="status"
				>
					{invoice.shippingFeeNotice || T.shippingFeeNotice}
				</p>
			) : null}

			{latestCorrection ? (
				<p
					className="m-0 mt-4 rounded-hkui-md border border-info-200 bg-info-50 p-3 text-xs leading-relaxed text-info-700"
					data-testid="invoice-correction-status"
					role="status"
				>
					{correctionResultNotice(latestCorrection)}
				</p>
			) : null}

			{showEntry || correction.visible ? (
				<div className="mt-4 flex flex-wrap justify-end gap-2">
					{correction.visible ? (
						<Button
							variant="light"
							size="sm"
							onClick={() => {
								correctionIdem.current = newIdempotencyKey();
								setCorrectionNotice("");
								setCorrectionError("");
								setCorrectionOpen(true);
							}}
						>
							修改發票資料
						</Button>
					) : null}
					{showEntry ? (
						<Button
							variant="light"
							color="warning"
							size="sm"
							onClick={openDialog}
						>
							{C.entryCta}
						</Button>
					) : null}
				</div>
			) : null}

			<InvoiceCorrectionDialog
				open={correctionOpen}
				onClose={() => setCorrectionOpen(false)}
				submitting={correctionSubmitting}
				errorMessage={correctionError}
				resultNotice={correctionNotice}
				onSubmit={(input, reason) => {
					void submitCorrection(input, reason);
				}}
			/>

			{showOpensAt ? (
				<p className="m-0 mt-4 text-xs text-hk-muted">
					{C.notOpenYet(
						formatTaipeiDateTime(invoice.complaintOpensAt) ||
							invoice.complaintOpensAt,
					)}
				</p>
			) : null}

			{complaintId ? (
				<InvoiceComplaintSection
					ref={complaintRef}
					orderNo={invoice.orderNo}
					complaintId={complaintId}
				/>
			) : null}

			<InvoiceComplaintDialog
				open={dialogOpen}
				orderNo={invoice.orderNo}
				sellerName={sellerName}
				expectedDocLabel={
					current
						? (INVOICE_DOCUMENT_KIND_LABEL[current.documentKind] ?? "")
						: (INVOICE_DOCUMENT_KIND_LABEL[
								invoice.documents[0]?.documentKind ?? ""
							] ?? "")
				}
				reasonOptions={COMPLAINT_REASONS}
				submitting={submitting}
				errorMessage={dialogError}
				onClose={() => {
					if (submitting) return;
					setDialogOpen(false);
				}}
				onSubmit={(reasonCode, description) =>
					void submitComplaint(reasonCode, description)
				}
			/>
		</section>
	);
}

export default OrderInvoiceSection;
