"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { ProductStatus } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { useTranslations } from "next-intl";
import * as React from "react";
import AiSparkleIcon from "@/components/shared/AiSparkleIcon";
import AppIcon from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import { BackLink } from "@/components/shared/BackLink";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { ImageCropDialog } from "@/components/ui/ImageCropDialog";
import { Textarea } from "@/components/ui/Input";
import AiImageEnhanceDialog from "@/features/seller/components/AiImageEnhanceDialog";
import { PostPublishStatus } from "@/lib/codemeta/enums";
import { actionErrorText } from "@/lib/connect/error-text";
import { formatTaipeiMonthDayTime } from "@/lib/date/taipei";
import { useResettableError } from "@/lib/hooks/useResettableError";
import { useRefreshSellerPosts } from "@/lib/hooks/useSellerPosts";
import { useMyProducts } from "@/lib/hooks/useSellerProducts";
import { useSellerSelf } from "@/lib/hooks/useSellerSelf";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { resolveCdnUrl } from "@/lib/media/cdn";
import {
	isGifMedia,
	isGifUploadFile,
	normalizeGifUploadFile,
} from "@/lib/media/gif";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import type { PostRelease } from "@/lib/posts/owner";
import { type PostTagSuggestion, suggestPostTags } from "@/lib/posts/repo";
import {
	detectPostTaggingMode,
	extractPostTags,
	POST_TAG_LIMIT,
	type PostTaggingMode,
} from "@/lib/posts/tags";
import {
	useMediaUploadRepo,
	usePostRepo,
	useSellerDataScope,
} from "@/lib/seller-data/scope";
import { highlightHashtags } from "./highlightHashtags";
import PostComposePreview from "./PostComposePreview";
import PostReleaseFields, { type ReleaseChoice } from "./PostReleaseFields";
import { showPostImageRequiredToast } from "./postImageRequirement";
import { mapProductSummaries } from "./productPickerAdapter";
import { readScheduleInput } from "./scheduleTime";

const ACTIVE_PRODUCTS = { status: ProductStatus.ACTIVE };
const PRODUCT_PICKER_SIZE = 50;

export interface PostComposeEditTarget {
	id: number | string;
	content: string;

	imageKey?: string;

	productId?: string;

	etag?: string;

	publishStatus?: string;

	scheduledPublishAt?: string;
}

export default function PostComposeClient({
	edit,
}: {
	edit?: PostComposeEditTarget;
} = {}) {
	const router = useObservedRouter("seller_post_compose");
	const scope = useSellerDataScope();
	const postRepo = usePostRepo();
	const mediaRepo = useMediaUploadRepo();
	const errorDefaults = useDefaultErrorText();
	const t = useTranslations("seller.postComposer");
	const tPosts = useTranslations("seller.posts");
	const tSchedule = useTranslations("seller.postSchedule");
	const canWrite = scope.hasCapability(Capability.POSTS_WRITE);
	const canPublish = scope.hasCapability(Capability.POSTS_PUBLISH);
	const canUpload = scope.hasCapability(Capability.MEDIA_UPLOAD);
	const canEnhance = scope.hasCapability("imageai.enhance");
	const refreshSellerPosts = useRefreshSellerPosts();
	const isEdit = edit != null;
	const [content, setContent] = React.useState(edit?.content ?? "");
	const [imageFile, setImageFile] = React.useState<File | null>(null);
	const [imagePreview, setImagePreview] = React.useState<string | null>(
		edit?.imageKey ? resolveCdnUrl(edit.imageKey) : null,
	);
	const [aiOpen, setAiOpen] = React.useState(false);
	const [pendingImage, setPendingImage] = React.useState<File | null>(null);
	const [selectedProductId, setSelectedProductId] = React.useState<
		string | null
	>(edit?.productId ?? null);

	const [submitting, setSubmitting] = React.useState(false);
	const inFlight = React.useRef(false);
	const uploaded = React.useRef<{ file: File; stagedToken: string } | null>(
		null,
	);
	const attempt = React.useRef<{ key: string; requestId: string } | null>(null);

	const [releaseChoice, setReleaseChoice] =
		React.useState<ReleaseChoice>("publish");
	const release: ReleaseChoice = canPublish ? releaseChoice : "draft";
	const [scheduledAt, setScheduledAt] = React.useState("");

	const [error, setError] = useResettableError(edit?.id ?? "new");
	const fileInputRef = React.useRef<HTMLInputElement>(null);
	const imagePickerButtonRef = React.useRef<HTMLButtonElement>(null);
	const textareaRef = React.useRef<HTMLTextAreaElement>(null);
	const [taggingMode, setTaggingMode] = React.useState<PostTaggingMode | null>(
		null,
	);
	const [tagSuggestions, setTagSuggestions] = React.useState<
		PostTagSuggestion[]
	>([]);
	const [tagSuggestionsLoading, setTagSuggestionsLoading] =
		React.useState(false);

	const { data: seller } = useSellerSelf();
	const postsHref = `${scope.workspaceBase}/posts`;
	const myProducts = useMyProducts(ACTIVE_PRODUCTS, {
		pageSize: PRODUCT_PICKER_SIZE,
	});
	const products = React.useMemo(
		() => mapProductSummaries(myProducts.products),
		[myProducts.products],
	);
	const productsLoading = myProducts.loading;

	const needsImage = edit
		? edit.publishStatus === PostPublishStatus.PUBLISHED ||
			Boolean(edit.scheduledPublishAt)
		: release !== "draft";

	React.useEffect(() => {
		return () => {
			if (imagePreview?.startsWith("blob:")) URL.revokeObjectURL(imagePreview);
		};
	}, [imagePreview]);

	const handlePickImage = () => {
		fileInputRef.current?.click();
	};

	const handleFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
		const file = event.target.files?.[0];
		event.target.value = "";
		if (!file) return;
		const isGif = isGifUploadFile(file);
		if (!file.type.startsWith("image/") && !isGif) {
			setError(t("imageTypeError"));
			return;
		}
		if (isGif) {
			setPendingImage(normalizeGifUploadFile(file));
			return;
		}
		setPendingImage(file);
	};

	const handleCroppedImage = (file: File) => {
		if (imagePreview?.startsWith("blob:")) URL.revokeObjectURL(imagePreview);
		setImageFile(file);
		setImagePreview(URL.createObjectURL(file));
		setError(null);
	};

	const handleAiApply = (enhanced: Blob) => {
		const file = new File([enhanced], `ai-${Date.now()}.jpg`, {
			type: enhanced.type || "image/jpeg",
		});
		if (imagePreview?.startsWith("blob:")) URL.revokeObjectURL(imagePreview);
		setImageFile(file);
		setImagePreview(URL.createObjectURL(file));
	};

	const handleRemoveImage = () => {
		if (imagePreview?.startsWith("blob:")) URL.revokeObjectURL(imagePreview);
		setImageFile(null);
		setImagePreview(null);
	};

	const promptForRequiredImage = React.useCallback(() => {
		showPostImageRequiredToast(
			tPosts("imageRequired"),
			t("imageRequiredDescription"),
		);
		window.requestAnimationFrame(() => imagePickerButtonRef.current?.focus());
	}, [t, tPosts]);

	const isAnimatedGifPreview = Boolean(
		imagePreview &&
			(imageFile?.type === "image/gif" ||
				isGifMedia(imageFile?.name ?? edit?.imageKey ?? imagePreview)),
	);

	const recomputeTaggingMode = React.useCallback((value: string) => {
		const textarea = textareaRef.current;
		const caret = textarea?.selectionStart ?? value.length;
		setTaggingMode(detectPostTaggingMode(value.slice(0, caret)));
	}, []);

	React.useEffect(() => {
		const mode = taggingMode;
		if (!mode) {
			setTagSuggestions([]);
			setTagSuggestionsLoading(false);
			return;
		}
		const controller = new AbortController();
		const timer = window.setTimeout(() => {
			setTagSuggestionsLoading(true);
			suggestPostTags({
				q: mode.prefix,
				mode: "prefix",
				limit: 10,
				signal: controller.signal,
			})
				.then((items) => setTagSuggestions(items))
				.catch(() => setTagSuggestions([]))
				.finally(() => setTagSuggestionsLoading(false));
		}, 180);
		return () => {
			window.clearTimeout(timer);
			controller.abort();
		};
	}, [taggingMode]);

	const handleSelectPostTag = React.useCallback(
		(name: string) => {
			const mode = taggingMode;
			if (!mode) return;
			const before = content.slice(0, mode.hashAt);
			const after = content.slice(mode.hashAt + 1 + mode.prefix.length);
			const inserted = `#${name} `;
			const next = `${before}${inserted}${after}`;
			const nextCaret = before.length + inserted.length;
			setContent(next);
			setTaggingMode(null);
			setTagSuggestions([]);
			window.requestAnimationFrame(() => {
				const textarea = textareaRef.current;
				if (!textarea) return;
				textarea.focus();
				textarea.setSelectionRange(nextCaret, nextCaret);
			});
		},
		[content, taggingMode],
	);

	const submitPost = async () => {
		if (inFlight.current || !canWrite) return;
		if (needsImage && !imagePreview) {
			promptForRequiredImage();
			return;
		}
		const trimmed = content.trim();
		if (!trimmed) {
			setError(t("bodyRequired"));
			return;
		}
		let postRelease: PostRelease = { kind: "draft" };
		if (release === "publish") postRelease = { kind: "publish" };
		if (!edit && release === "schedule") {
			const read = readScheduleInput(scheduledAt);
			if ("problem" in read) {
				setError(tSchedule(read.problem));
				return;
			}
			postRelease = { kind: "schedule", publishTime: read.time };
		}
		inFlight.current = true;
		setSubmitting(true);
		setError(null);
		try {
			let stagedToken: string | undefined;
			if (imageFile) {
				if (uploaded.current?.file !== imageFile) {
					const asset = await mediaRepo.uploadImageFile(imageFile);
					uploaded.current = {
						file: imageFile,
						stagedToken: asset.stagedToken,
					};
				}
				stagedToken = uploaded.current.stagedToken;
			}
			const fields = {
				content: trimmed,
				tags: extractPostTags(trimmed),
			};
			const removeImage = !imagePreview && Boolean(edit?.imageKey);
			const key = JSON.stringify([
				trimmed,
				selectedProductId,
				stagedToken,
				removeImage,
				postRelease,
			]);
			if (attempt.current?.key !== key) {
				attempt.current = { key, requestId: crypto.randomUUID() };
			}
			const { requestId } = attempt.current;
			if (edit) {
				await postRepo.updateSellerPost(
					edit.id,
					{
						...fields,
						newStagedToken: stagedToken,
						removeImage,
						productId: selectedProductId,
					},
					edit.etag,
					requestId,
				);
			} else {
				await postRepo.createSellerPost(
					{
						...fields,
						stagedToken,
						productId: selectedProductId ?? undefined,
						release: postRelease,
					},
					requestId,
				);
			}
		} catch (e) {
			if (ConnectError.from(e).code === Code.FailedPrecondition)
				uploaded.current = null;
			setError(actionErrorText(e, errorDefaults));
			inFlight.current = false;
			setSubmitting(false);
			return;
		}
		await refreshSellerPosts();
		router.push(postsHref);
		router.refresh();
	};

	const sellerName = seller?.store?.storeName || scope.ownerStoreName || "";
	const currentTags = React.useMemo(() => extractPostTags(content), [content]);
	const hasContent = content.trim().length > 0;
	const imageMissing = needsImage && !imagePreview;
	const selectedProduct =
		products.find((product) => product.id === selectedProductId) ?? null;
	const submitLabel = isEdit
		? t("submitEdit")
		: {
				publish: t("submitNow"),
				schedule: t("submitSchedule"),
				draft: t("submitDraft"),
			}[release];
	const scheduledRead = readScheduleInput(scheduledAt);
	const scheduledTime =
		edit?.scheduledPublishAt ??
		(!edit && release === "schedule" && "time" in scheduledRead
			? scheduledRead.time.toISOString()
			: undefined);
	const previewTime = scheduledTime
		? formatTaipeiMonthDayTime(scheduledTime)
		: (
					edit
						? edit.publishStatus === PostPublishStatus.DRAFT
						: release === "draft"
				)
			? t("previewDraft")
			: t("previewNow");
	const exactSuggestionMatch =
		taggingMode &&
		tagSuggestions.some(
			(item) =>
				item.name.toLowerCase() === taggingMode.prefix.trim().toLowerCase(),
		);
	const showCreateTag =
		Boolean(taggingMode?.prefix) &&
		!tagSuggestionsLoading &&
		!exactSuggestionMatch;

	return (
		<div className="post-compose">
			<BackLink
				fallbackHref={postsHref}
				className="inline-flex items-center gap-[var(--hkui-space-2)] text-[length:var(--hkui-text-small)] text-[var(--hkui-foreground-soft)] hover:text-[var(--hkui-foreground)] transition-colors no-underline post-compose__back"
			>
				<AppIcon name="arrow-left" size={16} />
				{t("back")}
			</BackLink>
			<SellerPageShell
				title={isEdit ? t("editTitle") : t("newTitle")}
				subtitle={
					sellerName ? t("publishingAs", { name: sellerName }) : undefined
				}
				actions={
					<Button
						type="submit"
						form="post-compose-form"
						className="post-compose__save"
						disabled={submitting || !canWrite}
						aria-disabled={imageMissing || undefined}
						aria-describedby={
							imageMissing ? "post-compose-image-requirement" : undefined
						}
						data-image-required={imageMissing || undefined}
						title={imageMissing ? tPosts("imageRequired") : undefined}
						isLoading={submitting}
						loadingLabel={t("saving")}
					>
						{submitLabel}
					</Button>
				}
			>
				<form
					id="post-compose-form"
					className="post-compose__form"
					onSubmit={(event) => {
						event.preventDefault();
						void submitPost();
					}}
				>
					<div className="post-compose__split">
						<section
							aria-label={t("imageSection")}
							className="post-compose__media-column"
						>
							<div
								className="post-compose__media"
								data-empty={imagePreview ? undefined : "true"}
							>
								{imagePreview ? (
									<AppImage
										src={imagePreview}
										alt={t("imageAlt")}
										fill
										sizes="(max-width: 768px) 100vw, 480px"
										className="post-compose__media-img"
									/>
								) : (
									<div className="post-compose__media-empty">
										<AppIcon
											name="image"
											size={72}
											title={t("imageEmptyTitle")}
										/>
									</div>
								)}
								{isAnimatedGifPreview ? (
									<span className="absolute left-3 top-3 z-[1] rounded-full bg-black/70 px-2.5 py-1 text-xs font-bold text-white backdrop-blur-sm">
										{t("gifKept")}
									</span>
								) : null}

								{imagePreview && canUpload ? (
									<button
										type="button"
										className="post-compose__media-btn post-compose__media-btn--trash"
										onClick={handleRemoveImage}
										aria-label={t("removeImage")}
									>
										<AppIcon name="delete" size={20} />
									</button>
								) : null}

								{canUpload ? (
									<button
										ref={imagePickerButtonRef}
										type="button"
										className="post-compose__media-btn post-compose__media-btn--gallery"
										onClick={handlePickImage}
										aria-label={
											imagePreview ? t("replaceImage") : t("pickImage")
										}
									>
										<AppIcon name="image" size={20} />
									</button>
								) : null}
								{imagePreview && !isAnimatedGifPreview && canEnhance ? (
									<button
										type="button"
										className="post-compose__media-btn post-compose__media-btn--ai"
										onClick={() => setAiOpen(true)}
										aria-label={t("aiEnhance")}
										title={t("aiEnhance")}
									>
										<AiSparkleIcon size={20} />
									</button>
								) : null}
								<input
									ref={fileInputRef}
									type="file"
									accept="image/*"
									className="post-compose__file-input"
									onChange={handleFileChange}
								/>
							</div>
							<p
								id="post-compose-image-requirement"
								className="post-compose__field-desc"
							>
								{needsImage ? t("imageRequiredHint") : t("imageOptionalHint")}
							</p>
						</section>

						<ImageCropDialog
							files={pendingImage ? [pendingImage] : []}
							crop="post"
							onCropped={handleCroppedImage}
							onClose={() => setPendingImage(null)}
						/>

						<AiImageEnhanceDialog
							open={aiOpen}
							category="post"
							source={imageFile}
							onApply={handleAiApply}
							onClose={() => setAiOpen(false)}
						/>

						<div className="post-compose__stack">
							<section className="post-compose__card">
								<div className="post-compose__textarea-wrap">
									<Textarea
										ref={textareaRef}
										floatingLabel
										variant="bordered"
										size="lg"
										label={t("bodyLabel")}
										value={content}
										onChange={(e) => {
											const next = e.target.value;
											setContent(next);
											recomputeTaggingMode(next);
										}}
										onKeyUp={(e) => recomputeTaggingMode(e.currentTarget.value)}
										onClick={(e) => recomputeTaggingMode(e.currentTarget.value)}
										placeholder={t("bodyPlaceholder")}
										minRows={6}
										maxLength={2000}
										renderHighlight={highlightHashtags}
									/>
									{taggingMode ? (
										<div className="post-compose__hashtag-popover">
											{tagSuggestionsLoading ? (
												<div className="post-compose__hashtag-state">
													{t("searching")}
												</div>
											) : null}
											{tagSuggestions.map((tag) => (
												<button
													key={tag.name}
													type="button"
													className="post-compose__hashtag-row"
													onClick={() => handleSelectPostTag(tag.name)}
												>
													<span>#{tag.name}</span>
													<small>
														{t("tagUses", { count: tag.postCount })}
													</small>
												</button>
											))}
											{showCreateTag ? (
												<button
													type="button"
													className="post-compose__hashtag-row"
													onClick={() =>
														handleSelectPostTag(taggingMode.prefix)
													}
												>
													<span>#{taggingMode.prefix}</span>
													<small>{t("tagCreate")}</small>
												</button>
											) : null}
										</div>
									) : null}
								</div>
								<p className="post-compose__field-desc">{t("bodyHint")}</p>
								<small className="post-compose__hint">
									{t("counter", {
										length: content.length,
										tags: currentTags.length,
										max: POST_TAG_LIMIT,
									})}
								</small>
							</section>

							<section className="post-compose__card">
								<header className="post-compose__card-head">
									<h2>{t("productTitle")}</h2>
									<p>{t("productHint")}</p>
								</header>
								{productsLoading ? (
									<div className="post-compose__products-loading">
										<span className="post-compose__skeleton post-compose__skeleton--row" />
										<span className="post-compose__skeleton post-compose__skeleton--row" />
									</div>
								) : products.length === 0 ? (
									<div className="post-compose__products-empty">
										<AppIcon name="bag" size={48} />
										<p>{t("productEmpty")}</p>
									</div>
								) : (
									<ul className="post-compose__products">
										{products.map((p) => {
											const selected = selectedProductId === p.id;
											return (
												<li key={p.id}>
													<button
														type="button"
														className="post-compose__product"
														data-selected={selected ? "true" : undefined}
														onClick={() =>
															setSelectedProductId(selected ? null : p.id)
														}
														aria-pressed={selected}
													>
														<span
															className="post-compose__product-radio"
															data-on={selected ? "true" : undefined}
															aria-hidden="true"
														>
															{selected ? (
																<AppIcon name="check" size={14} fill />
															) : null}
														</span>
														<span className="post-compose__product-thumb">
															{p.imageUrl ? (
																<AppImage
																	src={p.imageUrl}
																	width={56}
																	height={56}
																	sizes="56px"
																	alt=""
																	loading="lazy"
																/>
															) : (
																<AppIcon name="image" size={20} />
															)}
														</span>
														<span className="post-compose__product-body">
															<span className="post-compose__product-name">
																{p.name}
															</span>
															<span className="post-compose__product-prices">
																<strong>{p.price.effectiveText}</strong>
																{p.price.isOnSale ? (
																	<s>{p.price.originalText}</s>
																) : null}
															</span>
														</span>
													</button>
												</li>
											);
										})}
									</ul>
								)}
							</section>

							{isEdit ? null : (
								<PostReleaseFields
									value={release}
									canPublish={canPublish}
									scheduledAt={scheduledAt}
									onChange={setReleaseChoice}
									onScheduledAtChange={setScheduledAt}
								/>
							)}
						</div>

						<PostComposePreview
							sellerName={sellerName}
							time={previewTime}
							content={content}
							image={imagePreview}
							product={selectedProduct}
						/>
					</div>

					{error ? (
						<p className="post-compose__error" role="alert">
							{error}
						</p>
					) : null}
				</form>
			</SellerPageShell>
		</div>
	);
}
