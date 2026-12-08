"use client";

import {
	INVOICE_LINE_TYPE_LABEL,
	INVOICE_TAX_CATEGORY_LABEL,
	InvoiceLineType,
} from "@/lib/codemeta/enums";
import { formatInvoiceAmount } from "@/lib/invoices/display";
import type { SellerInvoiceDocumentDetail } from "@/lib/invoices/seller-types";

const PARTY_LABEL: Record<string, string> = {
	SELLER: "賣家",
	PLATFORM: "平台",
	UNDETERMINED: "待平台確認",
};

function partyLabel(raw: string): string {
	return PARTY_LABEL[raw] ?? raw;
}

interface Props {
	detail: SellerInvoiceDocumentDetail;
}

function lineKeys(lines: SellerInvoiceDocumentDetail["lines"]): string[] {
	const seen = new Map<string, number>();
	return lines.map((line) => {
		const base = `${line.lineType}::${line.name}`;
		const nth = (seen.get(base) ?? 0) + 1;
		seen.set(base, nth);
		return `${base}::${nth}`;
	});
}

export function InvoiceSnapshotBreakdown({ detail }: Props) {
	const taxCategoryLabel = INVOICE_TAX_CATEGORY_LABEL[detail.taxCategory] ?? "";
	const keys = lineKeys(detail.lines);

	return (
		<div className="flex flex-col gap-[var(--hkui-space-3)]">
			{detail.lines.length > 0 ? (
				<ul className="m-0 flex list-none flex-col gap-2 p-0">
					{detail.lines.map((line, index) => {
						const isDiscount = line.lineType === InvoiceLineType.DISCOUNT;
						return (
							<li
								key={keys[index]}
								className="flex items-start justify-between gap-[var(--hkui-space-3)] text-[0.8125rem]"
							>
								<span className="flex min-w-0 flex-col gap-0.5">
									<span className="truncate text-[var(--hkui-foreground)]">
										{line.name ||
											INVOICE_LINE_TYPE_LABEL[line.lineType] ||
											line.lineType}
									</span>
									<span className="text-[0.75rem] text-[var(--hkui-foreground-soft)]">
										{INVOICE_LINE_TYPE_LABEL[line.lineType] ?? line.lineType}
										{line.quantity ? ` · ${line.quantity}` : ""}
									</span>
								</span>
								<span
									className={
										isDiscount
											? "shrink-0 tabular-nums text-danger-700"
											: "shrink-0 tabular-nums text-[var(--hkui-foreground)]"
									}
								>
									{formatInvoiceAmount(line.netAmount)}
								</span>
							</li>
						);
					})}
				</ul>
			) : null}

			<dl className="m-0 flex flex-col gap-2 border-t border-divider pt-[var(--hkui-space-3)] text-[0.8125rem]">
				<div className="flex items-center justify-between gap-3">
					<dt className="text-[var(--hkui-foreground-soft)]">銷售額</dt>
					<dd className="m-0 tabular-nums">
						{formatInvoiceAmount(detail.salesAmount)}
					</dd>
				</div>
				<div className="flex items-center justify-between gap-3">
					<dt className="text-[var(--hkui-foreground-soft)]">
						稅額
						{taxCategoryLabel ? (
							<span className="ml-1 text-[0.75rem]">
								（{taxCategoryLabel}）
							</span>
						) : null}
					</dt>
					<dd className="m-0 tabular-nums">
						{formatInvoiceAmount(detail.taxAmount)}
					</dd>
				</div>
				<div className="flex items-center justify-between gap-3 font-bold">
					<dt>合計</dt>
					<dd className="m-0 tabular-nums">
						{formatInvoiceAmount(detail.totalAmount)}
					</dd>
				</div>
			</dl>

			{detail.createdBy || detail.fundedBy ? (
				<p className="m-0 flex flex-wrap gap-x-3 gap-y-1 text-[0.75rem] text-[var(--hkui-foreground-soft)]">
					{detail.createdBy ? (
						<span>建立者：{partyLabel(detail.createdBy)}</span>
					) : null}
					{detail.fundedBy ? (
						<span>負擔者：{partyLabel(detail.fundedBy)}</span>
					) : null}
				</p>
			) : null}
		</div>
	);
}

export default InvoiceSnapshotBreakdown;
