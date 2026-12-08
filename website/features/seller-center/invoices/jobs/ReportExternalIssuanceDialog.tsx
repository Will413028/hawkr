"use client";

import * as React from "react";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { Input, Textarea } from "@/components/ui/Input";
import { invoiceErrorMessage } from "@/lib/invoices/buyer-repo";
import { invoiceErrorCopy } from "@/lib/invoices/errorCopy";
import {
	EXTERNAL_INVOICE_NO_PATTERN,
	EXTERNAL_ISSUANCE_NOTE_MAX,
} from "@/lib/invoices/seller-repo";

export interface ReportExternalIssuanceDialogProps {
	open: boolean;
	onClose: () => void;
	onSubmit: (args: {
		invoiceNumber: string;
		invoiceDate: string;
		note: string;
	}) => void;
	submitting: boolean;

	inProgress: boolean;
	error: unknown;
}

export function ReportExternalIssuanceDialog({
	open,
	onClose,
	onSubmit,
	submitting,
	inProgress,
	error,
}: ReportExternalIssuanceDialogProps) {
	const [invoiceNumber, setInvoiceNumber] = React.useState("");
	const [invoiceDate, setInvoiceDate] = React.useState("");
	const [note, setNote] = React.useState("");

	React.useEffect(() => {
		if (open) {
			setInvoiceNumber("");
			setInvoiceDate("");
			setNote("");
		}
	}, [open]);

	const numberInvalid =
		invoiceNumber !== "" && !EXTERNAL_INVOICE_NO_PATTERN.test(invoiceNumber);
	const canSubmit =
		EXTERNAL_INVOICE_NO_PATTERN.test(invoiceNumber) &&
		invoiceDate !== "" &&
		note.length <= EXTERNAL_ISSUANCE_NOTE_MAX &&
		!inProgress;

	const copy = invoiceErrorCopy(error);

	return (
		<Dialog
			open={open}
			onClose={onClose}
			size="sm"
			title="回報自行開立的發票號碼"
			footer={
				<div className="flex justify-end gap-2">
					<Button
						variant="light"
						size="sm"
						onClick={onClose}
						disabled={submitting}
					>
						取消
					</Button>
					<Button
						variant="solid"
						size="sm"
						isLoading={submitting}
						loadingLabel="送出中…"
						disabled={!canSubmit}
						onClick={() =>
							onSubmit({
								invoiceNumber,
								invoiceDate,
								note: note.trim(),
							})
						}
					>
						送出回報
					</Button>
				</div>
			}
		>
			<div className="flex flex-col gap-3">
				<p className="m-0 text-[0.6875rem] leading-relaxed text-foreground/70">
					{
						"填你在自家開票系統開出的那張發票。送出後這筆會標記為已由你開立，平台不會再開一次。"
					}
				</p>

				<Input
					label="發票號碼"
					description="兩碼英文字軌 ＋ 八碼數字，例如 AB12345678。"
					placeholder="AB12345678"
					value={invoiceNumber}
					onChange={(e) => setInvoiceNumber(e.target.value.toUpperCase())}
					isInvalid={numberInvalid}
					errorMessage={
						numberInvalid ? "格式是兩碼大寫英文 ＋ 八碼數字。" : undefined
					}
				/>

				<Input
					type="date"
					label="發票日期"
					description="不得早於這筆訂單的付款日。"
					value={invoiceDate}
					onChange={(e) => setInvoiceDate(e.target.value)}
				/>

				<Textarea
					label="備註（選填）"
					description={`${note.length} / ${EXTERNAL_ISSUANCE_NOTE_MAX}`}
					maxLength={EXTERNAL_ISSUANCE_NOTE_MAX}
					rows={3}
					value={note}
					onChange={(e) => setNote(e.target.value)}
				/>

				{inProgress ? (
					<p
						role="status"
						className="m-0 text-[0.6875rem] leading-relaxed text-warning-700"
					>
						{"這張發票有處理中的作業，請稍候幾秒再送出，不要重複點擊。"}
					</p>
				) : null}

				{copy ? (
					<p
						role="alert"
						className="m-0 text-[0.6875rem] leading-relaxed text-danger-700"
					>
						{copy.title}
						{copy.description ? ` ${copy.description}` : ""}
					</p>
				) : error ? (
					<p
						role="alert"
						className="m-0 text-[0.6875rem] leading-relaxed text-danger-700"
					>
						{invoiceErrorMessage(error) || "送出失敗，請稍後再試一次。"}
					</p>
				) : null}
			</div>
		</Dialog>
	);
}

export default ReportExternalIssuanceDialog;
