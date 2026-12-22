"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import { ImageUploader } from "@/components/ui/ImageUploader";
import { uploadImageFile } from "@/lib/media/upload";
import { type AttachedImage, MAX_REFERENCE_IMAGES } from "./reference-images";

export type ReferenceImageUpload = typeof uploadImageFile;

interface Props {
	value: AttachedImage[];
	onChange: (next: AttachedImage[]) => void;
	disabled?: boolean;
	upload?: ReferenceImageUpload;
	onUploadingChange?: (uploading: boolean) => void;
}

export default function ReferenceImagesField({
	value,
	onChange,
	disabled = false,
	upload = uploadImageFile,
	onUploadingChange,
}: Props) {
	const t = useTranslations("procurementAssistant");
	const [uploading, setUploading] = React.useState<number | null>(null);
	const [progress, setProgress] = React.useState(0);
	const [error, setError] = React.useState<string | null>(null);
	const locked = disabled || uploading !== null;

	const pick = async (index: number, file: File) => {
		if (locked || index >= MAX_REFERENCE_IMAGES) return;
		setUploading(index);
		onUploadingChange?.(true);
		setProgress(0);
		setError(null);
		try {
			const asset = await upload(file, setProgress);
			const next = [...value];
			next[index] = {
				key: asset.stagedToken,
				stagedToken: asset.stagedToken,
				url: asset.previewUrl,
			};
			onChange(next);
		} catch (cause) {
			setError(
				cause instanceof Error
					? cause.message
					: t("referenceImageUploadFailed"),
			);
		} finally {
			setUploading(null);
			onUploadingChange?.(false);
		}
	};

	const slots =
		value.length < MAX_REFERENCE_IMAGES ? [...value, null] : [...value];

	return (
		<fieldset className="flex flex-col gap-2 border-0 p-0">
			<legend className="text-sm font-semibold text-foreground">
				{t("referenceImagesLabel")}
			</legend>
			<span className="text-xs text-foreground-soft">
				{t("referenceImagesHint")}
			</span>
			<div className="flex flex-wrap gap-3">
				{slots.map((image, index) =>
					image && !image.url ? (
						<span key={image.key} className="text-xs text-foreground-soft">
							{t("referenceImageRemoved")}
						</span>
					) : (
						<ImageUploader
							key={image?.key ?? "add"}
							variant="compact"
							size="md"
							value={image?.url ?? null}
							onPick={(file) => void pick(index, file)}
							onClear={() => onChange(value.filter((_, i) => i !== index))}
							uploading={uploading === index}
							progress={progress}
							disabled={locked}
							accept="image/*"
							aria-label={
								image
									? t("referenceImageAlt", { index: index + 1 })
									: t("referenceImageAdd")
							}
						/>
					),
				)}
			</div>
			{error ? (
				<p className="text-xs text-danger-700 font-semibold" role="alert">
					{error}
				</p>
			) : null}
		</fieldset>
	);
}
