"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";

import { useState } from "react";
import { MeasureActorName } from "@/components/reference/MeasureActor";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import { GovernanceNoticeBanner } from "./GovernanceNotice";
import { measureBasisText } from "./measure";
import { END_HINT_TEXT } from "./store-detail";

interface EndMeasureDialogProps {
	measure: Measure;
	onClose: () => void;

	onConfirm: () => Promise<void>;
}

export default function EndMeasureDialog({
	measure,
	onClose,
	onConfirm,
}: EndMeasureDialogProps) {
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);

	const submit = async () => {
		if (submitting) return;
		setError(null);
		setSubmitting(true);
		try {
			await onConfirm();
		} catch (caught) {
			setError(
				connectErrorText(
					caught,
					"結束措施失敗，賣家仍在停權中；請確認網路狀態後再試一次。",
				),
			);
			setSubmitting(false);
		}
	};

	const createdAt = measure.createTime
		? formatDateTimeShort(timestampDate(measure.createTime))
		: "-";

	return (
		<Dialog
			title="結束措施"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button variant="primary" onClick={submit} disabled={submitting}>
						{submitting ? "結束中…" : "確認結束"}
					</Button>
				</>
			}
		>
			<p className="form-label" style={{ marginBottom: 8 }}>
				當前措施
			</p>
			<div className="suspension-summary-box">
				<div>依據：{measureBasisText(measure)}</div>
				<div>給賣家的理由：{measure.statement || "-"}</div>
				<div>建立時間：{createdAt}</div>
				<div>
					<MeasureActorName actor={measure.creator} />
				</div>
			</div>
			<p className="suspension-lift-hint">{END_HINT_TEXT}</p>
			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
