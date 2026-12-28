"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import {
	isResend,
	type RequestIdSlot,
	requestIdFor,
} from "@hawkr/api/connect/request-id";
import {
	type CreateMeasureRequestSchema,
	MeasureKind,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { useRef, useState } from "react";
import { GovernanceNoticeBanner } from "@/app/admin/merchants/[id]/GovernanceNotice";
import {
	MEASURE_CONFLICT_TEXT,
	measureKindLabel,
	STATEMENT_MAX_LENGTH,
	violationSeverityText,
} from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { Button, Dialog } from "@/components/UI";
import { actionErrorText } from "@/lib/connect-action";
import {
	COMMUNITY_ASSESSABLE_CATEGORIES,
	policyCategoryText,
} from "@/lib/policy-category";
import {
	type BuyerMeasureForm,
	type BuyerPeriodChoice,
	buildCreateBuyerMeasure,
	buyerKindOptions,
	buyerMeasureRequestKey,
	hasPeriod,
	validateBuyerMeasure,
} from "./buyer-measure";

interface Props {
	buyerId: string;
	caseId?: string;
	creatableKinds: readonly MeasureKind[];
	onClose: () => void;
	onConfirm: (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
	) => Promise<void>;
}

const EMPTY_FORM: BuyerMeasureForm = {
	kind: MeasureKind.UNSPECIFIED,
	category: PolicyCategory.UNSPECIFIED,
	severity: ViolationSeverity.UNSPECIFIED,
	period: "",
	endTime: "",
	statement: "",
};

export default function CreateBuyerMeasureDialog({
	buyerId,
	caseId,
	creatableKinds,
	onClose,
	onConfirm,
}: Props) {
	const requestIdRef = useRef<RequestIdSlot | null>(null);
	const [form, setForm] = useState<BuyerMeasureForm>(EMPTY_FORM);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);
	const edit = (patch: Partial<BuyerMeasureForm>) => {
		setForm((f) => ({ ...f, ...patch }));
		setError(null);
	};

	const submit = async () => {
		if (submitting) return;
		const key = buyerMeasureRequestKey(buyerId, caseId, form);
		const invalid = validateBuyerMeasure(
			form,
			creatableKinds,
			new Date(),
			isResend(requestIdRef.current, key),
		);
		if (invalid) {
			setError(invalid);
			return;
		}
		setError(null);
		setSubmitting(true);
		const slot = requestIdFor(requestIdRef.current, key, () =>
			crypto.randomUUID(),
		);
		requestIdRef.current = slot;
		try {
			await onConfirm(buildCreateBuyerMeasure(slot.id, buyerId, caseId, form));
		} catch (caught) {
			setError(
				actionErrorText(
					caught,
					"建立失敗，買家狀態沒有變動；請確認網路狀態後再試一次。",
					MEASURE_CONFLICT_TEXT,
				),
			);
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			title="建立處分"
			closeLabel="關閉"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button variant="danger" onClick={submit} disabled={submitting}>
						{submitting ? "建立中…" : "確認建立"}
					</Button>
				</>
			}
		>
			{caseId && (
				<p className="adm-operation-field-note">
					這個處分會記為案件 {caseId} 導出的處分。
				</p>
			)}
			<label className="form-label" htmlFor="create-buyer-measure-kind">
				種類 <span className="required">*</span>
			</label>
			<select
				id="create-buyer-measure-kind"
				className="form-select"
				value={form.kind}
				disabled={submitting}
				onChange={(e) =>
					edit({
						kind: Number(e.target.value) as MeasureKind,
						period: "",
						endTime: "",
					})
				}
			>
				<option value={MeasureKind.UNSPECIFIED}>請選擇</option>
				{buyerKindOptions(creatableKinds).map((kind) => (
					<option key={kind} value={kind}>
						{measureKindLabel(kind)}
					</option>
				))}
			</select>
			<label
				className="form-label"
				htmlFor="create-buyer-measure-category"
				style={{ marginTop: 16 }}
			>
				類別 <span className="required">*</span>
			</label>
			<select
				id="create-buyer-measure-category"
				className="form-select"
				value={form.category}
				disabled={submitting}
				onChange={(e) =>
					edit({ category: Number(e.target.value) as PolicyCategory })
				}
			>
				<option value={PolicyCategory.UNSPECIFIED}>請選擇</option>
				{COMMUNITY_ASSESSABLE_CATEGORIES.map((option) => (
					<option key={option} value={option}>
						{policyCategoryText(option)}
					</option>
				))}
			</select>
			<label
				className="form-label"
				htmlFor="create-buyer-measure-severity"
				style={{ marginTop: 16 }}
			>
				嚴重度 <span className="required">*</span>
			</label>
			<select
				id="create-buyer-measure-severity"
				className="form-select"
				value={form.severity}
				disabled={submitting}
				onChange={(e) =>
					edit({ severity: Number(e.target.value) as ViolationSeverity })
				}
			>
				<option value={ViolationSeverity.UNSPECIFIED}>請選擇</option>
				{VIOLATION_SEVERITY_OPTIONS.map((option) => (
					<option key={option} value={option}>
						{violationSeverityText(option)}
					</option>
				))}
			</select>
			{hasPeriod(form.kind) && (
				<>
					<label
						className="form-label"
						htmlFor="create-buyer-measure-period"
						style={{ marginTop: 16 }}
					>
						期限 <span className="required">*</span>
					</label>
					<select
						id="create-buyer-measure-period"
						className="form-select"
						value={form.period}
						disabled={submitting}
						onChange={(e) =>
							edit({
								period: e.target.value as BuyerPeriodChoice,
								endTime: "",
							})
						}
					>
						<option value="">請選擇</option>
						<option value="until">指定到期時間</option>
						<option value="lifted">直到解除</option>
					</select>
				</>
			)}
			{hasPeriod(form.kind) && form.period === "until" && (
				<>
					<label
						className="form-label"
						htmlFor="create-buyer-measure-end-time"
						style={{ marginTop: 16 }}
					>
						到期時間 <span className="required">*</span>
					</label>
					<input
						id="create-buyer-measure-end-time"
						type="datetime-local"
						className="form-control"
						value={form.endTime}
						disabled={submitting}
						onChange={(e) => edit({ endTime: e.target.value })}
					/>
				</>
			)}
			<label
				className="form-label"
				htmlFor="create-buyer-measure-statement"
				style={{ marginTop: 16 }}
			>
				給買家的理由 <span className="required">*</span>
			</label>
			<textarea
				id="create-buyer-measure-statement"
				className="form-textarea"
				rows={3}
				value={form.statement}
				disabled={submitting}
				onChange={(e) => edit({ statement: e.target.value })}
			/>
			<p className="adm-operation-field-note">
				買家看得到；最多 {STATEMENT_MAX_LENGTH} 字。
			</p>
			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
