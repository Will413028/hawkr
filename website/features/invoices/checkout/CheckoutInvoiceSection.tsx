"use client";

import { Button, Chip } from "@/components/ui";
import type { InvoiceMethodSelection } from "@/features/invoices/checkout/InvoiceMethodSheet";
import { InvoiceModeBadge } from "@/features/invoices/components/InvoiceModeBadge";
import type { CheckoutInvoicePreview } from "@/lib/checkout/repo";

function describeSelection(s?: InvoiceMethodSelection): string | undefined {
	if (!s) return undefined;
	switch (s.kind) {
		case "profile":
			return s.displayValue;
		case "none":
			return "不使用載具（寄送至電子信箱）";
		case "taxId":
			return `公司用發票 · ${s.buyerTaxId}`;
		case "donation":
			return `捐贈發票 · 愛心碼 ${s.donationCode}`;
	}
}

export function CheckoutInvoiceSection({
	invoice,
	onChangeMethod,
	selection,
	sectionIndex,
}: {
	invoice: CheckoutInvoicePreview;

	onChangeMethod?: () => void;

	selection?: InvoiceMethodSelection;
	sectionIndex: number;
}) {
	const { invoiceMode, amount, disclosure, defaultProfile, intakeLimit } =
		invoice;
	const chosen = describeSelection(selection);

	return (
		<section className="bg-content1 border border-divider rounded-[32px] p-[18px] shadow-hk-card">
			<div className="flex items-center gap-2 mb-[14px]">
				<span className="w-6 h-6 rounded-full bg-hk-accent text-white text-[0.6875rem] font-extrabold grid place-items-center shrink-0">
					{sectionIndex}
				</span>
				<h2 className="text-sm font-extrabold text-foreground">發票與收據</h2>
				<InvoiceModeBadge mode={invoiceMode} />
			</div>

			{disclosure && disclosure.required ? (
				<div
					className="mb-3 p-[12px_14px] rounded-hkui-lg border border-warning-200 bg-warning-50"
					role="note"
				>
					<p className="text-xs font-extrabold text-warning-700">
						{disclosure.title}
					</p>
					<p className="mt-1 text-[0.6875rem] leading-relaxed text-warning-700/90">
						{disclosure.body}
					</p>
				</div>
			) : null}

			<div className="flex items-center gap-3 p-[12px_14px] bg-content2 border border-divider rounded-hkui-lg">
				<div className="flex-1 min-w-0 flex flex-col gap-[2px]">
					<span className="text-[0.625rem] font-extrabold text-hk-accent tracking-[0.05em]">
						發票方式
					</span>
					<strong className="text-xs font-extrabold text-foreground block truncate">
						{chosen ??
							(defaultProfile
								? defaultProfile.displayValue
								: "由系統依你的預設資料開立")}
					</strong>
					{!selection && defaultProfile?.label ? (
						<span className="text-[0.625rem] text-foreground/60 truncate">
							{defaultProfile.label}
						</span>
					) : null}
				</div>
				{!selection && defaultProfile?.isDefault ? (
					<Chip variant="flat" color="default" size="sm">
						預設
					</Chip>
				) : null}
				{onChangeMethod ? (
					<Button variant="light" size="sm" onClick={onChangeMethod}>
						變更發票方式
					</Button>
				) : null}
			</div>

			{amount ? (
				<details className="mt-3 group">
					<summary className="cursor-pointer text-[0.6875rem] font-extrabold text-hk-accent list-none select-none">
						查看金額明細
					</summary>
					<dl className="mt-2 flex flex-col gap-1 text-[0.6875rem]">
						<AmountRow label="商品金額" value={amount.productAmount} />
						<AmountRow label="應稅運費" value={amount.shippingAmount} />
						<AmountRow
							label="優惠折扣"
							value={amount.discountAmount}
							negative
						/>
						<div className="border-t border-divider my-1" />
						<AmountRow label="發票金額" value={amount.invoiceAmount} emphasis />
					</dl>
				</details>
			) : null}

			<p className="mt-3 text-[0.625rem] leading-relaxed text-foreground/55">
				發票將於付款完成後開立，並寄送至你的電子信箱。
			</p>

			{intakeLimit?.blocked ? (
				<div
					className="mt-3 p-[12px_14px] rounded-hkui-lg border border-danger-200 bg-danger-50"
					role="alert"
				>
					<p className="text-xs font-extrabold text-danger-700">
						此賣家暫時無法接單
					</p>
					<p className="mt-1 text-[0.6875rem] leading-relaxed text-danger-700/90">
						賣家的稅務資格正在審核中，且已達審核期間的接單上限。請稍後再試或聯繫賣家。
					</p>
				</div>
			) : null}
		</section>
	);
}

function AmountRow({
	label,
	value,
	negative,
	emphasis,
}: {
	label: string;
	value: string;
	negative?: boolean;
	emphasis?: boolean;
}) {
	const shown = formatNtd(value);
	return (
		<div className="flex justify-between gap-3">
			<dt
				className={`min-w-0 ${emphasis ? "font-extrabold text-foreground" : "text-foreground/70"}`}
			>
				{label}
			</dt>
			<dd
				className={
					emphasis ? "font-extrabold text-foreground" : "text-foreground/80"
				}
			>
				{negative && shown !== "—" ? `−${shown}` : shown}
			</dd>
		</div>
	);
}

function formatNtd(raw: string): string {
	const n = Number(raw);
	if (!raw || !Number.isFinite(n)) return "—";
	return `NT$ ${n.toLocaleString("zh-TW")}`;
}
