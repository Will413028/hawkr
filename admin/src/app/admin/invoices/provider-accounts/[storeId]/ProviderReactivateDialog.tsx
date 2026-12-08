"use client";

import { type FormEvent, useState } from "react";
import {
	GovernanceNoticeBanner,
	governanceErrorText,
} from "@/app/admin/merchants/[id]/GovernanceNotice";
import { Button, Dialog } from "@/components/UI";

export default function ProviderReactivateDialog({
	onClose,
	onSubmit,
}: {
	onClose: () => void;

	onSubmit: (reason: string) => Promise<void>;
}) {
	const [reason, setReason] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (!reason.trim()) {
			setError("請填寫恢復理由，這一欄會寫入發票稽核紀錄。");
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
					"恢復失敗，這條連線沒有變動；請確認網路狀態後再送一次。",
				),
			);
		} finally {
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			variant="operation"
			title="恢復 AMEGO 連線"
			titleIcon="play_circle"
			description="恢復後系統會重新驗證這組憑證，不會直接回到「已啟用」；驗證通過才會恢復自動開票。"
			closeLabel="關閉恢復 AMEGO 連線視窗"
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
					<Button variant="primary" type="submit" loading={submitting}>
						{submitting ? "恢復中…（最長 2 分鐘）" : "送出重新驗證"}
					</Button>
				</>
			}
		>
			<p className="adm-operation-field-note">
				停用期間被中止的開票作業不會自動重跑，請到「發票工作與異常佇列」逐筆安全重試。
			</p>

			<div className="adm-operation-field adm-operation-field--wide">
				<label htmlFor="adm-provider-reactivate-reason">恢復理由</label>
				<textarea
					id="adm-provider-reactivate-reason"
					maxLength={500}
					rows={3}
					required
					value={reason}
					onChange={(event) => {
						setReason(event.target.value);
						setError(null);
					}}
					disabled={submitting}
					placeholder="例：賣家已於 AMEGO 後台重新開通商戶，確認可恢復"
				/>
				<span className="adm-operation-field-note">
					理由會寫入發票稽核紀錄（保存 5 年）。
				</span>
			</div>

			{submitting ? (
				<p
					className="adm-operation-field-note"
					role="status"
					aria-live="polite"
				>
					恢復中…（最長 2 分鐘）系統正在向 AMEGO
					重新驗證這組憑證，請不要關閉這個視窗。
				</p>
			) : null}

			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
