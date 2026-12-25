"use client";

import {
	ColorSwatch,
	ColorSwatchPicker,
	parseColor,
	Slider,
	ToggleButton,
	ToggleButtonGroup,
} from "@heroui/react";
import { useTranslations } from "next-intl";
import * as React from "react";
import type { Area, Point, Size } from "react-easy-crop";
import Cropper from "react-easy-crop";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import GifEditControls, { useGifEditor } from "@/components/ui/GifEditControls";
import { Input } from "@/components/ui/Input";
import { CodedError } from "@/lib/errors/coded";
import { useErrorRefText } from "@/lib/i18n/ui-text";
import {
	type AlphaAnalysis,
	AVATAR_BACKGROUND_PRESETS,
	AVATAR_DEFAULT_BACKGROUND,
	AVATAR_LOGO_DEFAULT_TRANSFORM,
	AVATAR_LOGO_MIN_SCALE,
	AVATAR_OUTPUT,
	type AvatarBackground,
	type AvatarFitMode,
	type AvatarLogoTransform,
	analyzeImageAlpha,
	calculateAvatarLogoMaxScale,
	constrainAvatarLogoTransform,
	createAvatarFile,
	drawAvatarImage,
	shouldUseAvatarLogoFit,
} from "@/lib/media/avatar-logo";
import {
	type CropAreaPixels,
	calculateContainedOutputSize,
	calculateCropContainRect,
	cropImageFile,
	loadImageElement,
} from "@/lib/media/crop";
import { isGifUploadFile } from "@/lib/media/gif";
import {
	calculateProductImageContainZoom,
	calculateProductImageOutputSize,
	createProductImageFile,
	drawProductImage,
	PRODUCT_IMAGE_ASPECT,
	PRODUCT_IMAGE_BACKGROUND,
	PRODUCT_IMAGE_DEFAULT_TRANSFORM,
	PRODUCT_IMAGE_MAX_SCALE,
	PRODUCT_IMAGE_MIN_SCALE,
	type ProductImageTransform,
	productImageTransformWillCrop,
} from "@/lib/media/product-image";
import {
	calculateCoverCrop,
	createSellerCoverFile,
	drawSellerCover,
	SELLER_COVER_ASPECT,
	SELLER_COVER_BACKGROUND_PRESETS,
	SELLER_COVER_DEFAULT_BACKGROUND,
	SELLER_COVER_OUTPUT,
	type SellerCoverFillMode,
	shouldContainSellerCover,
} from "@/lib/media/seller-cover";
import { cn } from "@/lib/utils/cn";
import type messages from "@/messages/zh-TW.json";

type UploadKey = keyof (typeof messages)["upload"];

export interface CropSurfacePreview {
	label: UploadKey;

	aspect: number;

	fit?: "cover" | "contain";

	size?: number;
	circle?: boolean;
}

export interface CropAspectOption {
	label: UploadKey;

	aspect: number;
}

export const POST_FEED_ASPECT = 4 / 3;

export const POST_ASPECT_OPTIONS: ReadonlyArray<CropAspectOption> = [
	{ label: "aspectPortrait", aspect: 4 / 5 },
	{ label: "aspectSquare", aspect: 1 },
	{ label: "aspectLandscape", aspect: POST_FEED_ASPECT },
	{ label: "aspectWide", aspect: 1.91 },
];

export const POST_MIN_ASPECT = 4 / 5;
export const POST_MAX_ASPECT = 1.91;
type PostAspectMode = "original" | "preset" | "custom";

export function parseCustomAspectInput(
	widthInput: string,
	heightInput: string,
): number | null {
	if (widthInput.trim() === "" || heightInput.trim() === "") return null;
	const width = Number(widthInput);
	const height = Number(heightInput);
	if (
		!Number.isFinite(width) ||
		!Number.isFinite(height) ||
		width <= 0 ||
		height <= 0
	) {
		return null;
	}
	const aspect = width / height;
	if (aspect < POST_MIN_ASPECT || aspect > POST_MAX_ASPECT) return null;
	return aspect;
}

export function closestAspectOption(
	options: ReadonlyArray<CropAspectOption>,
	naturalAspect: number,
): CropAspectOption | null {
	if (!Number.isFinite(naturalAspect) || naturalAspect <= 0) return null;
	let best: CropAspectOption | null = null;
	let bestDistance = Number.POSITIVE_INFINITY;
	for (const option of options) {
		if (!Number.isFinite(option.aspect) || option.aspect <= 0) continue;
		const distance = Math.abs(Math.log(naturalAspect / option.aspect));
		if (distance < bestDistance) {
			bestDistance = distance;
			best = option;
		}
	}
	return best;
}

export interface CropConfig {
	aspect: number | "original";

	aspectOptions?: ReadonlyArray<CropAspectOption>;
	shape?: "rect" | "circle";

	surfaces?: CropSurfacePreview[];

	allowSkip?: boolean;

	sellerCoverEditor?: boolean;

	productEditor?: boolean;

	avatarEditor?: boolean;

	postEditor?: boolean;

	maxOutput?: number;
	title?: UploadKey;
	description?: UploadKey;
	confirmLabel?: UploadKey;
}

export type CropPreset =
	| "product"
	| "post"
	| "avatar"
	| "sellerCover"
	| "review"
	| "photo";

export const CROP_PRESETS: Record<CropPreset, CropConfig> = {
	product: {
		aspect: PRODUCT_IMAGE_ASPECT,
		productEditor: true,
		title: "productTitle",
		description: "productDescription",
		confirmLabel: "confirmUpload",
		maxOutput: 1600,
		surfaces: [
			{ label: "surfaceProductDetail", aspect: 4 / 3, size: 84 },
			{ label: "surfaceMarketCard", aspect: 4 / 3, size: 84 },
			{ label: "surfaceCartThumb", aspect: 4 / 3, size: 48 },
		],
	},
	post: {
		aspect: POST_FEED_ASPECT,
		aspectOptions: POST_ASPECT_OPTIONS,
		postEditor: true,
		title: "postTitle",
		confirmLabel: "done",
		maxOutput: 1600,
		surfaces: [
			{
				label: "surfaceFeedCard",
				aspect: POST_FEED_ASPECT,
				fit: "contain",
				size: 96,
			},
			{ label: "surfaceShareThumb", aspect: 1, size: 64 },
		],
	},
	avatar: {
		aspect: 1,
		shape: "circle",
		avatarEditor: true,
		title: "avatarTitle",
		description: "avatarDescription",
		maxOutput: 640,
		surfaces: [
			{ label: "surfaceProfile", aspect: 1, size: 84, circle: true },
			{ label: "surfaceComment", aspect: 1, size: 44, circle: true },
			{ label: "surfaceNav", aspect: 1, size: 30, circle: true },
		],
	},
	sellerCover: {
		aspect: SELLER_COVER_ASPECT,
		sellerCoverEditor: true,
		title: "coverTitle",
		description: "coverDescription",
		confirmLabel: "confirmUpload",
		maxOutput: 1600,
		surfaces: [
			{
				label: "surfaceStoreDesktop",
				aspect: SELLER_COVER_ASPECT,
				fit: "cover",
				size: 62,
			},
			{
				label: "surfaceStoreMobile",
				aspect: SELLER_COVER_ASPECT,
				fit: "cover",
				size: 86,
			},
		],
	},
	review: {
		aspect: 1,
		title: "reviewTitle",
		allowSkip: true,
		maxOutput: 1600,
		surfaces: [{ label: "surfaceReviewPhoto", aspect: 1, size: 72 }],
	},
	photo: {
		aspect: "original",
		title: "photoTitle",
		allowSkip: true,
		maxOutput: 2048,
	},
};

export function resolveCropConfig(crop: CropPreset | CropConfig): CropConfig {
	return typeof crop === "string" ? CROP_PRESETS[crop] : crop;
}

const TRANSPARENCY_GRID_STYLE: React.CSSProperties = {
	backgroundColor: "var(--page-crop-grid-bg)",
	backgroundImage:
		"linear-gradient(45deg, var(--page-crop-grid-tile) 25%, transparent 25%), linear-gradient(-45deg, var(--page-crop-grid-tile) 25%, transparent 25%), linear-gradient(45deg, transparent 75%, var(--page-crop-grid-tile) 75%), linear-gradient(-45deg, transparent 75%, var(--page-crop-grid-tile) 75%)",
	backgroundPosition: "0 0, 0 8px, 8px -8px, -8px 0",
	backgroundSize: "16px 16px",
};

const AVATAR_FIT_TOGGLE_CLASS =
	"z-10 rounded-[18px]! border border-transparent font-semibold [--toggle-button-bg:transparent] [--toggle-button-bg-hover:var(--page-crop-chrome-bg-hover)] [--toggle-button-bg-pressed:var(--page-crop-chrome-bg-pressed)] [--toggle-button-bg-selected:transparent] [--toggle-button-bg-selected-hover:var(--page-crop-chrome-bg-selected-hover)] [--toggle-button-bg-selected-pressed:var(--page-crop-chrome-bg-selected-pressed)] [--toggle-button-fg-selected:var(--page-crop-chrome-fg)] data-[selected=true]:font-bold";
const IMAGE_CROP_EXIT_CONTENT_MS = 450;

export interface ImageCropDialogProps {
	files: File[];
	crop: CropPreset | CropConfig;

	onCropped: (file: File, index: number) => void;

	onClose: () => void;
}

export function ImageCropDialog({
	files,
	crop,
	onCropped,
	onClose,
}: ImageCropDialogProps) {
	const t = useTranslations("upload");
	const errorRefText = useErrorRefText();
	const config = resolveCropConfig(crop);
	const isSellerCoverEditor = config.sellerCoverEditor === true;
	const isProductEditor = config.productEditor === true;
	const isAvatarEditor = config.avatarEditor === true;
	const isPostEditor = config.postEditor === true;
	const [index, setIndex] = React.useState(0);
	const [src, setSrc] = React.useState<string | null>(null);
	const [naturalAspect, setNaturalAspect] = React.useState<number | null>(null);
	const [naturalSize, setNaturalSize] = React.useState<{
		width: number;
		height: number;
	} | null>(null);
	const [cropPos, setCropPos] = React.useState<Point>({ x: 0, y: 0 });
	const [zoom, setZoom] = React.useState(1);
	const [pickedAspect, setPickedAspect] = React.useState<number | null>(null);
	const [postAspectMode, setPostAspectMode] =
		React.useState<PostAspectMode>("original");
	const [postRatioPanelOpen, setPostRatioPanelOpen] = React.useState(false);
	const [postCustomAspectOpen, setPostCustomAspectOpen] = React.useState(false);
	const [customAspectWidth, setCustomAspectWidth] = React.useState("4");
	const [customAspectHeight, setCustomAspectHeight] = React.useState("3");
	const [appliedCustomAspectLabel, setAppliedCustomAspectLabel] =
		React.useState("4:3");
	const [customAspectError, setCustomAspectError] = React.useState<
		string | null
	>(null);
	const [cropReady, setCropReady] = React.useState(false);
	const [processingError, setProcessingError] = React.useState<string | null>(
		null,
	);
	const [processing, setProcessing] = React.useState(false);
	const [gifPreviewState, setGifPreview] = React.useState<{
		source: File;
		signature: string;
		revision: string;
		output: File;
		dimensions: { width: number; height: number };
		autoResized: boolean;
	} | null>(null);
	const [gifPreviewUrl, setGifPreviewUrl] = React.useState<string | null>(null);
	const gifPreviewFigureRef = React.useRef<HTMLElement>(null);
	const [processingProgress, setProcessingProgress] = React.useState<
		number | null
	>(null);
	const [decodeFailed, setDecodeFailed] = React.useState(false);
	const [coverFillMode, setCoverFillMode] =
		React.useState<SellerCoverFillMode>("cover");
	const [coverBackground, setCoverBackground] = React.useState<string>(
		SELLER_COVER_DEFAULT_BACKGROUND,
	);
	const [productCropSize, setProductCropSize] = React.useState<Size | null>(
		null,
	);
	const [isProductInteracting, setIsProductInteracting] = React.useState(false);
	const [avatarFitMode, setAvatarFitMode] =
		React.useState<AvatarFitMode>("fill");
	const [avatarBackground, setAvatarBackground] =
		React.useState<AvatarBackground>(AVATAR_DEFAULT_BACKGROUND);
	const [avatarLogoTransform, setAvatarLogoTransform] =
		React.useState<AvatarLogoTransform>(() => ({
			...AVATAR_LOGO_DEFAULT_TRANSFORM,
		}));
	const [isAvatarLogoDragging, setIsAvatarLogoDragging] = React.useState(false);
	const [alphaAnalysis, setAlphaAnalysis] =
		React.useState<AlphaAnalysis | null>(null);
	const productGestureHelpId = React.useId();
	const [displayFiles, setDisplayFiles] = React.useState(files);

	const imageRef = React.useRef<HTMLImageElement | null>(null);
	const areaRef = React.useRef<CropAreaPixels | null>(null);
	const avatarMainCanvasRef = React.useRef<HTMLCanvasElement | null>(null);
	const previewCanvasRefs = React.useRef<(HTMLCanvasElement | null)[]>([]);
	const drawScheduled = React.useRef(false);
	const processingAbortRef = React.useRef<AbortController | null>(null);
	const processingGenerationRef = React.useRef(0);
	const avatarLogoDragRef = React.useRef<{
		pointerId: number;
		startX: number;
		startY: number;
		startOffsetX: number;
		startOffsetY: number;
		renderedSize: number;
	} | null>(null);

	const open = files.length > 0;
	React.useEffect(() => {
		if (files.length > 0) {
			setDisplayFiles(files);
			return;
		}
		const timer = window.setTimeout(
			() => setDisplayFiles([]),
			IMAGE_CROP_EXIT_CONTENT_MS,
		);
		return () => window.clearTimeout(timer);
	}, [files]);
	const renderedFiles = open ? files : displayFiles;
	const current = renderedFiles[index];
	const isAnimatedGif = Boolean(current && isGifUploadFile(current));
	const gifEditor = useGifEditor(current, isPostEditor && isAnimatedGif);
	const gifEditRevision = JSON.stringify({
		cropPos,
		zoom,
		pickedAspect,
		postAspectMode,
		settings: gifEditor.key,
	});
	const gifPreview =
		gifPreviewState &&
		gifPreviewState.source === current &&
		gifPreviewState.revision === gifEditRevision
			? gifPreviewState
			: null;

	React.useEffect(() => {
		if (!gifPreview) {
			setGifPreviewUrl(null);
			return;
		}
		const url = URL.createObjectURL(gifPreview.output);
		setGifPreviewUrl(url);
		return () => URL.revokeObjectURL(url);
	}, [gifPreview]);
	React.useEffect(() => {
		if (!gifPreview || !gifPreviewUrl) return;
		const frame = requestAnimationFrame(() => {
			const figure = gifPreviewFigureRef.current;
			figure?.focus({ preventScroll: true });
			figure?.scrollIntoView({ block: "nearest" });
		});
		return () => cancelAnimationFrame(frame);
	}, [gifPreview, gifPreviewUrl]);

	React.useEffect(() => {
		if (
			gifPreviewState &&
			(gifPreviewState.source !== current ||
				gifPreviewState.revision !== gifEditRevision)
		) {
			setGifPreview(null);
		}
	}, [current, gifPreviewState, gifEditRevision]);

	React.useEffect(() => {
		if (!open || !current) return;
		setProcessing(false);
		setProcessingProgress(null);
		return () => {
			processingGenerationRef.current += 1;
			processingAbortRef.current?.abort();
			processingAbortRef.current = null;
		};
	}, [current, open]);

	React.useEffect(() => {
		if (files.length > 0) setIndex(0);
	}, [files]);

	React.useEffect(() => {
		if (!current) return;
		let cancelled = false;
		const url = URL.createObjectURL(current);
		setSrc(url);
		setCropPos({ x: 0, y: 0 });
		setZoom(1);
		setDecodeFailed(false);
		setNaturalAspect(null);
		setNaturalSize(null);
		setPickedAspect(null);
		setPostAspectMode("original");
		setPostRatioPanelOpen(false);
		setPostCustomAspectOpen(false);
		setCustomAspectWidth("4");
		setCustomAspectHeight("3");
		setAppliedCustomAspectLabel("4:3");
		setCustomAspectError(null);
		setCropReady(false);
		setProcessingError(null);
		setProcessingProgress(null);
		setCoverFillMode("cover");
		setCoverBackground(SELLER_COVER_DEFAULT_BACKGROUND);
		setProductCropSize(null);
		setIsProductInteracting(false);
		setAvatarFitMode("fill");
		setAvatarBackground(AVATAR_DEFAULT_BACKGROUND);
		setAvatarLogoTransform({ ...AVATAR_LOGO_DEFAULT_TRANSFORM });
		setIsAvatarLogoDragging(false);
		avatarLogoDragRef.current = null;
		setAlphaAnalysis(null);
		areaRef.current = null;
		imageRef.current = null;
		loadImageElement(url)
			.then((img) => {
				if (cancelled) return;
				imageRef.current = img;
				setNaturalSize({ width: img.naturalWidth, height: img.naturalHeight });
				const nextNaturalAspect = img.naturalWidth / img.naturalHeight;
				setNaturalAspect(nextNaturalAspect);
				if (isProductEditor) {
					setZoom(calculateProductImageContainZoom(nextNaturalAspect));
				}
				let nextAlphaAnalysis: AlphaAnalysis | null = null;
				try {
					nextAlphaAnalysis = analyzeImageAlpha(img);
					setAlphaAnalysis(nextAlphaAnalysis);
				} catch {
					setAlphaAnalysis(null);
				}
				if (
					isAvatarEditor &&
					nextAlphaAnalysis &&
					shouldUseAvatarLogoFit(current.type, nextAlphaAnalysis)
				) {
					setAvatarFitMode("logo");
				}
				if (
					isSellerCoverEditor &&
					shouldContainSellerCover(
						nextNaturalAspect,
						nextAlphaAnalysis?.hasTransparency ?? false,
					)
				) {
					setCoverFillMode("contain");
				}
			})
			.catch(() => {
				if (!cancelled) setDecodeFailed(true);
			});
		return () => {
			cancelled = true;
			URL.revokeObjectURL(url);
		};
	}, [current, isAvatarEditor, isProductEditor, isSellerCoverEditor]);

	const aspectOptions = config.aspectOptions;
	const autoAspect = React.useMemo(() => {
		if (!aspectOptions?.length || naturalAspect === null) return null;
		return closestAspectOption(aspectOptions, naturalAspect)?.aspect ?? null;
	}, [aspectOptions, naturalAspect]);
	const selectedAspect = isPostEditor
		? postAspectMode === "original"
			? naturalAspect
			: pickedAspect
		: (pickedAspect ?? autoAspect);
	const suggestedAvatarFitMode: AvatarFitMode =
		current &&
		alphaAnalysis &&
		shouldUseAvatarLogoFit(current.type, alphaAnalysis)
			? "logo"
			: "fill";
	const suggestedCoverFillMode: SellerCoverFillMode =
		naturalAspect !== null &&
		shouldContainSellerCover(
			naturalAspect,
			alphaAnalysis?.hasTransparency ?? false,
		)
			? "contain"
			: "cover";
	const avatarLogoSourceWidth =
		alphaAnalysis?.visibleBounds?.width ?? naturalSize?.width ?? 0;
	const avatarLogoSourceHeight =
		alphaAnalysis?.visibleBounds?.height ?? naturalSize?.height ?? 0;
	const avatarLogoMaxScale = calculateAvatarLogoMaxScale(
		avatarLogoSourceWidth,
		avatarLogoSourceHeight,
	);
	const productOutputSize = React.useMemo(
		() =>
			isProductEditor && naturalSize
				? calculateProductImageOutputSize(
						naturalSize.width,
						naturalSize.height,
						config.maxOutput,
					)
				: null,
		[config.maxOutput, isProductEditor, naturalSize],
	);
	const productContainZoom = React.useMemo(
		() =>
			isProductEditor && naturalAspect !== null
				? calculateProductImageContainZoom(naturalAspect)
				: 1,
		[isProductEditor, naturalAspect],
	);
	const productScale = isProductEditor
		? Math.min(
				PRODUCT_IMAGE_MAX_SCALE,
				Math.max(PRODUCT_IMAGE_MIN_SCALE, zoom / productContainZoom),
			)
		: PRODUCT_IMAGE_MIN_SCALE;
	const productTransform = React.useMemo<ProductImageTransform>(() => {
		if (
			!isProductEditor ||
			!productCropSize ||
			productCropSize.width <= 0 ||
			productCropSize.height <= 0
		) {
			return PRODUCT_IMAGE_DEFAULT_TRANSFORM;
		}
		return {
			scale: productScale,
			offsetX: cropPos.x / productCropSize.width,
			offsetY: cropPos.y / productCropSize.height,
		};
	}, [cropPos.x, cropPos.y, isProductEditor, productCropSize, productScale]);
	const productIsCustomized =
		Math.abs(productTransform.scale - PRODUCT_IMAGE_MIN_SCALE) > 0.005 ||
		Math.abs(productTransform.offsetX) > 0.001 ||
		Math.abs(productTransform.offsetY) > 0.001;
	const productWillCrop = Boolean(
		isProductEditor &&
			naturalSize &&
			productOutputSize &&
			productImageTransformWillCrop(
				naturalSize.width,
				naturalSize.height,
				productOutputSize.width,
				productOutputSize.height,
				productTransform,
			),
	);
	const clampAvatarLogoTransform = React.useCallback(
		(transform: Partial<AvatarLogoTransform>): AvatarLogoTransform =>
			avatarLogoSourceWidth > 0 && avatarLogoSourceHeight > 0
				? constrainAvatarLogoTransform(
						avatarLogoSourceWidth,
						avatarLogoSourceHeight,
						transform,
					)
				: {
						offsetX: transform.offsetX ?? 0,
						offsetY: transform.offsetY ?? 0,
						scale: transform.scale ?? 1,
					},
		[avatarLogoSourceHeight, avatarLogoSourceWidth],
	);

	React.useEffect(() => {
		if (avatarLogoSourceWidth <= 0 || avatarLogoSourceHeight <= 0) return;
		setAvatarLogoTransform((currentTransform) => {
			const constrained = clampAvatarLogoTransform(currentTransform);
			return constrained.offsetX === currentTransform.offsetX &&
				constrained.offsetY === currentTransform.offsetY &&
				constrained.scale === currentTransform.scale
				? currentTransform
				: constrained;
		});
	}, [avatarLogoSourceHeight, avatarLogoSourceWidth, clampAvatarLogoTransform]);

	const updateAvatarLogoTransform = React.useCallback(
		(patch: Partial<AvatarLogoTransform>) => {
			setAvatarLogoTransform((currentTransform) =>
				clampAvatarLogoTransform({ ...currentTransform, ...patch }),
			);
		},
		[clampAvatarLogoTransform],
	);

	const handleAvatarLogoPointerDown = React.useCallback(
		(event: React.PointerEvent<HTMLButtonElement>) => {
			if (
				processing ||
				decodeFailed ||
				(event.pointerType === "mouse" && event.button !== 0)
			)
				return;
			const rect = event.currentTarget.getBoundingClientRect();
			const renderedSize = Math.min(rect.width, rect.height);
			if (renderedSize <= 0) return;
			event.preventDefault();
			event.currentTarget.focus({ preventScroll: true });
			event.currentTarget.setPointerCapture(event.pointerId);
			avatarLogoDragRef.current = {
				pointerId: event.pointerId,
				startX: event.clientX,
				startY: event.clientY,
				startOffsetX: avatarLogoTransform.offsetX,
				startOffsetY: avatarLogoTransform.offsetY,
				renderedSize,
			};
			setIsAvatarLogoDragging(true);
		},
		[
			avatarLogoTransform.offsetX,
			avatarLogoTransform.offsetY,
			decodeFailed,
			processing,
		],
	);

	const handleAvatarLogoPointerMove = React.useCallback(
		(event: React.PointerEvent<HTMLButtonElement>) => {
			const drag = avatarLogoDragRef.current;
			if (!drag || drag.pointerId !== event.pointerId) return;
			event.preventDefault();
			const outputPerRenderedPixel = AVATAR_OUTPUT.width / drag.renderedSize;
			updateAvatarLogoTransform({
				offsetX:
					drag.startOffsetX +
					(event.clientX - drag.startX) * outputPerRenderedPixel,
				offsetY:
					drag.startOffsetY +
					(event.clientY - drag.startY) * outputPerRenderedPixel,
			});
		},
		[updateAvatarLogoTransform],
	);

	const finishAvatarLogoDrag = React.useCallback(
		(event: React.PointerEvent<HTMLButtonElement>) => {
			if (avatarLogoDragRef.current?.pointerId !== event.pointerId) return;
			avatarLogoDragRef.current = null;
			setIsAvatarLogoDragging(false);
			if (event.currentTarget.hasPointerCapture(event.pointerId)) {
				event.currentTarget.releasePointerCapture(event.pointerId);
			}
		},
		[],
	);

	const handleAvatarLogoKeyDown = React.useCallback(
		(event: React.KeyboardEvent<HTMLButtonElement>) => {
			const directions: Record<string, Point> = {
				ArrowLeft: { x: -1, y: 0 },
				ArrowRight: { x: 1, y: 0 },
				ArrowUp: { x: 0, y: -1 },
				ArrowDown: { x: 0, y: 1 },
			};
			const direction = directions[event.key];
			if (!direction || processing || decodeFailed) return;
			event.preventDefault();
			const step = event.shiftKey ? 24 : 8;
			updateAvatarLogoTransform({
				offsetX: avatarLogoTransform.offsetX + direction.x * step,
				offsetY: avatarLogoTransform.offsetY + direction.y * step,
			});
		},
		[
			avatarLogoTransform.offsetX,
			avatarLogoTransform.offsetY,
			decodeFailed,
			processing,
			updateAvatarLogoTransform,
		],
	);

	const handleAvatarLogoWheel = React.useCallback(
		(event: React.WheelEvent<HTMLButtonElement>) => {
			if (processing || decodeFailed) return;
			const requestedScale = avatarLogoTransform.scale - event.deltaY * 0.0015;
			const nextTransform = clampAvatarLogoTransform({
				...avatarLogoTransform,
				scale: requestedScale,
			});
			if (nextTransform.scale === avatarLogoTransform.scale) return;
			event.preventDefault();
			setAvatarLogoTransform(nextTransform);
		},
		[avatarLogoTransform, clampAvatarLogoTransform, decodeFailed, processing],
	);

	const aspect =
		config.aspect === "original"
			? (naturalAspect ?? 1)
			: (selectedAspect ?? config.aspect);
	const surfaces = config.surfaces ?? [];
	const usesAvatarLogoTransform = isAvatarEditor && avatarFitMode === "logo";
	const activeZoom = usesAvatarLogoTransform ? avatarLogoTransform.scale : zoom;
	const activeMinZoom = usesAvatarLogoTransform ? AVATAR_LOGO_MIN_SCALE : 1;
	const activeMaxZoom = usesAvatarLogoTransform ? avatarLogoMaxScale : 3;
	const postAspectLabel = React.useMemo(() => {
		if (postAspectMode === "original") return t("original");
		if (postAspectMode === "custom") return appliedCustomAspectLabel;
		const label = aspectOptions?.find(
			(option) =>
				pickedAspect !== null &&
				Math.abs(option.aspect - pickedAspect) < 0.0001,
		)?.label;
		return label ? t(label) : t("ratio");
	}, [
		appliedCustomAspectLabel,
		aspectOptions,
		pickedAspect,
		postAspectMode,
		t,
	]);

	const handlePickAspect = React.useCallback(
		(next: number, mode: PostAspectMode = "preset") => {
			setPickedAspect(next);
			setPostAspectMode(mode);
			setCropPos({ x: 0, y: 0 });
			setZoom(1);
			setPostRatioPanelOpen(false);
			setPostCustomAspectOpen(false);
			setCustomAspectError(null);
			setProcessingError(null);
			areaRef.current = null;
			setCropReady(false);
		},
		[],
	);

	const handlePickOriginalAspect = React.useCallback(() => {
		if (naturalAspect === null) return;
		handlePickAspect(naturalAspect, "original");
	}, [handlePickAspect, naturalAspect]);

	const handleApplyCustomAspect = React.useCallback(() => {
		const next = parseCustomAspectInput(customAspectWidth, customAspectHeight);
		if (next === null) {
			setCustomAspectError(t("customAspectError"));
			return;
		}
		setAppliedCustomAspectLabel(
			`${customAspectWidth.trim()}:${customAspectHeight.trim()}`,
		);
		handlePickAspect(next, "custom");
	}, [customAspectHeight, customAspectWidth, handlePickAspect, t]);

	const drawPreviews = React.useCallback(() => {
		const img = imageRef.current;
		const area = areaRef.current;
		const avatarCanDrawWithoutArea = isAvatarEditor && avatarFitMode === "logo";
		const productCanDrawWithoutArea = isProductEditor;
		if (
			!img ||
			(!area &&
				!isSellerCoverEditor &&
				!avatarCanDrawWithoutArea &&
				!productCanDrawWithoutArea)
		)
			return;

		if (isSellerCoverEditor) {
			const master = document.createElement("canvas");
			master.width = SELLER_COVER_OUTPUT.width;
			master.height = SELLER_COVER_OUTPUT.height;
			const masterCtx = master.getContext("2d");
			if (!masterCtx) return;
			drawSellerCover(masterCtx, img, img.naturalWidth, img.naturalHeight, {
				mode: coverFillMode,
				backgroundColor: coverBackground,
				sourceArea: coverFillMode === "cover" ? area : null,
			});

			surfaces.forEach((surface, i) => {
				const canvas = previewCanvasRefs.current[i];
				const ctx = canvas?.getContext("2d");
				if (!canvas || !ctx) return;
				const source = calculateCoverCrop(
					master.width,
					master.height,
					surface.aspect,
				);
				ctx.clearRect(0, 0, canvas.width, canvas.height);
				ctx.imageSmoothingEnabled = true;
				ctx.imageSmoothingQuality = "high";
				ctx.drawImage(
					master,
					source.x,
					source.y,
					source.width,
					source.height,
					0,
					0,
					canvas.width,
					canvas.height,
				);
			});
			return;
		}

		if (isProductEditor) {
			const master = document.createElement("canvas");
			master.width = 640;
			master.height = Math.round(master.width / PRODUCT_IMAGE_ASPECT);
			const masterCtx = master.getContext("2d");
			if (!masterCtx) return;
			drawProductImage(masterCtx, img, img.naturalWidth, img.naturalHeight, {
				transform: productTransform,
				targetWidth: master.width,
				targetHeight: master.height,
			});

			surfaces.forEach((_surface, i) => {
				const canvas = previewCanvasRefs.current[i];
				const ctx = canvas?.getContext("2d");
				if (!canvas || !ctx) return;
				ctx.clearRect(0, 0, canvas.width, canvas.height);
				ctx.imageSmoothingEnabled = true;
				ctx.imageSmoothingQuality = "high";
				ctx.drawImage(master, 0, 0, canvas.width, canvas.height);
			});
			return;
		}

		if (isAvatarEditor) {
			const master = document.createElement("canvas");
			master.width = AVATAR_OUTPUT.width;
			master.height = AVATAR_OUTPUT.height;
			const masterCtx = master.getContext("2d");
			if (!masterCtx) return;
			drawAvatarImage(masterCtx, img, img.naturalWidth, img.naturalHeight, {
				mode: avatarFitMode,
				background: avatarBackground,
				sourceArea: avatarFitMode === "fill" ? area : null,
				visibleBounds: alphaAnalysis?.visibleBounds,
				logoTransform: avatarLogoTransform,
			});

			const mainCanvas = avatarMainCanvasRef.current;
			const mainCtx = mainCanvas?.getContext("2d");
			if (mainCanvas && mainCtx) {
				mainCtx.clearRect(0, 0, mainCanvas.width, mainCanvas.height);
				mainCtx.drawImage(master, 0, 0, mainCanvas.width, mainCanvas.height);
			}

			surfaces.forEach((_surface, i) => {
				const canvas = previewCanvasRefs.current[i];
				const ctx = canvas?.getContext("2d");
				if (!canvas || !ctx) return;
				ctx.clearRect(0, 0, canvas.width, canvas.height);
				ctx.imageSmoothingEnabled = true;
				ctx.imageSmoothingQuality = "high";
				ctx.drawImage(master, 0, 0, canvas.width, canvas.height);
			});
			return;
		}

		if (!area) return;
		surfaces.forEach((surface, i) => {
			const canvas = previewCanvasRefs.current[i];
			const ctx = canvas?.getContext("2d");
			if (!canvas || !ctx) return;
			const targetAspect = surface.aspect;
			const cropAspect = area.width / area.height;
			let { x: sx, y: sy, width: sw, height: sh } = area;
			ctx.clearRect(0, 0, canvas.width, canvas.height);

			if (surface.fit === "contain") {
				const destination = calculateCropContainRect(
					area.width,
					area.height,
					canvas.width,
					canvas.height,
				);
				ctx.drawImage(
					img,
					area.x,
					area.y,
					area.width,
					area.height,
					destination.x,
					destination.y,
					destination.width,
					destination.height,
				);
				return;
			}

			if (cropAspect > targetAspect) {
				sw = area.height * targetAspect;
				sx = area.x + (area.width - sw) / 2;
			} else if (cropAspect < targetAspect) {
				sh = area.width / targetAspect;
				sy = area.y + (area.height - sh) / 2;
			}
			ctx.drawImage(img, sx, sy, sw, sh, 0, 0, canvas.width, canvas.height);
		});
	}, [
		alphaAnalysis?.visibleBounds,
		avatarBackground,
		avatarFitMode,
		avatarLogoTransform,
		coverBackground,
		coverFillMode,
		isAvatarEditor,
		isProductEditor,
		isSellerCoverEditor,
		productTransform,
		surfaces,
	]);

	const scheduleDraw = React.useCallback(() => {
		if (drawScheduled.current) return;
		drawScheduled.current = true;
		requestAnimationFrame(() => {
			drawScheduled.current = false;
			drawPreviews();
		});
	}, [drawPreviews]);

	React.useEffect(() => {
		if (
			(!isSellerCoverEditor && !isProductEditor && !isAvatarEditor) ||
			naturalAspect === null
		)
			return;
		scheduleDraw();
	}, [
		isAvatarEditor,
		isProductEditor,
		isSellerCoverEditor,
		naturalAspect,
		scheduleDraw,
	]);

	const handleCropComplete = React.useCallback(
		(_area: Area, areaPixels: Area) => {
			areaRef.current = areaPixels;
			setCropReady(true);
			scheduleDraw();
		},
		[scheduleDraw],
	);

	const advance = React.useCallback(() => {
		if (index + 1 < files.length) {
			setIndex(index + 1);
		} else {
			onClose();
		}
	}, [index, files.length, onClose]);

	const handleConfirm = async (previewOnly = false) => {
		if (!current || processing || processingAbortRef.current) return;
		if (isPostEditor && isAnimatedGif && !gifEditor.ready) {
			setProcessingError(gifEditor.error ?? t("gifStillReading"));
			return;
		}
		if (
			decodeFailed ||
			!imageRef.current ||
			(!isSellerCoverEditor &&
				!isProductEditor &&
				(!isAvatarEditor || avatarFitMode === "fill") &&
				!areaRef.current)
		) {
			if (isPostEditor) {
				setProcessingError(
					decodeFailed ? t("postUnreadable") : t("cropNotReady"),
				);
				return;
			}
			onCropped(current, index);
			advance();
			return;
		}
		const area = areaRef.current
			? ({ ...areaRef.current } as CropAreaPixels)
			: null;
		const operation = processingGenerationRef.current + 1;
		processingGenerationRef.current = operation;
		const controller = new AbortController();
		processingAbortRef.current = controller;
		setProcessing(true);
		setProcessingError(null);
		setProcessingProgress(isAnimatedGif ? 0 : null);
		setPostRatioPanelOpen(false);
		try {
			let cropped: File;
			let gifSignature: string | null = null;
			let gifDimensions: { width: number; height: number } | null = null;
			let autoResized = false;
			let requirePreview = previewOnly;
			if (isPostEditor && isGifUploadFile(current)) {
				if (!area) {
					setProcessingError(t("cropNotReady"));
					return;
				}
				gifSignature = JSON.stringify({ area, options: gifEditor.options });
				if (
					gifPreview?.source === current &&
					gifPreview.signature === gifSignature
				) {
					cropped = gifPreview.output;
					gifDimensions = gifPreview.dimensions;
					autoResized = gifPreview.autoResized;
				} else {
					const { cropAnimatedGifFile } = await import("@/lib/media/gif-crop");
					cropped = await cropAnimatedGifFile(current, area, {
						...gifEditor.options,
						containAspect: POST_FEED_ASPECT,
						signal: controller.signal,
						onProgress: (progress) => {
							if (processingGenerationRef.current === operation) {
								setProcessingProgress(progress);
							}
						},
					});
					const dimensions = new DataView(
						await cropped.slice(6, 10).arrayBuffer(),
					);
					gifDimensions = {
						width: dimensions.getUint16(0, true),
						height: dimensions.getUint16(2, true),
					};
					const requestedSize = calculateContainedOutputSize(
						area.width,
						area.height,
						POST_FEED_ASPECT,
						gifEditor.options.maxOutput,
					);
					autoResized = Boolean(
						gifEditor.options.autoFit &&
							(gifDimensions.width < requestedSize.width ||
								gifDimensions.height < requestedSize.height),
					);
					requirePreview ||= autoResized;
				}
			} else {
				cropped = isSellerCoverEditor
					? await createSellerCoverFile(current, imageRef.current, {
							mode: coverFillMode,
							backgroundColor: coverBackground,
							sourceArea: coverFillMode === "cover" ? areaRef.current : null,
						})
					: isProductEditor
						? await createProductImageFile(current, imageRef.current, {
								transform: productTransform,
								maxEdge: config.maxOutput,
							})
						: isAvatarEditor
							? await createAvatarFile(current, imageRef.current, {
									mode: avatarFitMode,
									background: avatarBackground,
									sourceArea: avatarFitMode === "fill" ? areaRef.current : null,
									visibleBounds: alphaAnalysis?.visibleBounds,
									logoTransform: avatarLogoTransform,
								})
							: await cropImageFile(current, area as CropAreaPixels, {
									maxOutput: config.maxOutput,
									containAspect: isPostEditor ? POST_FEED_ASPECT : undefined,
								});
			}
			if (
				controller.signal.aborted ||
				processingGenerationRef.current !== operation
			) {
				return;
			}
			if (requirePreview && gifSignature && gifDimensions) {
				setGifPreview({
					source: current,
					signature: gifSignature,
					revision: gifEditRevision,
					output: cropped,
					dimensions: gifDimensions,
					autoResized,
				});
				return;
			}
			onCropped(cropped, index);
			advance();
		} catch (error) {
			const wasAborted =
				controller.signal.aborted ||
				(error instanceof Error && error.name === "AbortError");
			if (wasAborted) return;
			if (isPostEditor) {
				setProcessingError(
					isAnimatedGif && error instanceof CodedError
						? errorRefText(error)
						: t("postProcessFailed"),
				);
				return;
			}
			onCropped(current, index);
			advance();
		} finally {
			if (processingGenerationRef.current === operation) {
				processingAbortRef.current = null;
				setProcessing(false);
				setProcessingProgress(null);
			}
		}
	};

	const handleCancelProcessing = () => {
		processingGenerationRef.current += 1;
		processingAbortRef.current?.abort();
		processingAbortRef.current = null;
		setProcessing(false);
		setProcessingProgress(null);
	};

	const handleSkip = () => {
		if (!current || processing) return;
		onCropped(current, index);
		advance();
	};

	return (
		<Dialog
			open={open}
			onClose={() => {
				if (!isPostEditor || !processing) onClose();
			}}
			isDismissable={!isPostEditor || !processing}
			showCloseButton={!isPostEditor || !processing}
			overlayClassName={cn("z-[1400]", isPostEditor && "max-sm:p-0")}
			className={
				isPostEditor
					? "h-full w-full max-w-none rounded-none border-0 sm:h-fit sm:max-h-[calc(100dvh-2rem)] sm:max-w-5xl sm:rounded-[var(--hkui-radius-2xl)] sm:border"
					: undefined
			}
			bodyClassName={
				isPostEditor
					? "flex min-h-0 flex-1 flex-col px-3 py-3 [scrollbar-gutter:auto] sm:px-5 sm:py-5"
					: undefined
			}
			title={
				isPostEditor && renderedFiles.length > 1
					? `${t(config.title ?? "adjustImage")} · ${index + 1}/${renderedFiles.length}`
					: t(config.title ?? "adjustImage")
			}
			description={
				isPostEditor
					? undefined
					: config.description
						? t(config.description)
						: renderedFiles.length > 1
							? t("dragHintMany", {
									index: index + 1,
									total: renderedFiles.length,
								})
							: t("dragHint")
			}
			size={isPostEditor ? "full" : "lg"}
			footer={
				isPostEditor ? (
					<div className="flex w-full items-center justify-between gap-3">
						<Button
							variant="light"
							color="default"
							size="md"
							onClick={() => {
								if (processing) {
									handleCancelProcessing();
									return;
								}
								handlePickOriginalAspect();
								gifEditor.reset();
								setCustomAspectWidth("4");
								setCustomAspectHeight("3");
							}}
							disabled={!processing && (decodeFailed || naturalAspect === null)}
						>
							{processing ? t("cancelProcessing") : t("reset")}
						</Button>
						<Button
							variant="solid"
							color="primary"
							size="md"
							className="min-w-28"
							onClick={() => void handleConfirm()}
							isLoading={processing}
							loadingLabel={
								isAnimatedGif ? t("processingGif") : t("processingImage")
							}
							disabled={
								processing ||
								decodeFailed ||
								!cropReady ||
								(isAnimatedGif && !gifEditor.ready)
							}
						>
							{t(config.confirmLabel ?? "done")}
						</Button>
					</div>
				) : (
					<>
						<Button
							variant="light"
							color="default"
							size="md"
							onClick={() => {
								setCropPos({ x: 0, y: 0 });
								setZoom(1);
								setPickedAspect(null);
								if (isSellerCoverEditor) {
									setCoverFillMode(suggestedCoverFillMode);
									setCoverBackground(SELLER_COVER_DEFAULT_BACKGROUND);
								}
								if (isProductEditor) {
									setZoom(productContainZoom);
									setIsProductInteracting(false);
								}
								if (isAvatarEditor) {
									setAvatarFitMode(suggestedAvatarFitMode);
									setAvatarBackground(AVATAR_DEFAULT_BACKGROUND);
									setAvatarLogoTransform({
										...AVATAR_LOGO_DEFAULT_TRANSFORM,
									});
								}
							}}
							disabled={processing || decodeFailed}
						>
							{t("reset")}
						</Button>
						{config.allowSkip && (
							<Button
								variant="bordered"
								color="default"
								size="md"
								onClick={handleSkip}
								disabled={processing}
							>
								{t("useOriginal")}
							</Button>
						)}
						<Button
							variant="solid"
							color="primary"
							size="md"
							onClick={() => void handleConfirm()}
							isLoading={processing}
							loadingLabel={t("processingImage")}
						>
							{decodeFailed
								? t("useOriginal")
								: t(config.confirmLabel ?? "confirmCrop")}
						</Button>
					</>
				)
			}
		>
			<div className={cn("flex flex-col gap-4", isPostEditor && "min-h-0")}>
				{isPostEditor ? (
					<section
						className="grid min-h-0 gap-4 md:grid-cols-[minmax(0,1fr)_15rem]"
						aria-label={t("postEditorRegion")}
						aria-busy={processing}
						data-post-image-editor="true"
						inert={processing ? true : undefined}
					>
						<section
							aria-label={t("postCanvasRegion")}
							aria-busy={processing}
							data-post-crop-viewport="true"
							style={{ aspectRatio: POST_FEED_ASPECT }}
							className="relative w-full overflow-hidden rounded-[var(--hkui-radius-lg)] bg-[var(--page-crop-canvas-bg)]"
						>
							{decodeFailed ? (
								<div className="flex h-full flex-col items-center justify-center gap-4 px-8 text-center text-sm text-[var(--color-neutral-cream)]/85">
									<p className="m-0 max-w-sm">{t("postDecodeFailed")}</p>
									<Button
										variant="bordered"
										color="default"
										size="sm"
										className="border-white/45 text-white hover:bg-white/10"
										onClick={onClose}
									>
										{t("backToPost")}
									</Button>
								</div>
							) : src && naturalAspect !== null ? (
								<Cropper
									image={src}
									crop={cropPos}
									zoom={zoom}
									minZoom={1}
									maxZoom={3}
									aspect={aspect}
									showGrid
									restrictPosition
									onCropChange={(nextCrop) => {
										if (processing) return;
										setCropPos(nextCrop);
										setProcessingError(null);
									}}
									onZoomChange={(nextZoom) => {
										if (processing) return;
										setZoom(nextZoom);
										setProcessingError(null);
									}}
									onCropComplete={handleCropComplete}
									cropperProps={{
										"aria-label": t("cropArea"),
										tabIndex: processing ? -1 : 0,
									}}
									mediaProps={{ alt: t("postImageAlt") }}
								/>
							) : (
								<div
									className="flex h-full items-center justify-center text-sm text-[var(--color-neutral-cream)]/75"
									role="status"
								>
									{t("loadingImage")}
								</div>
							)}

							{processing ? (
								<div
									className="absolute inset-0 z-30 cursor-wait bg-black/10"
									aria-hidden="true"
								/>
							) : null}

							{!decodeFailed && naturalAspect !== null ? (
								<button
									type="button"
									data-post-ratio-trigger="true"
									aria-expanded={postRatioPanelOpen}
									aria-controls="post-ratio-panel"
									onClick={() => {
										setPostRatioPanelOpen((value) => !value);
										setCustomAspectError(null);
									}}
									disabled={processing}
									className="absolute bottom-4 left-4 z-20 inline-flex min-h-11 items-center gap-2 rounded-full border border-white/25 bg-black/65 px-4 text-sm font-semibold text-white shadow-lg backdrop-blur-md transition motion-reduce:transition-none hover:bg-black/78 focus-visible:outline-none focus-visible:[box-shadow:var(--page-crop-focus-ring)] disabled:opacity-50"
								>
									<svg
										width="18"
										height="18"
										viewBox="0 0 24 24"
										fill="none"
										stroke="currentColor"
										strokeWidth="2"
										strokeLinecap="round"
										strokeLinejoin="round"
										aria-hidden="true"
									>
										<path d="M7 3H5a2 2 0 0 0-2 2v2M17 3h2a2 2 0 0 1 2 2v2M7 21H5a2 2 0 0 1-2-2v-2M17 21h2a2 2 0 0 0 2-2v-2" />
									</svg>
									<span>{postAspectLabel}</span>
									<svg
										width="14"
										height="14"
										viewBox="0 0 20 20"
										fill="currentColor"
										aria-hidden="true"
										className={cn(
											"transition-transform motion-reduce:transition-none",
											postRatioPanelOpen && "rotate-180",
										)}
									>
										<path d="m5.4 7.5 4.6 4.6 4.6-4.6 1.4 1.4-6 6-6-6 1.4-1.4Z" />
									</svg>
								</button>
							) : null}
						</section>

						<aside className="flex min-h-0 flex-col gap-4 md:h-[clamp(360px,58dvh,540px)] md:overflow-y-auto md:pr-1">
							<div className="grid gap-1">
								<p className="m-0 text-sm font-semibold text-foreground">
									{isAnimatedGif
										? t("postGifDragHint")
										: t("postImageDragHint")}
								</p>
								<p className="m-0 text-xs leading-5 text-foreground-soft">
									{isAnimatedGif ? t("postGifHelp") : t("postImageHelp")}
								</p>
							</div>

							{isAnimatedGif && processing ? (
								<div className="grid gap-2 rounded-hkui-md border border-primary/25 bg-primary/5 p-3">
									<div className="flex items-center justify-between gap-3 text-xs font-semibold text-foreground">
										<span>{t("processingAnimation")}</span>
										<span className="tabular-nums" aria-hidden="true">
											{Math.round((processingProgress ?? 0) * 100)}%
										</span>
									</div>
									<div
										className="h-1.5 overflow-hidden rounded-full bg-default-200"
										role="progressbar"
										aria-label={t("gifProgress")}
										aria-valuemin={0}
										aria-valuemax={100}
										aria-valuenow={Math.round((processingProgress ?? 0) * 100)}
									>
										<div
											className="h-full w-full origin-left rounded-full bg-primary transition-transform duration-200 ease-out motion-reduce:transition-none"
											style={{
												transform: `scaleX(${Math.min(
													1,
													Math.max(0, processingProgress ?? 0),
												)})`,
											}}
										/>
									</div>
								</div>
							) : null}

							{postRatioPanelOpen && (
								<section
									id="post-ratio-panel"
									className="grid gap-3 rounded-[var(--hkui-radius-lg)] border border-hk-border-soft bg-hk-surface-muted p-3"
									aria-label={t("postRatioPicker")}
								>
									<div className="grid grid-cols-2 gap-2">
										<button
											type="button"
											aria-pressed={postAspectMode === "original"}
											onClick={handlePickOriginalAspect}
											className={cn(
												"min-h-11 rounded-hkui-md border px-3 text-sm font-medium transition motion-reduce:transition-none focus-visible:outline-none focus-visible:[box-shadow:var(--hkui-focus-ring)]",
												postAspectMode === "original"
													? "border-primary bg-primary/10 text-primary"
													: "border-hk-border-soft bg-hk-surface-card text-foreground hover:bg-default-100",
											)}
										>
											<span>{t("original")}</span>
										</button>
										{aspectOptions?.map((option) => {
											const selected =
												postAspectMode === "preset" &&
												pickedAspect !== null &&
												Math.abs(option.aspect - pickedAspect) < 0.0001;
											return (
												<button
													type="button"
													key={option.label}
													aria-pressed={selected}
													onClick={() => handlePickAspect(option.aspect)}
													className={cn(
														"min-h-11 rounded-hkui-md border px-3 text-sm font-medium transition motion-reduce:transition-none focus-visible:outline-none focus-visible:[box-shadow:var(--hkui-focus-ring)]",
														selected
															? "border-primary bg-primary/10 text-primary"
															: "border-hk-border-soft bg-hk-surface-card text-foreground hover:bg-default-100",
													)}
												>
													{t(option.label)}
												</button>
											);
										})}
										<button
											type="button"
											aria-expanded={postCustomAspectOpen}
											onClick={() => {
												setPostCustomAspectOpen((value) => !value);
												setCustomAspectError(null);
											}}
											className={cn(
												"min-h-11 rounded-hkui-md border px-3 text-sm font-medium transition motion-reduce:transition-none focus-visible:outline-none focus-visible:[box-shadow:var(--hkui-focus-ring)]",
												postAspectMode === "custom"
													? "border-primary bg-primary/10 text-primary"
													: "border-hk-border-soft bg-hk-surface-card text-foreground hover:bg-default-100",
											)}
										>
											<span>{t("custom")}</span>
										</button>
									</div>

									{postCustomAspectOpen && (
										<form
											className="grid gap-3 border-t border-divider pt-3"
											onSubmit={(event) => {
												event.preventDefault();
												handleApplyCustomAspect();
											}}
										>
											<div className="grid grid-cols-[1fr_auto_1fr] items-end gap-2">
												<Input
													id="post-custom-aspect-width"
													label={t("width")}
													type="number"
													inputMode="decimal"
													min="0.01"
													step="0.01"
													value={customAspectWidth}
													onChange={(event) => {
														setCustomAspectWidth(event.target.value);
														setCustomAspectError(null);
													}}
													size="sm"
												/>
												<button
													type="button"
													aria-label={t("swapSides")}
													onClick={() => {
														setCustomAspectWidth(customAspectHeight);
														setCustomAspectHeight(customAspectWidth);
														setCustomAspectError(null);
													}}
													className="mb-0.5 inline-grid size-11 place-items-center rounded-full text-foreground-muted transition motion-reduce:transition-none hover:bg-default-100 hover:text-foreground focus-visible:outline-none focus-visible:[box-shadow:var(--hkui-focus-ring)]"
												>
													<svg
														width="16"
														height="16"
														viewBox="0 0 24 24"
														fill="none"
														stroke="currentColor"
														strokeWidth="2"
														strokeLinecap="round"
														strokeLinejoin="round"
														aria-hidden="true"
													>
														<path d="m7 7 3-3m-3 3 3 3M17 17l-3 3m3-3-3-3M7 7h10M17 17H7" />
													</svg>
												</button>
												<Input
													id="post-custom-aspect-height"
													label={t("height")}
													type="number"
													inputMode="decimal"
													min="0.01"
													step="0.01"
													value={customAspectHeight}
													onChange={(event) => {
														setCustomAspectHeight(event.target.value);
														setCustomAspectError(null);
													}}
													size="sm"
												/>
											</div>
											<p className="m-0 text-xs leading-4 text-foreground-soft">
												{t("customAspectHelp")}
											</p>
											{customAspectError ? (
												<p className="m-0 text-xs text-danger" role="alert">
													{customAspectError}
												</p>
											) : null}
											<Button type="submit" size="sm" fullWidth>
												{t("applyRatio")}
											</Button>
										</form>
									)}
								</section>
							)}

							<div className="flex items-center gap-3">
								<label
									htmlFor="post-image-crop-zoom"
									className="shrink-0 text-xs font-semibold text-foreground-muted"
								>
									{t("zoom")}
								</label>
								<input
									id="post-image-crop-zoom"
									type="range"
									min={1}
									max={3}
									step={0.01}
									value={zoom}
									disabled={processing || decodeFailed}
									onChange={(event) => {
										setZoom(Number(event.target.value));
										setProcessingError(null);
									}}
									className="h-11 min-w-0 flex-1 cursor-pointer accent-[var(--hkui-primary)] disabled:cursor-not-allowed [&::-moz-range-track]:h-1 [&::-webkit-slider-runnable-track]:h-1"
								/>
								<output
									htmlFor="post-image-crop-zoom"
									className="w-10 text-right text-xs text-foreground-muted tabular-nums"
								>
									{Math.round(zoom * 100)}%
								</output>
							</div>

							{isAnimatedGif ? (
								<section
									className="grid gap-3 border-t border-divider pt-3"
									aria-label={t("editGif")}
								>
									<GifEditControls
										editor={gifEditor}
										disabled={processing}
										onChange={() => setProcessingError(null)}
									/>
									<Button
										variant="bordered"
										color="primary"
										fullWidth
										onClick={() => void handleConfirm(true)}
										disabled={
											processing ||
											decodeFailed ||
											!cropReady ||
											!gifEditor.ready
										}
									>
										{gifPreview ? t("previewAgain") : t("previewResult")}
									</Button>
									{gifPreview && gifPreviewUrl ? (
										<figure
											ref={gifPreviewFigureRef}
											tabIndex={-1}
											className="m-0 grid gap-2"
											aria-label={t("gifPreviewRegion")}
										>
											{/* biome-ignore lint/performance/noImgElement: native playback of a local GIF blob; no remote image optimization. */}
											<img
												src={gifPreviewUrl}
												alt={t("gifPreviewAlt")}
												className="aspect-[4/3] w-full rounded-hkui-md border border-divider bg-default-100 object-contain"
											/>
											<figcaption
												className="text-xs leading-5 text-foreground-muted"
												role="status"
											>
												{gifPreview.autoResized
													? t("autoResizedTo")
													: t("outputSizeLabel")}
												{gifPreview.dimensions.width} ×{" "}
												{gifPreview.dimensions.height} px，
												{(gifPreview.output.size / 1024 / 1024).toFixed(2)}{" "}
												{t("gifWithinLimit")}
											</figcaption>
										</figure>
									) : null}
								</section>
							) : null}

							{processingError ? (
								<div
									className="grid gap-2 rounded-hkui-md border border-danger/35 bg-danger/5 p-3 text-xs leading-5 text-danger"
									role="alert"
								>
									<p className="m-0">{processingError}</p>
									<button
										type="button"
										className="inline-flex min-h-11 w-fit items-center font-semibold underline underline-offset-2"
										onClick={onClose}
									>
										{t("backToPost")}
									</button>
								</div>
							) : null}

							{!postRatioPanelOpen && surfaces.length > 0 && !decodeFailed ? (
								<section className="grid gap-2 border-t border-divider pt-3">
									<div className="grid gap-0.5">
										<span className="text-xs font-semibold text-foreground-muted">
											{t("visibleArea")}
										</span>
										<span className="text-xs leading-4 text-foreground-soft">
											{isAnimatedGif ? t("gifFramingNote") : t("paddingNote")}
										</span>
									</div>
									<div className="flex flex-wrap items-end gap-3">
										{surfaces.map((surface, surfaceIndex) => {
											const height = surface.size ?? 84;
											const width = Math.round(height * surface.aspect);
											const dpr = 2;
											return (
												<figure key={surface.label} className="m-0 grid gap-1">
													<canvas
														ref={(element) => {
															previewCanvasRefs.current[surfaceIndex] = element;
														}}
														width={width * dpr}
														height={height * dpr}
														style={{ width, height }}
														className="block h-auto max-w-full rounded-hkui-md border border-divider bg-default-100"
													/>
													<figcaption className="text-xs text-foreground-soft">
														{t(surface.label)}
													</figcaption>
												</figure>
											);
										})}
									</div>
								</section>
							) : null}

							<div className="mt-auto flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs text-foreground-soft">
								<span className="min-w-0 truncate" title={current?.name}>
									{current?.name ?? t("loading")}
								</span>
								<span className="shrink-0 tabular-nums">
									{naturalSize
										? `${naturalSize.width} × ${naturalSize.height} px`
										: t("loading")}
								</span>
							</div>
						</aside>
					</section>
				) : isSellerCoverEditor ? (
					<section
						className="hk-heroui-brand-scope flex flex-col gap-4"
						aria-label={t("coverRegion")}
					>
						<ToggleButtonGroup
							aria-label={t("coverFillMode")}
							selectionMode="single"
							disallowEmptySelection
							selectedKeys={new Set([coverFillMode])}
							onSelectionChange={(keys) => {
								const next = Array.from(keys)[0];
								if (next === "cover" || next === "contain") {
									setCoverFillMode(next);
								}
							}}
							fullWidth
							size="md"
						>
							<ToggleButton id="cover">{t("fillWidth")}</ToggleButton>
							<ToggleButton id="contain">{t("showAll")}</ToggleButton>
						</ToggleButtonGroup>
						<p className="m-0 text-xs text-foreground-soft">
							{suggestedCoverFillMode === "contain"
								? alphaAnalysis?.hasTransparency
									? t("coverTransparentHint")
									: t("coverRatioHint")
								: t("coverFillHint")}
						</p>

						<div className="relative aspect-[4/1] min-h-[118px] w-full overflow-hidden rounded-hkui-md border border-hk-border-soft bg-default-100">
							{decodeFailed ? (
								<div className="grid h-full place-items-center px-5 text-center text-sm text-foreground-muted">
									{t("previewUnavailable")}
								</div>
							) : src && naturalAspect !== null ? (
								coverFillMode === "cover" ? (
									<Cropper
										image={src}
										crop={cropPos}
										zoom={zoom}
										minZoom={1}
										maxZoom={3}
										aspect={aspect}
										showGrid
										restrictPosition
										onCropChange={setCropPos}
										onZoomChange={setZoom}
										onCropComplete={handleCropComplete}
										cropperProps={{
											"aria-label": t("coverCropArea"),
										}}
										mediaProps={{ alt: t("coverImageAlt") }}
									/>
								) : (
									<div
										className="absolute inset-0 overflow-hidden"
										style={{ backgroundColor: coverBackground }}
									>
										{/* biome-ignore lint/performance/noImgElement: local blob preview */}
										<img
											src={src}
											alt={t("coverWholeAlt")}
											className="absolute inset-0"
											style={{
												width: "100%",
												height: "100%",
												objectFit: "contain",
												objectPosition: "center",
											}}
										/>
									</div>
								)
							) : null}
						</div>

						{coverFillMode === "cover" && (
							<Slider
								aria-label={t("zoom")}
								minValue={1}
								maxValue={3}
								step={0.01}
								value={zoom}
								isDisabled={processing || decodeFailed}
								onChange={(value) =>
									setZoom(Array.isArray(value) ? (value[0] ?? 1) : value)
								}
							>
								<span data-slot="label">{t("zoom")}</span>
								<Slider.Output>{Math.round(zoom * 100)}%</Slider.Output>
								<Slider.Track>
									<Slider.Fill />
									<Slider.Thumb />
								</Slider.Track>
							</Slider>
						)}

						{coverFillMode === "contain" && (
							<div className="flex flex-wrap items-end justify-between gap-3">
								<div className="flex flex-col gap-1">
									<span className="text-sm font-medium text-foreground">
										{t("backgroundColor")}
									</span>
									<span className="text-xs text-foreground-soft">
										{t("backgroundFill")}
									</span>
								</div>
								<div className="flex flex-wrap items-center gap-2">
									<ColorSwatchPicker
										aria-label={t("backgroundColor")}
										value={parseColor(coverBackground)}
										onChange={(color) =>
											setCoverBackground(color.toString("hex").toUpperCase())
										}
										size="sm"
									>
										{SELLER_COVER_BACKGROUND_PRESETS.map((preset) => (
											<ColorSwatchPicker.Item
												key={preset.color}
												color={preset.color}
												aria-label={t(preset.label)}
											>
												<ColorSwatchPicker.Swatch />
											</ColorSwatchPicker.Item>
										))}
									</ColorSwatchPicker>
									<label className="relative inline-flex h-11 cursor-pointer items-center gap-2 rounded-hkui-md border border-hk-border-soft bg-hk-surface-card px-2.5 text-xs font-medium text-foreground transition-colors motion-reduce:transition-none hover:bg-hk-surface-muted focus-within:[box-shadow:var(--hkui-focus-ring)]">
										<input
											type="color"
											value={coverBackground}
											onChange={(event) =>
												setCoverBackground(event.target.value.toUpperCase())
											}
											aria-label={t("customBackgroundColor")}
											className="absolute inset-0 cursor-pointer opacity-0"
										/>
										<ColorSwatch
											color={coverBackground}
											size="xs"
											shape="square"
										/>
										<span>{t("custom")}</span>
									</label>
									<output className="text-xs text-foreground-soft tabular-nums">
										{coverBackground}
									</output>
								</div>
							</div>
						)}
						<div className="flex min-w-0 flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs text-foreground-soft">
							<span className="min-w-0 truncate" title={current?.name}>
								{current?.name ?? t("loading")}
							</span>
							<span className="shrink-0 tabular-nums">
								{naturalSize
									? `${naturalSize.width} × ${naturalSize.height} px`
									: t("loading")}
								{" / "}
								{t("outputDimensions", SELLER_COVER_OUTPUT)}
							</span>
						</div>
					</section>
				) : isProductEditor ? (
					<section
						className="hk-heroui-brand-scope flex flex-col gap-4"
						aria-label={t("productRegion")}
					>
						<div className="flex flex-wrap items-baseline justify-between gap-2">
							<span
								className={`text-sm font-semibold ${
									productWillCrop ? "text-warning-700" : "text-primary"
								}`}
								aria-live="polite"
							>
								{productWillCrop
									? t("productCropped")
									: productIsCustomized
										? t("productAdjusted")
										: t("productWhole")}
							</span>
							<span className="text-xs text-foreground-soft tabular-nums">
								{t("zoomPercent", { percent: Math.round(productScale * 100) })}
							</span>
						</div>
						<p
							id={productGestureHelpId}
							className="m-0 text-xs leading-relaxed text-foreground-soft"
						>
							{t("productHelp")}
						</p>

						<div
							data-product-image-viewport="true"
							data-product-image-scale={productScale.toFixed(4)}
							data-product-image-offset-x={productTransform.offsetX.toFixed(6)}
							data-product-image-offset-y={productTransform.offsetY.toFixed(6)}
							data-product-image-will-crop={productWillCrop ? "true" : "false"}
							onMouseDownCapture={(event) => {
								if (processing || decodeFailed) {
									event.preventDefault();
									event.stopPropagation();
									return;
								}
								if (event.button === 2) {
									event.stopPropagation();
								} else if (event.button === 1) {
									event.preventDefault();
								}
							}}
							onTouchStartCapture={(event) => {
								if (processing || decodeFailed) {
									event.preventDefault();
									event.stopPropagation();
								}
							}}
							onAuxClick={(event) => {
								if (event.button === 1) event.preventDefault();
							}}
							className="relative aspect-[4/3] w-full overflow-hidden rounded-hkui-lg border border-hk-border-soft bg-hk-surface-muted focus-within:[box-shadow:var(--hkui-focus-ring)] sm:h-[clamp(260px,42vh,380px)] sm:w-auto sm:max-w-full sm:self-center"
						>
							{decodeFailed ? (
								<div className="grid h-full place-items-center px-5 text-center text-sm text-foreground-muted">
									{t("previewUnavailable")}
								</div>
							) : src && naturalAspect !== null ? (
								<Cropper
									image={src}
									crop={cropPos}
									zoom={zoom}
									minZoom={productContainZoom}
									maxZoom={productContainZoom * PRODUCT_IMAGE_MAX_SCALE}
									zoomSpeed={productContainZoom * 0.8}
									zoomWithScroll
									objectFit="cover"
									aspect={aspect}
									showGrid={productIsCustomized || isProductInteracting}
									restrictPosition
									onCropChange={setCropPos}
									onZoomChange={setZoom}
									onCropComplete={handleCropComplete}
									onCropSizeChange={setProductCropSize}
									onInteractionStart={() => setIsProductInteracting(true)}
									onInteractionEnd={() => setIsProductInteracting(false)}
									onWheelRequest={(event) =>
										!processing && !event.ctrlKey && !event.metaKey
									}
									onTouchRequest={() => !processing}
									style={{
										containerStyle: {
											backgroundColor: PRODUCT_IMAGE_BACKGROUND,
											cursor: isProductInteracting ? "grabbing" : "grab",
										},
									}}
									cropperProps={{
										"aria-label": t("productCropArea"),
										"aria-describedby": productGestureHelpId,
										tabIndex: processing ? -1 : 0,
									}}
									mediaProps={{ alt: t("productImageAlt") }}
								/>
							) : null}
						</div>

						<Slider
							aria-label={t("productZoom")}
							minValue={PRODUCT_IMAGE_MIN_SCALE}
							maxValue={PRODUCT_IMAGE_MAX_SCALE}
							step={0.01}
							value={productScale}
							isDisabled={processing || decodeFailed}
							onChange={(value) => {
								const nextScale = Array.isArray(value)
									? (value[0] ?? PRODUCT_IMAGE_MIN_SCALE)
									: value;
								setZoom(nextScale * productContainZoom);
							}}
						>
							<span data-slot="label">{t("zoom")}</span>
							<Slider.Output>{Math.round(productScale * 100)}%</Slider.Output>
							<Slider.Track>
								<Slider.Fill />
								<Slider.Thumb />
							</Slider.Track>
						</Slider>

						<div className="flex min-w-0 flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs text-foreground-soft">
							<span className="min-w-0 truncate" title={current?.name}>
								{current?.name ?? t("loading")}
							</span>
							<span className="shrink-0 tabular-nums">
								{naturalSize
									? `${naturalSize.width} × ${naturalSize.height} px`
									: t("loading")}
								{productOutputSize
									? t("outputSuffix", { ...productOutputSize })
									: ""}
							</span>
						</div>
					</section>
				) : (
					<>
						{isAvatarEditor && !decodeFailed && (
							<section
								className="hk-heroui-brand-scope flex flex-col gap-2"
								aria-label={t("avatarFit")}
							>
								<div
									className="relative isolate overflow-hidden rounded-[22px] border border-hk-border-soft bg-hk-surface-muted [box-shadow:var(--page-crop-lens-shell-shadow)]"
									data-avatar-fit-mode={avatarFitMode}
								>
									<span
										aria-hidden="true"
										data-avatar-fit-indicator="true"
										className={`pointer-events-none absolute inset-y-1 left-1 z-[1] w-[calc(50%_-_0.25rem)] rounded-[18px] border border-[color:var(--page-crop-lens-border)] bg-[rgba(255,255,255,0.72)] [backdrop-filter:blur(10px)_saturate(115%)] [-webkit-backdrop-filter:blur(10px)_saturate(115%)] [box-shadow:var(--page-crop-lens-shadow)] transition-transform duration-200 ease-[var(--hkui-ease)] motion-reduce:transition-none dark:bg-[rgba(255,255,255,0.14)] ${
											avatarFitMode === "logo"
												? "translate-x-full"
												: "translate-x-0"
										}`}
									/>
									<ToggleButtonGroup
										aria-label={t("avatarFit")}
										selectionMode="single"
										disallowEmptySelection
										selectedKeys={new Set([avatarFitMode])}
										onSelectionChange={(keys) => {
											const next = Array.from(keys)[0];
											if (next === "fill" || next === "logo") {
												setAvatarFitMode(next);
											}
										}}
										isDisabled={processing}
										fullWidth
										size="md"
										className="relative z-[2] p-1"
									>
										<ToggleButton id="fill" className={AVATAR_FIT_TOGGLE_CLASS}>
											{t("avatarFill")}
										</ToggleButton>
										<ToggleButton id="logo" className={AVATAR_FIT_TOGGLE_CLASS}>
											{t("avatarLogo")}
										</ToggleButton>
									</ToggleButtonGroup>
								</div>
								<span className="text-xs text-foreground-soft">
									{avatarFitMode === "logo"
										? suggestedAvatarFitMode === "logo"
											? t("avatarLogoTrimmed")
											: t("avatarLogoWhole")
										: suggestedAvatarFitMode === "logo"
											? t("avatarFillLogo")
											: t("avatarFillPhoto")}
								</span>
							</section>
						)}
						{aspectOptions && aspectOptions.length > 0 && !decodeFailed && (
							<section
								className="hk-heroui-brand-scope flex flex-col gap-2"
								aria-label={t("cropRatio")}
							>
								<ToggleButtonGroup
									aria-label={t("cropRatio")}
									selectionMode="single"
									disallowEmptySelection
									selectedKeys={
										selectedAspect === null
											? new Set<string>()
											: new Set([String(selectedAspect)])
									}
									onSelectionChange={(keys) => {
										const next = Number(Array.from(keys)[0]);
										if (Number.isFinite(next) && next > 0) {
											handlePickAspect(next);
										}
									}}
									isDisabled={processing}
									fullWidth
									size="md"
								>
									{aspectOptions.map((option) => (
										<ToggleButton key={option.label} id={String(option.aspect)}>
											{t(option.label)}
										</ToggleButton>
									))}
								</ToggleButtonGroup>
								<span className="text-xs text-foreground-soft">
									{t("ratioPreselected")}
								</span>
							</section>
						)}
						<div
							className={`relative h-[320px] w-full overflow-hidden rounded-[var(--hkui-radius-lg)] sm:h-[380px] ${
								isAvatarEditor ? "" : "bg-[var(--page-crop-canvas-bg-alt)]"
							}`}
							style={
								isAvatarEditor
									? avatarBackground === "transparent"
										? TRANSPARENCY_GRID_STYLE
										: { backgroundColor: avatarBackground }
									: undefined
							}
						>
							{decodeFailed ? (
								<div
									className={`flex h-full items-center justify-center px-6 text-center text-sm ${
										isAvatarEditor
											? "text-foreground-muted"
											: "text-[var(--color-neutral-cream)]/80"
									}`}
								>
									{t("previewUnavailable")}
								</div>
							) : (
								src &&
								naturalAspect !== null &&
								(isAvatarEditor && avatarFitMode === "logo" ? (
									<div className="absolute inset-3 flex items-center justify-center">
										<button
											type="button"
											disabled={processing || decodeFailed}
											aria-label={t("logoPositionArea")}
											aria-describedby="avatar-logo-position-help"
											data-avatar-logo-control="true"
											data-logo-offset-x={avatarLogoTransform.offsetX}
											data-logo-offset-y={avatarLogoTransform.offsetY}
											data-logo-scale={avatarLogoTransform.scale}
											onPointerDown={handleAvatarLogoPointerDown}
											onPointerMove={handleAvatarLogoPointerMove}
											onPointerUp={finishAvatarLogoDrag}
											onPointerCancel={finishAvatarLogoDrag}
											onLostPointerCapture={finishAvatarLogoDrag}
											onKeyDown={handleAvatarLogoKeyDown}
											onWheel={handleAvatarLogoWheel}
											className={`relative aspect-square h-auto w-full max-h-full max-w-full select-none rounded-full border-0 bg-transparent p-0 focus-visible:outline-none focus-visible:[box-shadow:var(--hkui-focus-ring)] disabled:cursor-not-allowed sm:h-full sm:w-auto ${
												isAvatarLogoDragging ? "cursor-grabbing" : "cursor-grab"
											}`}
											style={{ touchAction: "none" }}
										>
											<canvas
												ref={avatarMainCanvasRef}
												width={AVATAR_OUTPUT.width}
												height={AVATAR_OUTPUT.height}
												role="img"
												aria-label={t("logoPreview")}
												className="pointer-events-none block size-full rounded-full"
												style={{
													boxShadow: "var(--page-crop-inset-shadow)",
												}}
											/>
											<span id="avatar-logo-position-help" className="sr-only">
												{t("logoPositionHelp")}
											</span>
										</button>
									</div>
								) : (
									<Cropper
										image={src}
										crop={cropPos}
										zoom={zoom}
										minZoom={1}
										maxZoom={3}
										aspect={aspect}
										cropShape={config.shape === "circle" ? "round" : "rect"}
										showGrid
										restrictPosition
										onCropChange={setCropPos}
										onZoomChange={setZoom}
										onCropComplete={handleCropComplete}
										cropperProps={{
											"aria-label": isAvatarEditor
												? t("avatarCropArea")
												: t("cropArea"),
										}}
										mediaProps={{ alt: t("imageAlt") }}
									/>
								))
							)}
						</div>

						{isAvatarEditor && !decodeFailed && (
							<section
								className="flex flex-col gap-2"
								aria-labelledby="avatar-background-label"
							>
								<div className="flex flex-wrap items-baseline justify-between gap-2">
									<span
										id="avatar-background-label"
										className="text-sm font-medium text-foreground"
									>
										{t("background")}
									</span>
									<span className="text-xs text-foreground-soft">
										{t("frameNote")}
									</span>
								</div>
								<div className="flex flex-wrap gap-2">
									{AVATAR_BACKGROUND_PRESETS.map((preset) => {
										const selected = avatarBackground === preset.value;
										return (
											<button
												type="button"
												key={preset.value}
												aria-pressed={selected}
												disabled={processing}
												onClick={() => setAvatarBackground(preset.value)}
												className={`inline-flex min-h-11 items-center gap-2 rounded-hkui-md border px-3 text-xs font-medium transition-colors motion-reduce:transition-none focus-visible:outline-none focus-visible:[box-shadow:var(--hkui-focus-ring)] disabled:cursor-not-allowed disabled:opacity-50 ${
													selected
														? "border-primary bg-primary/10 text-primary"
														: "border-hk-border-soft bg-hk-surface-card text-foreground hover:bg-hk-surface-muted"
												}`}
											>
												<span
													aria-hidden="true"
													className="h-4 w-4 shrink-0 rounded-full border border-black/15"
													style={
														preset.value === "transparent"
															? TRANSPARENCY_GRID_STYLE
															: { backgroundColor: preset.value }
													}
												/>
												{t(preset.label)}
											</button>
										);
									})}
								</div>
								<div className="flex min-w-0 flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs text-foreground-soft">
									<span className="min-w-0 truncate" title={current?.name}>
										{current?.name ?? t("loading")}
									</span>
									<span className="shrink-0 tabular-nums">
										{t("outputDimensions", AVATAR_OUTPUT)}
									</span>
								</div>
							</section>
						)}
					</>
				)}

				{!isPostEditor && !isSellerCoverEditor && !isProductEditor && (
					<div className="flex items-center gap-3">
						<label
							htmlFor="image-crop-zoom"
							className="shrink-0 text-xs font-semibold text-[var(--hkui-foreground-muted)]"
						>
							{usesAvatarLogoTransform ? t("safeZoom") : t("zoom")}
						</label>
						<input
							id="image-crop-zoom"
							type="range"
							min={activeMinZoom}
							max={activeMaxZoom}
							step={0.01}
							value={activeZoom}
							disabled={processing || decodeFailed}
							onChange={(event) => {
								const nextZoom = Number(event.target.value);
								if (usesAvatarLogoTransform) {
									updateAvatarLogoTransform({ scale: nextZoom });
								} else {
									setZoom(nextZoom);
								}
							}}
							className="h-11 flex-1 cursor-pointer accent-[var(--hkui-primary)] disabled:cursor-not-allowed [&::-moz-range-track]:h-1 [&::-webkit-slider-runnable-track]:h-1"
						/>
						<output
							htmlFor="image-crop-zoom"
							className="w-11 text-right text-xs text-[var(--hkui-foreground-muted)] tabular-nums"
						>
							{Math.round(activeZoom * 100)}%
						</output>
					</div>
				)}

				{!isPostEditor && surfaces.length > 0 && !decodeFailed && (
					<section className="flex flex-col gap-3 border-t border-divider pt-4">
						<span className="text-xs font-medium text-foreground-muted">
							{isSellerCoverEditor
								? t("devicePreview")
								: isProductEditor
									? t("listingPreview")
									: isAvatarEditor
										? t("avatarSizePreview")
										: t("finalArea")}
						</span>
						<div className="flex flex-wrap items-end gap-4">
							{surfaces.map((surface, i) => {
								const height = surface.size ?? 84;
								const width = Math.round(height * surface.aspect);
								const dpr = 2;
								return (
									<figure
										key={surface.label}
										className="m-0 flex max-w-full flex-col items-start gap-1.5"
									>
										<canvas
											ref={(el) => {
												previewCanvasRefs.current[i] = el;
											}}
											width={width * dpr}
											height={height * dpr}
											style={{
												width,
												height,
												...(isAvatarEditor ? TRANSPARENCY_GRID_STYLE : {}),
												boxShadow: surface.circle
													? "var(--page-crop-inset-shadow)"
													: undefined,
											}}
											className={`block h-auto max-w-full border border-divider bg-default-100 ${
												surface.circle ? "rounded-full" : "rounded-hkui-md"
											}`}
										/>
										<figcaption className="text-xs text-foreground-soft">
											{t(surface.label)}
											{isAvatarEditor ? ` · ${height}px` : ""}
										</figcaption>
									</figure>
								);
							})}
						</div>
					</section>
				)}
			</div>
		</Dialog>
	);
}

export default ImageCropDialog;
