"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import { Input, Select } from "@/components/ui/Input";
import { useErrorRefText } from "@/lib/i18n/ui-text";
import { GifPreflightError } from "@/lib/media/gif-crop-preflight";
import { inspectGifFile } from "@/lib/media/gif-edit";

type GifMetadata = Awaited<ReturnType<typeof inspectGifFile>>;
type GifOutputSize = "auto" | 360 | 540 | 720;
type GifFrameRate = 8 | 12 | "original";

export interface GifEditorOptions {
	maxOutput: number;
	autoFit?: boolean;
	maxFps?: number;
	startTimeMs?: number;
	endTimeMs?: number;
}

interface GifEditorInputs {
	file: File | undefined;
	maxOutput: GifOutputSize;
	maxFps: GifFrameRate;
	startSeconds: string;
	endSeconds: string;
}

interface GifInspection {
	file: File;
	loading: boolean;
	metadata: GifMetadata | null;
	error: string | null;
}

function defaultInputs(
	file: File | undefined,
	metadata: GifMetadata | null,
): GifEditorInputs {
	return {
		file,
		maxOutput: "auto",
		maxFps: 12,
		startSeconds: "0",
		endSeconds: String((metadata?.durationMs ?? 0) / 1000),
	};
}

export function useGifEditor(file: File | undefined, enabled: boolean) {
	const t = useTranslations("upload");
	const errorRefText = useErrorRefText();
	const [inspection, setInspection] = React.useState<GifInspection | null>(
		null,
	);
	const [inputs, setInputs] = React.useState<GifEditorInputs | null>(null);
	const activeInspection =
		enabled && inspection?.file === file ? inspection : null;
	const metadata = activeInspection?.metadata ?? null;
	const currentInputs =
		enabled && inputs && inputs.file === file
			? inputs
			: defaultInputs(file, metadata);

	React.useEffect(() => {
		setInputs(null);
		if (!enabled || !file) {
			setInspection(null);
			return;
		}
		const controller = new AbortController();
		setInspection({ file, loading: true, metadata: null, error: null });
		void inspectGifFile(file, controller.signal).then(
			(nextMetadata) => {
				if (controller.signal.aborted) return;
				setInspection({
					file,
					loading: false,
					metadata: nextMetadata,
					error: null,
				});
			},
			(error: unknown) => {
				if (controller.signal.aborted) return;
				setInspection({
					file,
					loading: false,
					metadata: null,
					error:
						error instanceof GifPreflightError
							? errorRefText(error)
							: t("gifUnreadable"),
				});
			},
		);
		return () => controller.abort();
	}, [file, enabled, t, errorRefText]);

	const updateInputs = React.useCallback(
		(update: Partial<Omit<GifEditorInputs, "file">>) => {
			if (!metadata) return;
			setInputs((previous) => ({
				...(previous && previous.file === file
					? previous
					: defaultInputs(file, metadata)),
				...update,
			}));
		},
		[file, metadata],
	);
	const reset = React.useCallback(() => {
		setInputs(metadata ? defaultInputs(file, metadata) : null);
	}, [file, metadata]);

	const { maxOutput, maxFps, startSeconds, endSeconds } = currentInputs;
	const start = Number(startSeconds);
	const end = Number(endSeconds);
	const startTimeMs = Math.round(start * 100) * 10;
	const endTimeMs = Math.round(end * 100) * 10;
	let rangeError: string | null = null;
	if (metadata && metadata.durationMs > 0) {
		if (
			startSeconds.trim() === "" ||
			endSeconds.trim() === "" ||
			!Number.isFinite(start) ||
			!Number.isFinite(end)
		) {
			rangeError = t("gifRangeRequired");
		} else if (
			start < 0 ||
			end <= start ||
			endTimeMs <= startTimeMs ||
			end > metadata.durationMs / 1000
		) {
			rangeError = t("gifRangeOrder");
		} else if (endTimeMs - startTimeMs < 20) {
			rangeError = t("gifRangeTooShort");
		}
	}

	const options: GifEditorOptions = {
		maxOutput: maxOutput === "auto" ? 540 : maxOutput,
		...(maxOutput === "auto" ? { autoFit: true } : {}),
		...(maxFps !== "original" ? { maxFps } : {}),
		...(metadata &&
		metadata.durationMs > 0 &&
		!rangeError &&
		(startTimeMs !== 0 || endTimeMs !== metadata.durationMs)
			? { startTimeMs, endTimeMs }
			: {}),
	};
	const error = activeInspection?.error ?? rangeError;

	return {
		ready: Boolean(enabled && file && metadata && !error),
		loading: Boolean(
			enabled && file && (!activeInspection || activeInspection.loading),
		),
		error,
		rangeError,
		metadata,
		sourceSizeBytes: file?.size ?? 0,
		options,
		key: JSON.stringify({ options, startSeconds, endSeconds }),
		reset,
		maxOutput,
		maxFps,
		startSeconds,
		endSeconds,
		setMaxOutput: (value: GifOutputSize) => updateInputs({ maxOutput: value }),
		setMaxFps: (value: GifFrameRate) => updateInputs({ maxFps: value }),
		setStartSeconds: (value: string) => updateInputs({ startSeconds: value }),
		setEndSeconds: (value: string) => updateInputs({ endSeconds: value }),
	};
}

interface GifEditControlsProps {
	editor: ReturnType<typeof useGifEditor>;
	disabled?: boolean;
	onChange?: () => void;
}

export default function GifEditControls({
	editor,
	disabled = false,
	onChange,
}: GifEditControlsProps) {
	const t = useTranslations("upload");
	const sectionId = React.useId();
	const errorId = `${sectionId}-error`;
	const controlsDisabled = disabled || editor.loading || !editor.metadata;
	const durationSeconds = (editor.metadata?.durationMs ?? 0) / 1000;
	const trimDisabled = controlsDisabled || durationSeconds === 0;
	const startFieldId = `${sectionId}-start`;
	const endFieldId = `${sectionId}-end`;
	const inspectionError =
		editor.error && editor.error !== editor.rangeError ? editor.error : null;
	const startDescribedBy =
		[
			inspectionError ? errorId : null,
			editor.rangeError ? `${endFieldId}-desc` : null,
		]
			.filter(Boolean)
			.join(" ") || undefined;

	return (
		<section aria-labelledby={sectionId} className="grid gap-3">
			<div className="grid gap-1">
				<h3
					id={sectionId}
					className="m-0 text-sm font-semibold text-foreground"
				>
					{t("editAnimation")}
				</h3>
				{editor.loading ? (
					<p role="status" className="m-0 text-xs text-foreground-soft">
						{t("gifReadingInfo")}
					</p>
				) : editor.metadata ? (
					<p className="m-0 text-xs text-foreground-soft tabular-nums">
						{t("gifSummary", {
							width: editor.metadata.width,
							height: editor.metadata.height,
							frames: editor.metadata.frameCount,
							seconds: durationSeconds.toFixed(2),
						})}{" "}
						· {(editor.sourceSizeBytes / (1024 * 1024)).toFixed(2)} MiB
					</p>
				) : null}
			</div>

			<div className="grid grid-cols-2 gap-3">
				<Select
					label={t("outputSize")}
					value={editor.maxOutput}
					disabled={controlsDisabled}
					onChange={(event) => {
						editor.setMaxOutput(
							event.target.value === "auto"
								? "auto"
								: (Number(event.target.value) as GifOutputSize),
						);
						onChange?.();
					}}
				>
					<option value="auto">{t("autoAdjust")}</option>
					<option value={720}>720 px</option>
					<option value={540}>540 px</option>
					<option value={360}>360 px</option>
				</Select>
				<Select
					label={t("smoothness")}
					value={editor.maxFps}
					disabled={controlsDisabled}
					onChange={(event) => {
						editor.setMaxFps(
							event.target.value === "original"
								? "original"
								: (Number(event.target.value) as 8 | 12),
						);
						onChange?.();
					}}
				>
					<option value="original">{t("keepOriginal")}</option>
					<option value={12}>12 fps</option>
					<option value={8}>8 fps</option>
				</Select>
			</div>

			<div className="grid grid-cols-2 gap-3">
				<Input
					id={startFieldId}
					label={t("startSeconds")}
					aria-describedby={startDescribedBy}
					type="number"
					inputMode="decimal"
					min={0}
					max={durationSeconds}
					step={0.01}
					value={editor.startSeconds}
					isInvalid={Boolean(editor.rangeError)}
					disabled={trimDisabled}
					onChange={(event) => {
						editor.setStartSeconds(event.target.value);
						onChange?.();
					}}
				/>
				<Input
					id={endFieldId}
					label={t("endSeconds")}
					aria-describedby={inspectionError ? errorId : undefined}
					errorMessage={editor.rangeError ?? undefined}
					type="number"
					inputMode="decimal"
					min={0}
					max={durationSeconds}
					step={0.01}
					value={editor.endSeconds}
					isInvalid={Boolean(editor.rangeError)}
					disabled={trimDisabled}
					onChange={(event) => {
						editor.setEndSeconds(event.target.value);
						onChange?.();
					}}
				/>
			</div>

			{inspectionError && (
				<p id={errorId} role="alert" className="m-0 text-xs text-danger">
					{inspectionError}
				</p>
			)}
			<p className="m-0 text-xs leading-relaxed text-foreground-soft">
				{t("gifAutoHelp")}
			</p>
		</section>
	);
}
