"use client";

import { useQuery } from "@connectrpc/connect-query";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import {
	adminModerationLiftReason,
	adminModerationLiftReasonHint,
} from "@hawkr/ui-text/keys";
import Link from "next/link";
import { useEffect, useRef } from "react";
import { Button } from "@/components/UI";
import { documentSrc } from "@/lib/document-src";
import { connectErrorText } from "@/lib/error-text";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { Thumbnail } from "./EvidenceImages";
import {
	LIFT_REASON_LEGEND,
	LIFT_REASON_OPTIONS,
	type LiftForm,
	MANUAL_SOURCES_TEXT,
	NO_SAMPLES_TEXT,
	SAME_IMAGE_CONFIRM_LABEL,
	SAMPLE_IMAGE_GONE_TEXT,
} from "./lift-correction";
import "@/styles/components/EvidenceImages.css";

export type LiftSubject =
	| { case: "measureId"; value: string }
	| { case: "matchReviewId"; value: string };

interface Props {
	subject: LiftSubject;
	value: LiftForm;
	disabled: boolean;
	failure: string | null;
	onChange: (value: LiftForm) => void;
}

const CHOICE = {
	display: "flex",
	gap: 8,
	alignItems: "center",
	minHeight: 44,
} as const;

function SameImageSamples({
	subject,
	value,
	disabled,
	failure,
	onChange,
}: Props) {
	const read = useQuery(
		ModerationAdminService.method.listSameImageSamples,
		{ subject },
		{ staleTime: 0, refetchOnMount: "always" },
	);
	const samples = read.data?.samples;
	const ids = samples?.map((sample) => sample.id);
	const key = ids?.join(",");
	const seen = value.seenSampleIds?.join(",");
	const seenFailure = useRef(failure);
	const refetch = read.refetch;

	useEffect(() => {
		if (failure && failure !== seenFailure.current) void refetch();
		seenFailure.current = failure;
	}, [failure, refetch]);

	useEffect(() => {
		if (key === undefined) return;
		if (key === "") {
			if (seen !== "") onChange({ ...value, seenSampleIds: [] });
		} else if (seen !== undefined && seen !== key) {
			onChange({ ...value, seenSampleIds: null });
		}
	}, [key, seen, value, onChange]);

	if (read.isError) {
		return (
			<div role="alert">
				<p>{connectErrorText(read.error, "樣本讀取失敗")}</p>
				<Button variant="outline" onClick={() => void refetch()}>
					重試
				</Button>
			</div>
		);
	}
	if (!samples || !ids) return <p role="status">載入樣本中...</p>;
	if (samples.length === 0) return <p>{NO_SAMPLES_TEXT}</p>;
	const manualSources = [
		...new Set(
			samples
				.filter((sample) => sample.sourceMeasureNeedsReview)
				.map((sample) => sample.sourceMeasureId),
		),
	];
	return (
		<>
			<ul className="evidence-images">
				{samples.map((sample, index) => {
					const src = documentSrc(sample.image?.viewUri ?? "");
					const label = `要停用的樣本 ${index + 1}`;
					return (
						<li key={sample.id}>
							{src ? (
								<Thumbnail src={src} label={label} />
							) : (
								<span>
									{label}：{SAMPLE_IMAGE_GONE_TEXT}
								</span>
							)}
							<p className="adm-operation-field-note">{sample.storeName}</p>
						</li>
					);
				})}
			</ul>
			{manualSources.length > 0 && (
				<div>
					<p>{MANUAL_SOURCES_TEXT}</p>
					<ul>
						{manualSources.map((id) => (
							<li key={id}>
								<Link href={`/admin/measures/${id}`} target="_blank">
									措施 {id}
								</Link>
							</li>
						))}
					</ul>
				</div>
			)}
			<label style={CHOICE}>
				<input
					type="checkbox"
					checked={seen === key}
					disabled={disabled}
					onChange={(e) =>
						onChange({ ...value, seenSampleIds: e.target.checked ? ids : null })
					}
				/>
				<span>{SAME_IMAGE_CONFIRM_LABEL}</span>
			</label>
		</>
	);
}

export function LiftCorrectionField(props: Props) {
	const { value, disabled, onChange } = props;
	return (
		<fieldset className="violating-images">
			<legend className="form-label">
				{LIFT_REASON_LEGEND} <span className="required">*</span>
			</legend>
			{LIFT_REASON_OPTIONS.map((reason) => (
				<div key={reason}>
					<label style={CHOICE}>
						<input
							type="radio"
							name="lift-reason"
							checked={value.reason === reason}
							disabled={disabled}
							onChange={() => onChange({ reason, seenSampleIds: null })}
						/>
						<span>{staffTextOrUnknown(adminModerationLiftReason(reason))}</span>
					</label>
					<p className="adm-operation-field-note">
						{staffTextOrUnknown(adminModerationLiftReasonHint(reason))}
					</p>
				</div>
			))}
			{value.reason === LIFT_REASON_OPTIONS[1] && (
				<SameImageSamples {...props} />
			)}
		</fieldset>
	);
}
