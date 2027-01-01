"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import {
	type AuthorityOrder,
	AuthorityTargetNoticeKind,
	type RecordAuthorityTargetNoticeRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/authority_order_pb";

import { useState } from "react";
import { GovernanceNoticeBanner } from "@/app/admin/merchants/[id]/GovernanceNotice";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import {
	AUTHORITY_FAILED_TEXT,
	buildRecordNotice,
	EMPTY_NOTICE_FORM,
	type NoticeForm,
	TARGET_NOTICE_REQUIRED_TEXT,
} from "./authority-actions";
import { TargetName } from "./TargetNames";
import TargetNoticeFields from "./TargetNoticeFields";

const FOLLOW_UP_KINDS = [
	AuthorityTargetNoticeKind.NOTIFIED,
	AuthorityTargetNoticeKind.WITHHELD,
];

interface RecordTargetNoticeDialogProps {
	order: AuthorityOrder;

	position: number;
	onClose: () => void;

	onConfirm: (
		request: MessageInitShape<typeof RecordAuthorityTargetNoticeRequestSchema>,
	) => Promise<void>;
}

export default function RecordTargetNoticeDialog({
	order,
	position,
	onClose,
	onConfirm,
}: RecordTargetNoticeDialogProps) {
	const [form, setForm] = useState<NoticeForm>(EMPTY_NOTICE_FORM);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);
	const target = order.targets[position];

	const submit = async () => {
		if (submitting) return;
		if (form.kind === AuthorityTargetNoticeKind.UNSPECIFIED) {
			setError(TARGET_NOTICE_REQUIRED_TEXT);
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			await onConfirm(buildRecordNotice(order, position, form));
		} catch (caught) {
			setError(connectErrorText(caught, AUTHORITY_FAILED_TEXT));
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			title="記下告知"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button variant="primary" onClick={submit} disabled={submitting}>
						{submitting ? "送出中…" : "記下告知"}
					</Button>
				</>
			}
		>
			{target && (
				<p>
					<TargetName target={target} />
				</p>
			)}
			<TargetNoticeFields
				idPrefix="record-authority-notice"
				kinds={FOLLOW_UP_KINDS}
				value={form}
				disabled={submitting}
				onChange={(patch) => {
					setForm((f) => ({ ...f, ...patch }));
					setError(null);
				}}
			/>
			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
