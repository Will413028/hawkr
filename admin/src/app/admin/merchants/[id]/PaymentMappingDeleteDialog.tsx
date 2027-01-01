"use client";

import { useState } from "react";
import { StoreReference } from "@/components/reference/Reference";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { GovernanceNoticeBanner } from "./GovernanceNotice";

interface PaymentMappingDeleteDialogProps {
	storeId: string;
	provider: string;

	externalAccountId: string;
	onClose: () => void;

	onConfirm: () => Promise<void>;
}

export default function PaymentMappingDeleteDialog({
	storeId,
	provider,
	externalAccountId,
	onClose,
	onConfirm,
}: PaymentMappingDeleteDialogProps) {
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const handleConfirm = async () => {
		setError(null);
		setSubmitting(true);
		try {
			await onConfirm();
		} catch (caught) {
			setError(
				connectErrorText(
					caught,
					"刪除對應失敗，帳戶沒有變動；請確認網路狀態後再試一次。",
				),
			);
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title="確定已在金流商處理這個收款帳戶嗎？"
			titleIcon="account_balance"
			description="這個動作不會呼叫金流商：只刪除平台這邊的帳戶對應，並記下是誰、什麼時候刪的。刪除之後平台找不回外部帳戶，請先確認金流商那邊已經關閉或處理。"
			closeLabel="關閉刪除對應視窗"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button
						variant="ghost"
						type="button"
						onClick={onClose}
						disabled={submitting}
					>
						返回
					</Button>
					<Button variant="danger" onClick={handleConfirm} loading={submitting}>
						{submitting ? "正在刪除" : "刪除對應"}
					</Button>
				</>
			}
		>
			<div className="adm-audit-revoke-target">
				<span>
					店家 · <StoreReference id={storeId} href={null} />
				</span>
				<span>金流商 · {provider || "-"}</span>
				<span>外部帳戶 · {externalAccountId || "-"}</span>
			</div>

			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
