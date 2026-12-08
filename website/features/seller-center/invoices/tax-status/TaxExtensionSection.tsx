"use client";

import * as React from "react";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { Textarea } from "@/components/ui/Input";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useRequestSellerTaxExtension } from "@/lib/hooks/useSellerInvoiceRemedy";
import type { SellerTaxProfile } from "@/lib/invoices/seller-types";

const REASON_MAX = 200;

export function TaxExtensionSection({
	profile,
}: {
	profile: SellerTaxProfile;
}) {
	const ext = useRequestSellerTaxExtension(profile.version);
	const [open, setOpen] = React.useState(false);
	const [reason, setReason] = React.useState("");

	React.useEffect(() => {
		if (ext.succeeded) setOpen(false);
	}, [ext.succeeded]);

	const pending = profile.pendingExtensionRequest;

	if (!profile.canRequestExtension) return null;

	return (
		<section className="seller-card flex flex-col gap-2 p-[var(--hkui-space-4)]">
			<strong className="text-sm font-bold">需要更多時間準備文件？</strong>

			{pending ? (
				<div
					data-testid="tax-extension-pending"
					className="m-0 rounded-hkui-md border border-info-200 bg-info-50 p-3 text-xs leading-relaxed text-info-700"
				>
					<strong className="font-bold">
						{`已於 ${formatTaipeiDate(pending.requestedAt)} 送出申請，等待平台審核。`}
					</strong>
					{pending.reason ? (
						<p className="m-0 mt-1 whitespace-pre-wrap break-words">
							{`你填的原因：${pending.reason}`}
						</p>
					) : null}
				</div>
			) : null}
			<p className="m-0 text-[0.8125rem] text-[var(--hkui-foreground-soft)]">
				{profile.deadlineAt
					? `目前的補件期限是 ${formatTaipeiDate(profile.deadlineAt)}。可以申請延長一次。`
					: "可以申請延長一次補件期限。"}
			</p>
			<p className="m-0 text-[0.75rem] text-[var(--hkui-foreground-soft)]">
				{
					"延長的是平台的資料補件期限，不是法定開票寬限期。期間仍應依法開立與交付發票。"
				}
			</p>
			<div className="mt-1">
				<Button size="lg" variant="bordered" onClick={() => setOpen(true)}>
					申請延長期限
				</Button>
			</div>

			<Dialog
				open={open}
				onClose={() => setOpen(false)}
				size="sm"
				title="申請延長期限"
				footer={
					<div className="flex justify-end gap-2">
						<Button
							variant="light"
							size="sm"
							onClick={() => setOpen(false)}
							disabled={ext.requesting}
						>
							取消
						</Button>
						<Button
							variant="solid"
							size="sm"
							isLoading={ext.requesting}
							loadingLabel="送出中…"
							disabled={!reason.trim()}
							onClick={() => ext.request(reason.trim())}
						>
							送出申請
						</Button>
					</div>
				}
			>
				<div className="flex flex-col gap-2">
					<Textarea
						label="申請原因"
						description={`${reason.length} / ${REASON_MAX}　平台會依原因決定是否核准。`}
						maxLength={REASON_MAX}
						rows={4}
						value={reason}
						onChange={(e) => setReason(e.target.value)}
					/>
					{ext.error ? (
						<p
							role="alert"
							className="text-[0.6875rem] leading-relaxed text-danger-700"
						>
							{"送出失敗。可能已經延長過或期限狀態已變更，請重新整理後再試。"}
						</p>
					) : null}
				</div>
			</Dialog>
		</section>
	);
}
