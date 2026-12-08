"use client";

import { type FormEvent, useState } from "react";
import {
	GovernanceNoticeBanner,
	governanceErrorText,
} from "@/app/admin/merchants/[id]/GovernanceNotice";
import { Button, Dialog } from "@/components/UI";

export default function ProviderRevokeDialog({
	onClose,
	onSubmit,
}: {
	onClose: () => void;

	onSubmit: (reason: string) => Promise<void>;
}) {
	const [reason, setReason] = useState("");
	const [acknowledged, setAcknowledged] = useState(false);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (!reason.trim()) {
			setError("請填寫撤銷理由，這一欄會寫入發票稽核紀錄。");
			return;
		}
		if (!acknowledged) {
			setError("請先勾選確認，這一步是送出前的最後一道保護。");
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			await onSubmit(reason.trim());
		} catch (caught) {
			setError(
				governanceErrorText(
					caught,
					"撤銷失敗，這條連線沒有變動；請確認網路狀態後再送一次。",
				),
			);
		} finally {
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title="撤銷 AMEGO 連線"
			titleIcon="block"
			description="撤銷之後這組憑證永久作廢，無法恢復。這個賣家之後付款的訂單一律回到人工開立。"
			closeLabel="關閉撤銷 AMEGO 連線視窗"
			onClose={onClose}
			busy={submitting}
			form={{ onSubmit: handleSubmit }}
			footer={
				<>
					<Button
						variant="ghost"
						type="button"
						onClick={onClose}
						disabled={submitting}
					>
						取消
					</Button>
					<Button
						variant="danger"
						type="submit"
						loading={submitting}
						disabled={!acknowledged}
					>
						{submitting ? "撤銷中…" : "確認永久撤銷"}
					</Button>
				</>
			}
		>
			<p className="adm-operation-field-note">
				已經開立的發票不受影響，啟用切點也會保留——歷史訂單的開票方式維持原本的判定。
			</p>

			<div className="adm-operation-field adm-operation-field--wide">
				<label htmlFor="adm-provider-revoke-reason">撤銷理由</label>
				<textarea
					id="adm-provider-revoke-reason"
					maxLength={500}
					rows={3}
					required
					value={reason}
					onChange={(event) => {
						setReason(event.target.value);
						setError(null);
					}}
					disabled={submitting}
					placeholder="例：賣家已終止與 AMEGO 的合約，憑證不再有效"
				/>
				<span className="adm-operation-field-note">
					理由會寫入發票稽核紀錄（保存 5 年），請寫得讓之後查帳的人看得懂。
				</span>
			</div>

			<div className="adm-operation-field adm-operation-field--wide">
				<label
					className="invoice-confirm-check"
					htmlFor="adm-provider-revoke-ack"
				>
					<input
						id="adm-provider-revoke-ack"
						type="checkbox"
						checked={acknowledged}
						onChange={(event) => {
							setAcknowledged(event.target.checked);
							setError(null);
						}}
						disabled={submitting}
					/>
					<span>我了解撤銷不可逆，且這個賣家之後的訂單將回到人工開立。</span>
				</label>
			</div>

			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
