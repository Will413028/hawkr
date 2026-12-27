"use client";

import { Code } from "@connectrpc/connect";
import { submitError } from "@hawkr/api/connect/submit";
import { goTrimmedRuneCount } from "@hawkr/api/text/server-text";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Select, Textarea } from "@/components/ui";
import AfterSalePhotoUploader, {
	type StagedPhoto,
	uploadPublicPhoto,
} from "@/features/after-sales/components/AfterSalePhotoUploader";
import {
	type CategoryOption,
	DESCRIPTION_MAX,
	EVIDENCE_MAX,
} from "./report-logic";

export function useEvidenceUploads(open: boolean) {
	const [photos, setPhotos] = React.useState<StagedPhoto[]>([]);
	const [uploading, setUploading] = React.useState(false);
	const generation = React.useRef(0);
	const uploadGeneration = React.useRef(0);

	React.useEffect(() => {
		generation.current += 1;
		if (open) setPhotos([]);
	}, [open]);

	return {
		photos,
		uploading,
		tokens: photos.map((p) => p.token),
		onChange: (next: StagedPhoto[]): boolean => {
			if (uploadGeneration.current !== generation.current) return false;
			setPhotos(next);
			return true;
		},
		onUploadingChange: (v: boolean) => {
			if (v) uploadGeneration.current = generation.current;
			setUploading(v);
		},
	};
}

export type EvidenceUploads = ReturnType<typeof useEvidenceUploads>;

export function EvidenceField({
	evidence,
	disabled,
	error,
	onChanged,
}: {
	evidence: EvidenceUploads;
	disabled: boolean;
	error?: string;
	onChanged?: () => void;
}) {
	const t = useTranslations("report");
	return (
		<>
			<AfterSalePhotoUploader
				upload={uploadPublicPhoto}
				value={evidence.photos}
				onChange={(next) => {
					if (evidence.onChange(next)) onChanged?.();
				}}
				max={EVIDENCE_MAX}
				disabled={disabled}
				label={t("evidence")}
				hint={t("evidenceHint", { max: EVIDENCE_MAX })}
				onUploadingChange={evidence.onUploadingChange}
				error={error}
			/>
			{evidence.uploading ? (
				<p className="m-0 text-xs text-hk-muted" role="status">
					{t("uploadingWait")}
				</p>
			) : null}
		</>
	);
}

export function CategoryField({
	options,
	value,
	onChange,
	disabled,
	error,
}: {
	options: CategoryOption[];
	value: string;
	onChange: (next: string) => void;
	disabled: boolean;
	error?: string;
}) {
	const t = useTranslations("report");
	return (
		<Select
			label={t("category")}
			size="lg"
			isRequired
			value={value}
			onChange={(e) => onChange(e.target.value)}
			disabled={disabled}
			isInvalid={error !== undefined}
			errorMessage={error}
		>
			<option value="">{t("categoryPlaceholder")}</option>
			{options.map((c) => (
				<option key={c.value} value={String(c.value)}>
					{c.label}
				</option>
			))}
		</Select>
	);
}

export function DescriptionField({
	value,
	onChange,
	placeholder,
	disabled,
	error,
}: {
	value: string;
	onChange: (next: string) => void;
	placeholder: string;
	disabled: boolean;
	error?: string;
}) {
	const t = useTranslations("report");
	const countId = React.useId();
	return (
		<div className="grid gap-1">
			<Textarea
				label={t("description")}
				variant="bordered"
				size="lg"
				isRequired
				value={value}
				onChange={(e) => onChange(e.target.value)}
				placeholder={placeholder}
				minRows={4}
				aria-describedby={countId}
				disabled={disabled}
				isInvalid={error !== undefined}
				errorMessage={error}
			/>
			<span
				id={countId}
				className="text-right text-xs text-hk-muted tabular-nums"
			>
				{goTrimmedRuneCount(value)}/{DESCRIPTION_MAX}
			</span>
		</div>
	);
}

export interface SubmitFailureView {
	fields: Record<string, string>;

	message: string;
}

export function submitFailureView(
	e: unknown,
	defaults: Parameters<typeof submitError>[1],
	renderedFields: ReadonlySet<string>,
): SubmitFailureView {
	const failure = submitError(e, defaults);
	if (failure.kind === "fields") {
		const unmatched = !Object.keys(failure.fields).some((k) =>
			renderedFields.has(k),
		);
		return {
			fields: failure.fields,
			message: unmatched
				? Object.values(failure.fields).join("；") ||
					failure.message ||
					defaults(Code.InvalidArgument)
				: (failure.message ?? ""),
		};
	}
	return {
		fields: {},
		message:
			failure.kind === "message" ? failure.message : defaults(Code.Internal),
	};
}
