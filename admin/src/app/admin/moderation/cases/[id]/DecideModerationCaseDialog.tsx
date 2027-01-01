"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import type { MeasureKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	type Case,
	CaseDecision,
	type DecideCaseRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { useState } from "react";
import { ViolatingImagesField } from "@/app/admin/governance/ViolatingImagesField";
import {
	CONTENT_CHANGED_TEXT,
	EMPTY_IMAGE_SELECTION,
} from "@/app/admin/governance/violating-images";
import { GovernanceNoticeBanner } from "@/app/admin/merchants/[id]/GovernanceNotice";
import {
	STATEMENT_MAX_LENGTH,
	violationSeverityText,
} from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { StoreReference } from "@/components/reference/Reference";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { policyCategoryText } from "@/lib/policy-category";
import { referenceText } from "@/lib/reference/text";
import { useReferences } from "@/lib/reference/use-references";
import {
	buildDecide,
	DECIDE_FAILED_TEXT,
	type DecideForm,
	decideActions,
	EMPTY_DECIDE_FORM,
	NOTE_MAX_LENGTH,
	needsPeriod,
	needsSubmission,
	type PeriodKind,
	type SubmissionChoice,
	selectableImages,
	validateDecide,
} from "../../case-decide";
import { CLOSE_WITH_OPEN_INQUIRY_TEXT } from "../../inquiry-actions";
import {
	caseActionText,
	caseDecisionText,
	categoriesFor,
	type DecideAction,
} from "../../moderation-text";

interface Props {
	kase: Case;
	creatableMeasureKinds: readonly MeasureKind[];
	recorded: boolean;
	submissions: readonly SubmissionChoice[];
	takedownActive: boolean;
	onClose: () => void;

	onConfirm: (
		request: MessageInitShape<typeof DecideCaseRequestSchema>,
	) => Promise<void>;
}

export default function DecideModerationCaseDialog({
	kase,
	creatableMeasureKinds,
	recorded,
	submissions,
	takedownActive,
	onClose,
	onConfirm,
}: Props) {
	const [form, setForm] = useState<DecideForm>(EMPTY_DECIDE_FORM);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);
	const edit = (patch: Partial<DecideForm>) => {
		setForm((f) => ({ ...f, ...patch }));
		setError(null);
	};
	const violation = form.decision === CaseDecision.VIOLATION;
	const actions: readonly DecideAction[] = [
		...decideActions(kase, creatableMeasureKinds),
		...(recorded ? (["record"] as const) : []),
	];
	const takedown = violation && form.action === "takedown";
	const acting = form.action !== "record";
	const context = { submissions, active: takedownActive };
	const reporterIds = (kind: "buyer" | "store") =>
		submissions.flatMap((s) =>
			s.reporter?.kind === kind ? [s.reporter.id] : [],
		);
	const buyerOf = useReferences("buyer", reporterIds("buyer"));
	const storeOf = useReferences("store", reporterIds("store"));
	const submissionText = (option: SubmissionChoice) => {
		const party = option.reporter;
		const name = party
			? referenceText(
					party.kind,
					(party.kind === "buyer" ? buyerOf : storeOf)(party.id),
				)
			: "";
		return `${option.reporterKind}${name}・${option.label}`;
	};
	const images = takedown ? selectableImages(form.submission, context) : [];

	const submit = async () => {
		if (submitting) return;
		const invalid = validateDecide(
			kase,
			creatableMeasureKinds,
			form,
			recorded,
			new Date(),
			context,
		);
		if (invalid) {
			setError(invalid);
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			await onConfirm(buildDecide(kase, form, context));
		} catch (caught) {
			const text = connectErrorText(caught, DECIDE_FAILED_TEXT);
			if (text === CONTENT_CHANGED_TEXT) {
				setForm((f) => ({ ...f, images: EMPTY_IMAGE_SELECTION }));
			}
			setError(text);
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			title="決定案件"
			closeLabel="關閉"
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button variant="primary" onClick={submit} disabled={submitting}>
						{submitting ? "送出中…" : "確認決定"}
					</Button>
				</>
			}
		>
			<p className="adm-operation-field-note">決定即結案，不能重開。</p>
			{kase.awaitingSeller && (
				<p className="adm-operation-field-note">
					{CLOSE_WITH_OPEN_INQUIRY_TEXT}
				</p>
			)}
			<label className="form-label" htmlFor="moderation-decision">
				決定 <span className="required">*</span>
			</label>
			<select
				id="moderation-decision"
				className="form-select"
				value={form.decision}
				disabled={submitting}
				onChange={(e) =>
					edit({
						...EMPTY_DECIDE_FORM,
						decision: Number(e.target.value) as CaseDecision,
						note: form.note,
					})
				}
			>
				<option value={CaseDecision.UNSPECIFIED}>請選擇</option>
				{[CaseDecision.VIOLATION, CaseDecision.NO_VIOLATION].map((option) => (
					<option key={option} value={option}>
						{caseDecisionText(option)}
					</option>
				))}
			</select>
			{violation && (
				<>
					<label
						className="form-label"
						htmlFor="moderation-action"
						style={{ marginTop: 16 }}
					>
						處置 <span className="required">*</span>
					</label>
					<select
						id="moderation-action"
						className="form-select"
						value={form.action}
						disabled={submitting}
						onChange={(e) =>
							edit({
								...EMPTY_DECIDE_FORM,
								decision: form.decision,
								action: e.target.value as DecideAction | "",
								reason: form.reason,
								note: form.note,
							})
						}
					>
						<option value="">請選擇</option>
						{actions.map((option) => (
							<option key={option} value={option}>
								{caseActionText(option)}
							</option>
						))}
					</select>
				</>
			)}
			{violation && actions.length === 0 && (
				<p className="adm-operation-field-note">
					店家案件沒有可直接選的措施；請先在本頁建立措施，再回來決定違規。
				</p>
			)}
			{violation && acting && actions.length > 0 && (
				<>
					<label
						className="form-label"
						htmlFor="moderation-category"
						style={{ marginTop: 16 }}
					>
						類別 <span className="required">*</span>
					</label>
					<select
						id="moderation-category"
						className="form-select"
						value={form.category}
						disabled={submitting || form.action === ""}
						onChange={(e) =>
							edit({ category: Number(e.target.value) as PolicyCategory })
						}
					>
						<option value={PolicyCategory.UNSPECIFIED}>請選擇</option>
						{categoriesFor(form.action, kase.target?.kind ?? 0).map(
							(option) => (
								<option key={option} value={option}>
									{policyCategoryText(option)}
								</option>
							),
						)}
					</select>
					{takedown && needsSubmission(kase, form.action, context) && (
						<>
							<label
								className="form-label"
								htmlFor="moderation-submission"
								style={{ marginTop: 16 }}
							>
								下架依據的送出 <span className="required">*</span>
							</label>
							<select
								id="moderation-submission"
								className="form-select"
								value={
									form.submission
										? `${form.submission.reportId}:${form.submission.seq}`
										: ""
								}
								disabled={submitting}
								onChange={(e) =>
									edit({
										submission:
											submissions.find((s) => s.key === e.target.value) ?? null,
										images: EMPTY_IMAGE_SELECTION,
									})
								}
							>
								<option value="">請選擇</option>
								{submissions.map((option) => (
									<option key={option.key} value={option.key}>
										{submissionText(option)}
									</option>
								))}
							</select>
						</>
					)}
					{images.length > 0 && (
						<ViolatingImagesField
							images={images}
							value={form.images}
							disabled={submitting}
							onChange={(value) => edit({ images: value })}
						/>
					)}
					{takedown && (
						<>
							<div className="form-label" style={{ marginTop: 16 }}>
								內容所屬的店家
							</div>
							<div id="moderation-store-id">
								<StoreReference id={kase.storeId} href={null} />
							</div>
							<p className="adm-operation-field-note">
								取自案件的內容快照；伺服器會向社群核對內容確實屬於這家店。
							</p>
						</>
					)}
					{form.action !== "" && (
						<>
							<label
								className="form-label"
								htmlFor="moderation-severity"
								style={{ marginTop: 16 }}
							>
								嚴重度 <span className="required">*</span>
							</label>
							<select
								id="moderation-severity"
								className="form-select"
								value={form.severity}
								disabled={submitting}
								onChange={(e) =>
									edit({
										severity: Number(e.target.value) as ViolationSeverity,
									})
								}
							>
								<option value={ViolationSeverity.UNSPECIFIED}>請選擇</option>
								{VIOLATION_SEVERITY_OPTIONS.map((option) => (
									<option key={option} value={option}>
										{violationSeverityText(option)}
									</option>
								))}
							</select>
						</>
					)}
					{needsPeriod(form.action) && (
						<>
							<label
								className="form-label"
								htmlFor="moderation-period"
								style={{ marginTop: 16 }}
							>
								期限 <span className="required">*</span>
							</label>
							<select
								id="moderation-period"
								className="form-select"
								value={form.period}
								disabled={submitting}
								onChange={(e) =>
									edit({ period: e.target.value as PeriodKind, endTime: "" })
								}
							>
								<option value="">請選擇</option>
								<option value="until">指定到期時間</option>
								<option value="lifted">直到解除</option>
							</select>
						</>
					)}
					{needsPeriod(form.action) && form.period === "until" && (
						<>
							<label
								className="form-label"
								htmlFor="moderation-end-time"
								style={{ marginTop: 16 }}
							>
								到期時間 <span className="required">*</span>
							</label>
							<input
								id="moderation-end-time"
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
						htmlFor="moderation-reason"
						style={{ marginTop: 16 }}
					>
						給作者的理由 <span className="required">*</span>
					</label>
					<textarea
						id="moderation-reason"
						className="form-textarea"
						rows={3}
						value={form.reason}
						disabled={submitting}
						onChange={(e) => edit({ reason: e.target.value })}
					/>
					<p className="adm-operation-field-note">
						作者看得到；最多 {STATEMENT_MAX_LENGTH} 字。
					</p>
				</>
			)}
			<label
				className="form-label"
				htmlFor="moderation-note"
				style={{ marginTop: 16 }}
			>
				給檢舉人的結果說明（選填）
			</label>
			<textarea
				id="moderation-note"
				className="form-textarea"
				rows={3}
				value={form.note}
				disabled={submitting}
				onChange={(e) => edit({ note: e.target.value })}
			/>
			<p className="adm-operation-field-note">
				檢舉人在結案後看得到；最多 {NOTE_MAX_LENGTH} 字。
			</p>
			<GovernanceNoticeBanner
				notice={error ? { tone: "error", text: error } : null}
			/>
		</Dialog>
	);
}
