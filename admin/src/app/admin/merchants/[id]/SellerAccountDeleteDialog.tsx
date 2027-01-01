"use client";

import { DeleteAccountResponse_DeletionState } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { type FormEvent, useState } from "react";
import { AccountReference } from "@/components/reference/Reference";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { GovernanceNoticeBanner } from "./GovernanceNotice";
import {
	type AccountEmail,
	DELETE_ACCOUNT_WARNING_TEXT,
	deletionOutcome,
	REASON_MAX_LENGTH,
	validateReason,
} from "./store-detail";

interface SellerAccountDeleteDialogProps {
	storeName: string;

	accountEmail: AccountEmail;
	accountId: string;
	onClose: () => void;

	onConfirm: (reason: string) => Promise<DeleteAccountResponse_DeletionState>;

	onDone: (state: DeleteAccountResponse_DeletionState) => void;
}

export default function SellerAccountDeleteDialog({
	storeName,
	accountEmail,
	accountId,
	onClose,
	onConfirm,
	onDone,
}: SellerAccountDeleteDialogProps) {
	const [reason, setReason] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);
	const [outcome, setOutcome] = useState<{
		state: DeleteAccountResponse_DeletionState;
		title: string;
		text: string;
	} | null>(null);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (submitting) return;
		const invalid = validateReason(
			reason,
			"請填寫刪除理由，它會寫入帳號刪除紀錄。",
		);
		if (invalid) {
			setError(invalid);
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			const state = await onConfirm(reason.trim());
			const result = deletionOutcome(state);
			if (!result) {
				setError("伺服器沒有回報刪除的結果，請重新整理確認帳號的狀態。");
				setSubmitting(false);
				return;
			}
			setOutcome({ state, ...result });
			setSubmitting(false);
		} catch (caught) {
			setError(
				connectErrorText(
					caught,
					"刪除失敗，帳號沒有變動；請確認網路狀態後再試一次。",
				),
			);
			setSubmitting(false);
		}
	};

	const emailRow =
		accountEmail.state === "loading" ? (
			<span>登入信箱 · 讀取中…</span>
		) : accountEmail.state === "error" ? (
			<span>登入信箱 · 無法讀取</span>
		) : accountEmail.state === "notFound" ? (
			<span>登入信箱 · 找不到登入帳號</span>
		) : accountEmail.email ? (
			<span>登入信箱 · {accountEmail.email}</span>
		) : null;

	const target = (
		<div className="adm-audit-revoke-target">
			<span>刪除對象</span>
			<strong>{storeName}</strong>
			{emailRow}
			<span>
				帳號 · <AccountReference id={accountId} />
			</span>
		</div>
	);

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title={outcome ? outcome.title : "確定要刪除這個賣家帳號嗎？"}
			titleIcon="delete"
			description={outcome ? outcome.text : DELETE_ACCOUNT_WARNING_TEXT}
			closeLabel="關閉刪除賣家帳號視窗"
			hideClose={Boolean(outcome)}
			onClose={onClose}
			busy={submitting || Boolean(outcome)}
			ariaBusy={submitting}
			form={outcome ? undefined : { onSubmit: handleSubmit }}
			footer={
				outcome ? (
					<Button onClick={() => onDone(outcome.state)}>
						{outcome.state === DeleteAccountResponse_DeletionState.DELETED
							? "返回商家列表"
							: "完成"}
					</Button>
				) : (
					<>
						<Button
							variant="ghost"
							type="button"
							onClick={onClose}
							disabled={submitting}
						>
							返回
						</Button>
						<Button variant="danger" type="submit" loading={submitting}>
							{submitting ? "正在刪除" : "刪除賣家帳號"}
						</Button>
					</>
				)
			}
		>
			{target}
			{outcome ? (
				<GovernanceNoticeBanner
					notice={{
						tone: "success",
						text: "刪除理由已寫入帳號刪除紀錄，可在後端稽核資料中查得。",
					}}
				/>
			) : (
				<>
					<div className="adm-operation-field adm-operation-field--wide">
						<label htmlFor="adm-seller-delete-reason">刪除理由（必填）</label>
						<textarea
							id="adm-seller-delete-reason"
							value={reason}
							onChange={(event) => {
								setReason(event.target.value);
								setError(null);
							}}
							rows={3}
							placeholder="例如：賣家來信要求終止合作並刪除帳號"
							disabled={submitting}
						/>
						<span className="adm-operation-field-note">
							理由會寫入帳號刪除紀錄，最多 {REASON_MAX_LENGTH} 字。
						</span>
					</div>

					<GovernanceNoticeBanner
						notice={error ? { tone: "error", text: error } : null}
					/>
				</>
			)}
		</Dialog>
	);
}
