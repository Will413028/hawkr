"use client";

import type { Session } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { type FormEvent, useState } from "react";
import { StoreReference } from "@/components/reference/Reference";
import { Button, Dialog } from "@/components/UI";
import { errorMessage } from "@/lib/error-text";
import { useDelegationClient } from "../client";
import { buildRevokeSessionRequest } from "../requests";

interface SessionRevokeDialogProps {
	session: Session;
	onClose: () => void;
	onRevoked: () => void;
}

export default function SessionRevokeDialog({
	session,
	onClose,
	onRevoked,
}: SessionRevokeDialogProps) {
	const client = useDelegationClient();
	const [reason, setReason] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		const trimmed = reason.trim();
		if (trimmed.length === 0) {
			setError("請填寫撤銷理由，它會寫入治理紀錄。");
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			await client.revokeSession(
				buildRevokeSessionRequest(session.id, trimmed),
			);
			onRevoked();
		} catch (caught) {
			setError(errorMessage(caught));
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			variant="operation"
			size="revoke"
			title="撤銷這個代行工作階段？"
			titleIcon="gpp_bad"
			description="撤銷即時生效：工作區的下一次操作與查詢都會被拒絕。已結束的工作階段仍可撤銷，用來留下治理痕跡。"
			closeLabel="關閉撤銷視窗"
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
						返回
					</Button>
					<Button type="submit" loading={submitting}>
						{submitting ? "正在撤銷" : "撤銷工作階段"}
					</Button>
				</>
			}
		>
			<div className="adm-audit-revoke-target">
				<span>工作階段</span>
				<strong>{session.displayCode}</strong>
				<span>
					<StoreReference
						id={session.target?.storeId}
						name={session.target?.storeName}
						href={null}
					/>
				</span>
				<span>操作者 · {session.actor?.displayName}</span>
			</div>
			<div className="adm-operation-field adm-operation-field--wide">
				<label htmlFor="adm-revoke-reason">撤銷理由（必填）</label>
				<textarea
					id="adm-revoke-reason"
					value={reason}
					onChange={(event) => {
						setReason(event.target.value);
						setError(null);
					}}
					maxLength={200}
					rows={3}
					placeholder="例如：操作者回報誤選店家，立即中止"
					required
				/>
				<span className="adm-operation-field-note">
					理由會寫入治理紀錄，最多 200 字。
				</span>
			</div>
			{error && (
				<div className="adm-operation-error" role="alert">
					<MaterialSymbol name="error" />
					<div>{error}</div>
				</div>
			)}
		</Dialog>
	);
}
