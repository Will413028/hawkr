"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import { ImageUploader } from "@/components/ui/ImageUploader";
import { actionErrorText } from "@/lib/connect/error-text";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { uploadImageFile } from "@/lib/media/upload";

export interface StagedPhoto {
	token: string;
	previewUrl: string;
}

export type PhotoUpload = (
	file: File,
	onProgress: (ratio: number) => void,
) => Promise<StagedPhoto>;

export const uploadPublicPhoto: PhotoUpload = async (file, onProgress) => {
	const asset = await uploadImageFile(file, onProgress);
	return { token: asset.stagedToken, previewUrl: asset.previewUrl };
};

interface Props {
	value: StagedPhoto[];
	onChange: (next: StagedPhoto[]) => void;
	max?: number;
	disabled?: boolean;
	label?: React.ReactNode;
	hint?: React.ReactNode;
	upload: PhotoUpload;

	itemErrors?: Record<string, string>;

	error?: string;

	onUploadingChange?: (uploading: boolean) => void;
}

export function AfterSalePhotoUploader({
	value,
	onChange,
	max = 3,
	disabled = false,
	label,
	hint,
	upload,
	itemErrors,
	error,
	onUploadingChange,
}: Props) {
	const defaults = useDefaultErrorText();
	const t = useTranslations("photoUploader");
	const [uploading, setUploading] = React.useState(false);
	const [progress, setProgress] = React.useState(0);
	const [uploadError, setUploadError] = React.useState<string | null>(null);

	const handlePick = async (file: File) => {
		if (value.length >= max) return;
		setUploading(true);
		onUploadingChange?.(true);
		setProgress(0);
		setUploadError(null);
		try {
			onChange([...value, await upload(file, setProgress)]);
		} catch (e) {
			setUploadError(actionErrorText(e, defaults));
		} finally {
			setUploading(false);
			onUploadingChange?.(false);
			setProgress(0);
		}
	};

	const removeAt = (idx: number) => {
		onChange(value.filter((_, i) => i !== idx));
	};

	const canAddMore = value.length < max && !disabled;

	return (
		<div className="flex flex-col gap-2">
			{label && (
				<span className="text-sm font-semibold text-foreground">{label}</span>
			)}
			<div className="flex flex-wrap gap-3">
				{value.map((photo, idx) => (
					<ImageUploader
						key={photo.token}
						variant="compact"
						size="md"
						value={photo.previewUrl}
						onPick={() => {}}
						onClear={() => removeAt(idx)}
						disabled={disabled}
						error={itemErrors?.[photo.token]}
						aria-label={t("alt", { index: idx + 1 })}
					/>
				))}
				{canAddMore && (
					<ImageUploader
						variant="compact"
						size="md"
						value={null}
						onPick={handlePick}
						uploading={uploading}
						progress={progress}
						accept="image/*"
						crop="photo"
						aria-label={t("add")}
					/>
				)}
			</div>
			<div className="flex items-center justify-between">
				<span className="text-xs text-foreground-soft">
					{hint ?? t("limit", { max })}
				</span>
				<span className="text-xs text-foreground-soft">
					{value.length} / {max}
				</span>
			</div>
			{uploadError && (
				<p className="text-xs text-danger-700 font-semibold" role="alert">
					{uploadError}
				</p>
			)}
			{error && (
				<p className="text-xs text-danger-700 font-semibold" role="alert">
					{error}
				</p>
			)}
		</div>
	);
}

export default AfterSalePhotoUploader;
