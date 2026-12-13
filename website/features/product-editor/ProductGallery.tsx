"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AiSparkleIcon from "@/components/shared/AiSparkleIcon";
import AppIcon from "@/components/shared/AppIcon";
import { ImageCropDialog } from "@/components/ui/ImageCropDialog";
import { ImageUploader } from "@/components/ui/ImageUploader";
import AiImageEnhanceDialog from "@/features/seller/components/AiImageEnhanceDialog";
import { actionErrorText } from "@/lib/connect/error-text";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import type { MediaUploadRepo } from "@/lib/media/upload";
import { type ImageDraft, nextKey } from "./model";

interface PendingUpload {
	id: string;
	name: string;
	previewBlob: string;
	progress: number;
	error?: string;
}

export type UploadImage = MediaUploadRepo["uploadImageFile"];

export function useSingleImageUpload(upload: UploadImage) {
	const defaults = useDefaultErrorText();
	const [progress, setProgress] = React.useState<number | null>(null);
	const [error, setError] = React.useState<string | null>(null);
	const pick = React.useCallback(
		async (file: File): Promise<ImageDraft | null> => {
			setError(null);
			setProgress(0);
			try {
				const asset = await upload(file, setProgress);
				return {
					key: nextKey("image"),
					previewUrl: asset.previewUrl,
					stagedToken: asset.stagedToken,
					alt: "",
				};
			} catch (e) {
				setError(actionErrorText(e, defaults));
				return null;
			} finally {
				setProgress(null);
			}
		},
		[upload, defaults],
	);
	return { pick, progress, error };
}

export default function ProductGallery({
	images,
	onChange,
	upload,
	max,
	disabled,
	aiEnhance,
	onBusyChange,
}: {
	images: ImageDraft[];
	onChange: (update: (prev: ImageDraft[]) => ImageDraft[]) => void;
	upload: UploadImage;
	max: number;
	disabled?: boolean;
	aiEnhance?: boolean;
	onBusyChange?: (id: string, busy: boolean) => void;
}) {
	const t = useTranslations("productEditor.gallery");
	const defaults = useDefaultErrorText();
	const [pending, setPending] = React.useState<PendingUpload[]>([]);
	const [globalError, setGlobalError] = React.useState<string | null>(null);
	const [aiSource, setAiSource] = React.useState<Blob | null>(null);
	const [aiOpen, setAiOpen] = React.useState(false);
	const [aiCropQueue, setAiCropQueue] = React.useState<File[]>([]);
	const aiInputRef = React.useRef<HTMLInputElement>(null);
	const remaining = Math.max(0, max - images.length - pending.length);
	const inFlight = pending.some((p) => !p.error);
	React.useEffect(() => {
		onBusyChange?.("gallery", inFlight);
		return () => onBusyChange?.("gallery", false);
	}, [inFlight, onBusyChange]);

	const startUpload = (file: File) => {
		if (remaining <= 0) {
			setGlobalError(t("limit", { max }));
			return;
		}
		setGlobalError(null);
		const id = nextKey("pending");
		const previewBlob = URL.createObjectURL(file);
		setPending((prev) => [
			...prev,
			{ id, name: file.name, previewBlob, progress: 0 },
		]);
		void upload(file, (ratio) => {
			setPending((prev) =>
				prev.map((p) => (p.id === id ? { ...p, progress: ratio } : p)),
			);
		})
			.then((asset) => {
				URL.revokeObjectURL(previewBlob);
				setPending((prev) => prev.filter((p) => p.id !== id));
				onChange((prev) =>
					[
						...prev,
						{
							key: nextKey("image"),
							previewUrl: asset.previewUrl,
							stagedToken: asset.stagedToken,
							alt: "",
						},
					].slice(0, max),
				);
			})
			.catch((e: unknown) => {
				const message = actionErrorText(e, defaults);
				setPending((prev) =>
					prev.map((p) => (p.id === id ? { ...p, error: message } : p)),
				);
			});
	};

	const handleAiPick = (e: React.ChangeEvent<HTMLInputElement>) => {
		const file = e.target.files?.[0];
		e.target.value = "";
		if (!file) return;
		setAiSource(file);
		setAiOpen(true);
	};

	const handleAiApply = (enhanced: Blob) => {
		const file = new File([enhanced], `ai-${Date.now()}.jpg`, {
			type: enhanced.type || "image/jpeg",
		});
		setAiCropQueue([file]);
	};

	const dismissPending = (id: string) => {
		setPending((prev) => {
			const target = prev.find((p) => p.id === id);
			if (target) URL.revokeObjectURL(target.previewBlob);
			return prev.filter((p) => p.id !== id);
		});
	};

	const move = (from: number, to: number) => {
		onChange((prev) => {
			if (to < 0 || to >= prev.length || from === to) return prev;
			const next = prev.slice();
			const [item] = next.splice(from, 1);
			if (item) next.splice(to, 0, item);
			return next;
		});
	};

	return (
		<div className="img-uploader">
			<ImageUploader
				variant="card"
				size="md"
				accept="image/*"
				multiple
				crop="product"
				value=""
				disabled={disabled || remaining === 0}
				onPick={startUpload}
				hint={remaining === 0 ? t("limit", { max }) : t("hint", { max })}
				fullWidth
			/>
			{aiEnhance && (
				<>
					<div className="mt-2">
						<button
							type="button"
							className="inline-flex items-center gap-1.5 h-9 px-3.5 rounded-full border border-hkui-primary-200 text-sm font-bold text-hkui-primary transition-colors hover:bg-hkui-primary/8 disabled:opacity-50 dark:border-[#f1cd70]/38 dark:bg-[#f1cd70]/10 dark:text-[#f5e9c3] dark:hover:bg-[#f1cd70]/16"
							onClick={() => aiInputRef.current?.click()}
							disabled={disabled || remaining === 0}
						>
							<AiSparkleIcon size={16} />
							{t("aiEnhance")}
						</button>
						<input
							ref={aiInputRef}
							type="file"
							accept="image/*"
							className="hidden"
							onChange={handleAiPick}
						/>
					</div>
					<AiImageEnhanceDialog
						open={aiOpen}
						category="product"
						source={aiSource}
						onApply={handleAiApply}
						onClose={() => {
							setAiOpen(false);
							setAiSource(null);
						}}
					/>
					<ImageCropDialog
						files={aiCropQueue}
						crop="product"
						onCropped={(file) => startUpload(file)}
						onClose={() => setAiCropQueue([])}
					/>
				</>
			)}
			{globalError && (
				<p className="img-uploader__error" role="alert">
					{globalError}
				</p>
			)}
			{(images.length > 0 || pending.length > 0) && (
				<ol className="img-uploader__grid">
					{images.map((img, i) => (
						<li
							key={img.key}
							className={`img-uploader__thumb${i === 0 ? " is-main" : ""}`}
						>
							<img
								src={img.previewUrl}
								alt={t("imageAlt", { n: i + 1 })}
								loading="lazy"
							/>
							<div className="img-uploader__thumb-overlay">
								{i === 0 ? (
									<span className="img-uploader__badge">{t("main")}</span>
								) : (
									<button
										type="button"
										className="img-uploader__btn"
										disabled={disabled}
										onClick={() => move(i, 0)}
									>
										{t("makeMain")}
									</button>
								)}
								<div className="img-uploader__actions">
									<button
										type="button"
										className="img-uploader__icon-btn"
										onClick={() => move(i, i - 1)}
										disabled={disabled || i === 0}
										aria-label={t("earlier")}
									>
										<AppIcon name="chevron-left" size={16} />
									</button>
									<button
										type="button"
										className="img-uploader__icon-btn"
										onClick={() => move(i, i + 1)}
										disabled={disabled || i === images.length - 1}
										aria-label={t("later")}
									>
										<AppIcon name="chevron-right" size={16} />
									</button>
									<button
										type="button"
										className="img-uploader__icon-btn img-uploader__icon-btn--danger"
										disabled={disabled}
										onClick={() =>
											onChange((prev) => prev.filter((x) => x.key !== img.key))
										}
										aria-label={t("remove")}
									>
										<AppIcon name="delete" size={16} />
									</button>
								</div>
							</div>
						</li>
					))}
					{pending.map((p) => (
						<li
							key={p.id}
							className={`img-uploader__thumb img-uploader__thumb--pending${p.error ? " has-error" : ""}`}
						>
							<img src={p.previewBlob} alt={p.name} />
							<div className="img-uploader__pending-overlay">
								{p.error ? (
									<>
										<small>{p.error}</small>
										<button
											type="button"
											className="img-uploader__btn"
											onClick={() => dismissPending(p.id)}
										>
											{t("dismiss")}
										</button>
									</>
								) : (
									<>
										<div
											className="img-uploader__progress"
											role="progressbar"
											aria-label={t("progress")}
											aria-valuenow={Math.round(p.progress * 100)}
											aria-valuemin={0}
											aria-valuemax={100}
										>
											<div
												className="img-uploader__progress-bar"
												style={{ width: `${Math.round(p.progress * 100)}%` }}
											/>
										</div>
										<small>{Math.round(p.progress * 100)}%</small>
									</>
								)}
							</div>
						</li>
					))}
				</ol>
			)}
		</div>
	);
}
