"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import type {
	LiftCorrectionSchema,
	MatchReview,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { useState } from "react";
import { LiftCorrectionField } from "@/app/admin/governance/LiftCorrectionField";
import {
	EMPTY_LIFT_FORM,
	liftCorrection,
	liftFormReady,
} from "@/app/admin/governance/lift-correction";
import { ViolatingImagesField } from "@/app/admin/governance/ViolatingImagesField";
import {
	CONTENT_CHANGED_TEXT,
	EMPTY_IMAGE_SELECTION,
	evidenceViolatingImages,
	hasImageChoice,
	IMAGE_CHOICE_REQUIRED_TEXT,
} from "@/app/admin/governance/violating-images";
import { violationSeverityText } from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { policyCategoryText } from "@/lib/policy-category";
import { GovernanceNoticeBanner } from "../../merchants/[id]/GovernanceNotice";
import {
	type ConfirmForm,
	confirmCategoryOptions,
	EMPTY_CONFIRM_FORM,
	validateConfirm,
} from "../match-review";

interface ResolveMatchReviewDialogProps {
	mode: "release" | "confirm";
	review: MatchReview;
	onClose: () => void;
	onRelease: (
		note: string,
		correction: MessageInitShape<typeof LiftCorrectionSchema>,
	) => Promise<void>;
	onConfirm: (form: ConfirmForm) => Promise<void>;
}

export default function ResolveMatchReviewDialog({
	mode,
	review,
	onClose,
	onRelease,
	onConfirm,
}: ResolveMatchReviewDialogProps) {
	const [form, setForm] = useState<ConfirmForm>(EMPTY_CONFIRM_FORM);
	const [lift, setLift] = useState(EMPTY_LIFT_FORM);
	const [error, setError] = useState<string | null>(null);
	const [submitting, setSubmitting] = useState(false);
	const confirming = mode === "confirm";
	const problem = confirming ? validateConfirm(review, form) : null;
	const images = confirming
		? evidenceViolatingImages(review.contentSnapshot?.images ?? [])
		: [];
	const fallback = "判定失敗，待審沒有變動；請確認網路狀態後再試一次。";

	const update = (patch: Partial<ConfirmForm>) => {
		setForm((prev) => ({ ...prev, ...patch }));
		setError(null);
	};

	const submit = async () => {
		if (submitting || problem || (!confirming && !liftFormReady(lift))) return;
		if (images.length > 0 && !hasImageChoice(form.images)) {
			setError(IMAGE_CHOICE_REQUIRED_TEXT);
			return;
		}
		setError(null);
		setSubmitting(true);
		try {
			if (confirming) await onConfirm(form);
			else await onRelease(form.note, liftCorrection(lift));
		} catch (caught) {
			const text = connectErrorText(caught, fallback);
			if (text === CONTENT_CHANGED_TEXT) {
				setForm((prev) => ({ ...prev, images: EMPTY_IMAGE_SELECTION }));
			}
			setError(text);
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			title={confirming ? "確認重刊" : "放行"}
			onClose={onClose}
			busy={submitting}
			footer={
				<>
					<Button variant="outline" onClick={onClose} disabled={submitting}>
						取消
					</Button>
					<Button
						variant={confirming ? "danger" : "primary"}
						onClick={submit}
						disabled={
							submitting ||
							problem !== null ||
							(!confirming && !liftFormReady(lift))
						}
					>
						{submitting ? "送出中…" : confirming ? "確認重刊" : "確認放行"}
					</Button>
				</>
			}
		>
			<p>
				{confirming
					? "確認是重刊：內容會下架（已自動下架的保留）並記下認定。類別與嚴重度留空時沿用原認定。"
					: "確認不是重刊：已自動下架的會撤銷，內容不再因這筆待審而不能公開。"}
			</p>
			{!confirming && (
				<LiftCorrectionField
					subject={{ case: "matchReviewId", value: review.id }}
					value={lift}
					disabled={submitting}
					failure={error}
					onChange={(value) => {
						setLift(value);
						if (value.reason !== lift.reason) setError(null);
					}}
				/>
			)}
			{confirming && (
				<>
					<label className="form-label" htmlFor="match-review-category">
						違規類別
					</label>
					<select
						id="match-review-category"
						className="form-select"
						value={form.category}
						disabled={submitting}
						onChange={(e) =>
							update({ category: Number(e.target.value) as PolicyCategory })
						}
					>
						<option value={0}>沿用原認定</option>
						{confirmCategoryOptions(review).map((category) => (
							<option key={category} value={category}>
								{policyCategoryText(category)}
							</option>
						))}
					</select>
					<label className="form-label" htmlFor="match-review-severity">
						嚴重度
					</label>
					<select
						id="match-review-severity"
						className="form-select"
						value={form.severity}
						disabled={submitting}
						onChange={(e) =>
							update({ severity: Number(e.target.value) as ViolationSeverity })
						}
					>
						<option value={0}>沿用原認定</option>
						{VIOLATION_SEVERITY_OPTIONS.map((severity) => (
							<option key={severity} value={severity}>
								{violationSeverityText(severity)}
							</option>
						))}
					</select>
					{images.length > 0 && (
						<ViolatingImagesField
							images={images}
							value={form.images}
							disabled={submitting}
							onChange={(value) => update({ images: value })}
						/>
					)}
					<label className="form-label" htmlFor="match-review-statement">
						給賣家的理由
					</label>
					<textarea
						id="match-review-statement"
						className="form-textarea"
						maxLength={2000}
						value={form.statement}
						disabled={submitting}
						onChange={(e) => update({ statement: e.target.value })}
					/>
				</>
			)}
			<label className="form-label" htmlFor="match-review-note">
				內部註記
			</label>
			<textarea
				id="match-review-note"
				className="form-textarea"
				maxLength={2000}
				value={form.note}
				disabled={submitting}
				onChange={(e) => update({ note: e.target.value })}
			/>
			<GovernanceNoticeBanner
				notice={
					error || problem
						? { tone: "error", text: error ?? problem ?? "" }
						: null
				}
			/>
		</Dialog>
	);
}
