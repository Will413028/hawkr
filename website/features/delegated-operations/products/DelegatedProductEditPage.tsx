"use client";

import { useQuery } from "@tanstack/react-query";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Dropdown } from "@/components/ui";
import Button from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import DescriptionEditor from "@/features/seller/components/DescriptionEditor";
import ShelfStatusControl, {
	resolveShelfState,
} from "@/features/seller-center/components/ShelfStatusControl";
import { ApiClientError } from "@/lib/api/client";
import type { DelegatedMutationMeta } from "@/lib/api/delegated";
import {
	PRODUCT_STATUS_LABEL,
	SHIPPING_METHOD_LABEL,
} from "@/lib/codemeta/enums";
import { takePickedFiles } from "@/lib/media/pick-files";
import {
	type CategoryNode,
	categoryDropdownItems,
	fetchPublicCategoryTree,
	findCategoryPath,
	type ProductDescription,
} from "@/lib/products/seller-repo";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import DelegatedAreaUnauthorized from "../components/DelegatedAreaUnauthorized";
import { shelfStatusChange, targetStoreLabel } from "../confirm-content";
import {
	classifyDelegatedLoadFailure,
	type DelegatedLoadFailureKind,
	delegatedProductLoadFailureCopy,
} from "../load-failure";
import { useDelegatedSession } from "../state/DelegatedSessionContext";
import {
	type DelegatedProductFormDraft,
	type DelegatedSkuDraft,
	draftFromDetail,
	keepMyEdits,
} from "./conflict";
import {
	buildProductChanges,
	buildProductPatch,
	type ImageDraft,
	imageDraftsOf,
	unitText,
} from "./edit-patch";
import {
	createDelegatedProductEditRepo,
	type DelegatedProductDetail,
} from "./repo";

const NAME_MAX = 255;

const IMAGE_MAX = 10;

type SkuDraft = DelegatedSkuDraft;

export default function DelegatedProductEditPage({
	productId,
}: {
	productId: string;
}) {
	const scope = useSellerDataScope();
	const { summary, hasCapability } = useDelegatedSession();
	const storeId = scope.ownerStoreId ?? summary?.target.storeId ?? "";
	const targetStore = targetStoreLabel(summary?.target.storeName, storeId);
	const repo = React.useMemo(
		() => createDelegatedProductEditRepo(storeId),
		[storeId],
	);
	const canWrite = hasCapability("products.write");
	const canPublish = hasCapability("products.publish");
	const productsHref = `/adm/${encodeURIComponent(storeId)}/products`;

	const [detail, setDetail] = React.useState<DelegatedProductDetail | null>(
		null,
	);
	const [loading, setLoading] = React.useState(true);
	const [error, setError] = React.useState<string | null>(null);

	const [loadFailure, setLoadFailure] =
		React.useState<DelegatedLoadFailureKind | null>(null);
	const [conflict, setConflict] = React.useState(false);
	const [submitting, setSubmitting] = React.useState(false);
	const [uploading, setUploading] = React.useState(false);

	const [name, setName] = React.useState("");
	const [categoryId, setCategoryId] = React.useState("");
	const [origin, setOrigin] = React.useState("");
	const [description, setDescription] = React.useState<ProductDescription>({
		version: "1.0",
		blocks: [],
	});
	const [images, setImages] = React.useState<ImageDraft[]>([]);
	const [skuDrafts, setSkuDrafts] = React.useState<Record<string, SkuDraft>>(
		{},
	);
	const fileInputRef = React.useRef<HTMLInputElement>(null);

	const categoryQuery = useQuery({
		queryKey: ["categories", "tree", "public"],
		queryFn: fetchPublicCategoryTree,
		staleTime: 60 * 60 * 1000,
	});
	const tree: CategoryNode[] = React.useMemo(
		() => categoryQuery.data ?? [],
		[categoryQuery.data],
	);
	const [path, setPath] = React.useState<[string, string, string]>([
		"",
		"",
		"",
	]);

	const hydrate = React.useCallback(
		(next: DelegatedProductDetail, draft?: DelegatedProductFormDraft) => {
			const view = draft ?? draftFromDetail(next);
			setDetail(next);
			setName(view.name);
			setCategoryId(view.categoryId);
			setOrigin(view.origin);
			setDescription(view.description);
			setImages(imageDraftsOf(next));
			setSkuDrafts(view.skus);
			setConflict(false);
		},
		[],
	);

	React.useEffect(() => {
		const found = findCategoryPath(tree, categoryId);
		if (found[0]) setPath(found);
	}, [tree, categoryId]);

	const l2Options =
		tree.find((node) => String(node.id) === path[0])?.children ?? [];
	const l3Options =
		l2Options.find((node) => String(node.id) === path[1])?.children ?? [];

	const load = React.useCallback(async () => {
		setLoading(true);
		setError(null);
		setLoadFailure(null);
		try {
			hydrate(await repo.detail(productId));
		} catch (e) {
			setLoadFailure(classifyDelegatedLoadFailure(e));
			setError(e instanceof Error ? e.message : "載入商品失敗");
		} finally {
			setLoading(false);
		}
	}, [hydrate, productId, repo]);

	const keepMine = React.useCallback(async () => {
		setError(null);
		try {
			const latest = await repo.detail(productId);
			hydrate(
				latest,
				keepMyEdits(latest, {
					name,
					categoryId,
					origin,
					description,
					skus: skuDrafts,
				}),
			);
		} catch (e) {
			setError(e instanceof Error ? e.message : "載入商品失敗");
		}
	}, [
		categoryId,
		description,
		hydrate,
		name,
		origin,
		productId,
		repo,
		skuDrafts,
	]);

	React.useEffect(() => {
		void load();
	}, [load]);

	const form = React.useMemo(
		() => ({
			name,
			categoryId,
			origin,
			description,
			images,
			skus: skuDrafts,
		}),
		[categoryId, description, images, name, origin, skuDrafts],
	);

	const patch = React.useMemo(
		() => (detail ? buildProductPatch(detail, form) : {}),
		[detail, form],
	);

	const dirty = Object.keys(patch).length > 0;

	const categoryNameOf = React.useCallback(
		(id: string) => {
			for (const l1 of tree) {
				for (const l2 of l1.children ?? []) {
					for (const l3 of l2.children ?? []) {
						if (String(l3.id) === id) return l3.name;
					}
				}
			}
			return "";
		},
		[tree],
	);

	const changes = React.useMemo(
		() =>
			detail ? buildProductChanges(detail, form, patch, categoryNameOf) : [],
		[categoryNameOf, detail, form, patch],
	);

	const handleFailure = React.useCallback((e: unknown) => {
		if (e instanceof ApiClientError && e.code === 9266) {
			setConflict(true);
			setError(null);
			return;
		}
		setError(e instanceof Error ? e.message : "操作失敗");
	}, []);

	const handleSave = async () => {
		if (!detail || !dirty) return;
		const decision = await scope.confirmMutation({
			title: "檢視變更並儲存",
			intent: `以 ADM 身分替「${targetStore}」編輯「${detail.name || "未命名商品"}」`,
			hint: "請確認以下變更內容無誤後儲存。",
			reasonPlaceholder: "例：協助修正商品說明與售價",
			changes,
			expectedVersion: detail.version,
			confirmLabel: "確認儲存",
		});
		if (!decision.ok || !decision.meta) return;
		setSubmitting(true);
		setError(null);
		try {
			await repo.update(productId, patch, {
				...decision.meta,
				expectedVersion: detail.version,
			} satisfies DelegatedMutationMeta);
			hydrate(await repo.detail(productId));
		} catch (e) {
			handleFailure(e);
		} finally {
			setSubmitting(false);
		}
	};

	const handleShelf = async (target: "4003" | "4004") => {
		if (!detail) return;
		const publish = target === "4004";
		const decision = await scope.confirmMutation({
			title: publish ? "檢視變更並上架" : "檢視變更並下架",
			intent: `以 ADM 身分替「${targetStore}」${publish ? "上架" : "下架"}「${
				detail.name || "未命名商品"
			}」`,
			changes: [shelfStatusChange(detail, target)],
			hint: `這是與內容修改分開的一次寫入，會另外產生一筆代行紀錄。`,
			reasonPlaceholder: publish
				? "例：協助完成新品上架"
				: "例：依賣家來信暫停販售",
			expectedVersion: detail.version,
			confirmLabel: publish ? "確認上架" : "確認下架",
		});
		if (!decision.ok || !decision.meta) return;
		setSubmitting(true);
		setError(null);
		try {
			await scope.repos.products.updateProductStatus(productId, target, {
				...decision.meta,
				expectedVersion: detail.version,
			} satisfies DelegatedMutationMeta);
			hydrate(await repo.detail(productId));
		} catch (e) {
			handleFailure(e);
		} finally {
			setSubmitting(false);
		}
	};

	const handlePickImages = async (files: File[]) => {
		if (files.length === 0) return;
		const room = IMAGE_MAX - images.length;
		if (room <= 0) {
			setError(`商品圖片最多 ${IMAGE_MAX} 張。`);
			return;
		}
		setUploading(true);
		setError(null);
		try {
			const picked = files.slice(0, room);
			for (const file of picked) {
				const asset = await scope.repos.media.uploadImageFile(file);
				setImages((prev) => [
					...prev,
					{
						key: asset.stagedToken,
						stagedToken: asset.stagedToken,
						previewUrl: asset.previewUrl,
					},
				]);
			}
		} catch (e) {
			setError(e instanceof Error ? e.message : "圖片上傳失敗");
		} finally {
			setUploading(false);
		}
	};

	if (loading) {
		return (
			<section className="adm-panel" aria-busy="true">
				<p className="adm-panel__hint" role="status">
					正在載入商品…
				</p>
			</section>
		);
	}

	if (!detail) {
		if (loadFailure === "denied") {
			return (
				<DelegatedAreaUnauthorized
					reason="本次工作階段沒有核發商品讀取權限，因此看不到這個商品的內容。需要處理請返回 ADM 重新建立工作階段。"
					backHref={productsHref}
					backLabel="返回商品管理"
				/>
			);
		}
		const failure = delegatedProductLoadFailureCopy(loadFailure ?? "temporary");
		return (
			<section className="adm-panel">
				<h1 className="adm-panel__title">{failure.title}</h1>

				<p className="adm-panel__hint">{failure.hint}</p>
				{failure.retryable ? (
					<button
						type="button"
						className="adm-blocked__link cursor-pointer border-0"
						onClick={() => void load()}
					>
						重新載入
					</button>
				) : null}
				<Link
					href={productsHref}
					data-hkui-button=""
					className="adm-blocked__link"
				>
					返回商品管理
				</Link>
			</section>
		);
	}

	const shelfState = resolveShelfState(detail.status);

	const contentLocked = shelfState === "active";
	const editable = canWrite && !contentLocked;
	const statusLabel = detail.statusLabel || PRODUCT_STATUS_LABEL[detail.status];

	return (
		<>
			<SellerPageShell
				className="adm-product-edit"
				title="編輯商品"
				subtitle={`商品管理 / ${detail.name || "未命名商品"}`}
				actions={
					<>
						<Link
							href={`${productsHref}/${encodeURIComponent(productId)}/preview`}
							className="seller-orders__btn"
						>
							<AppIcon name="preview" size={16} />
							買家視角預覽
						</Link>
						<ShelfStatusControl
							status={detail.status}
							statusLabel={statusLabel}
						/>
					</>
				}
			>
				{conflict ? (
					<div className="adm-conflict" role="alert">
						<div className="adm-conflict__text">
							<strong>這個商品已被更新（版本衝突）</strong>
							<span>
								{
									"賣家本人或另一位管理員在這段期間改過它，系統不會覆寫較新的內容。你可以整份改用最新版本，或保留剛才填的內容、以最新版本為基底再檢視一次差異。"
								}
							</span>
						</div>

						<div className="adm-conflict__actions">
							<Button
								type="button"
								variant="bordered"
								className="adm-quiet-button"
								onClick={() => void load()}
								disabled={submitting}
							>
								重新載入最新版本
							</Button>
							<Button
								type="button"
								color="primary"
								onClick={() => void keepMine()}
								disabled={submitting}
							>
								複製我的內容
							</Button>
						</div>
					</div>
				) : null}

				{contentLocked ? (
					<div className="adm-product-edit__locked" role="note">
						<AppIcon name="lock" size={16} />

						<span>
							{
								"上架中的商品內容不可編輯（後端規則 3019）。請先按「檢視變更並下架」，修改後再上架 —— 上下架與內容修改本來就是分開的兩次寫入。"
							}
						</span>
					</div>
				) : null}

				{error ? (
					<p className="adm-product-edit__error" role="alert">
						{error}
					</p>
				) : null}

				<div className="adm-product-edit__grid">
					<div className="adm-product-edit__col">
						<section className="seller-card adm-product-edit__card">
							<header className="adm-product-edit__card-head">
								<h2>基本資訊</h2>
								<p>買家最先看到的商品名稱與描述。</p>
							</header>
							<Input
								variant="bordered"
								size="lg"
								label="商品名稱"
								isRequired
								value={name}
								onChange={(e) => setName(e.target.value.slice(0, NAME_MAX))}
								maxLength={NAME_MAX}
								disabled={!editable}
								description={`${name.length} / ${NAME_MAX} 字`}
							/>
							<div className="adm-product-edit__field">
								<span className="adm-product-edit__label">商品描述</span>
								<DescriptionEditor
									value={description}
									onChange={setDescription}
								/>
							</div>
						</section>

						<section className="seller-card adm-product-edit__card">
							<header className="adm-product-edit__card-head">
								<h2>商品圖片</h2>
								<p>
									最多 {IMAGE_MAX} 張，第一張是商品卡的封面。移除後儲存即生效。
								</p>
							</header>
							<ul className="adm-product-edit__images">
								{images.map((image) => (
									<li key={image.key}>
										{/* biome-ignore lint/performance/noImgElement: 代行的圖片來源是 CDN 上的動態 objectKey。 */}
										<img src={image.previewUrl} alt="" loading="lazy" />
										{editable ? (
											<button
												type="button"
												aria-label="移除這張圖片"
												onClick={() =>
													setImages((prev) =>
														prev.filter((item) => item.key !== image.key),
													)
												}
											>
												<AppIcon name="delete" size={16} />
											</button>
										) : null}
									</li>
								))}
								{editable && images.length < IMAGE_MAX ? (
									<li className="adm-product-edit__image-add">
										<Button
											type="button"
											variant="light"
											className="adm-quiet-button"
											onClick={() => fileInputRef.current?.click()}
											disabled={uploading}
											isLoading={uploading}
											loadingLabel="上傳圖片"
										>
											<AppIcon name="image" size={22} />
											<span>新增圖片</span>
										</Button>
									</li>
								) : null}
							</ul>
							<input
								ref={fileInputRef}
								type="file"
								accept="image/*"
								multiple
								className="hidden"
								onChange={(e) => {
									void handlePickImages(takePickedFiles(e.target));
								}}
							/>
						</section>

						<section className="seller-card adm-product-edit__card">
							<header className="adm-product-edit__card-head">
								<h2>分類與產地</h2>
								<p>
									分類需選到最後一層。代行工作階段只能選既有分類，不能新增分類。
								</p>
							</header>
							<div className="adm-product-create__categories">
								<Dropdown
									label="商品分類"
									placeholder="選擇分類"
									variant="bordered"
									size="lg"
									floatingLabel
									searchable
									noResultsLabel="找不到符合的分類"
									value={path[0] || undefined}
									onChange={(id: string) => {
										setCategoryId("");
										setPath([id, "", ""]);
									}}
									items={categoryDropdownItems(tree)}
									disabled={!editable}
								/>
								<Dropdown
									label="子分類"
									placeholder="選擇子分類"
									variant="bordered"
									size="lg"
									floatingLabel
									searchable
									noResultsLabel="找不到符合的子分類"
									value={path[1] || undefined}
									onChange={(id: string) => {
										setCategoryId("");
										setPath([path[0], id, ""]);
									}}
									items={categoryDropdownItems(l2Options)}
									disabled={!editable || !path[0] || l2Options.length === 0}
								/>
								<Dropdown
									label="細分類"
									placeholder="選擇細分類"
									variant="bordered"
									size="lg"
									floatingLabel
									searchable
									noResultsLabel="找不到符合的細分類"
									value={path[2] || undefined}
									onChange={(id: string) => {
										setCategoryId(id);
										setPath([path[0], path[1], id]);
									}}
									items={categoryDropdownItems(l3Options)}
									disabled={!editable || !path[1] || l3Options.length === 0}
								/>
							</div>
							{categoryQuery.isError ? (
								<p className="adm-product-edit__error" role="alert">
									分類暫時無法載入，請稍後再試。目前分類為「
									{detail.categoryName || detail.categoryId || "未設定"}
									」，未改動時不會送出。
								</p>
							) : null}
							{path[0] !== "" && categoryId === "" ? (
								<p className="adm-product-edit__note" role="status">
									分類尚未選到最後一層，本次不會變更商品分類。
								</p>
							) : null}
							<Input
								variant="bordered"
								size="lg"
								label="產地"
								value={origin}
								onChange={(e) => setOrigin(e.target.value)}
								maxLength={100}
								disabled={!editable}
								placeholder="例：台灣 梨山"
							/>
						</section>
					</div>

					<div className="adm-product-edit__col adm-product-edit__col--side">
						<section className="seller-card adm-product-edit__card">
							<header className="adm-product-edit__card-head">
								<h2>售價與庫存</h2>
								<p>庫存會影響買家可購買的數量。</p>
							</header>
							{detail.skus.map((sku) => {
								const draft = skuDrafts[sku.skuId];
								if (!draft) return null;
								const patchSku = (next: Partial<SkuDraft>) =>
									setSkuDrafts((prev) => ({
										...prev,
										[sku.skuId]: { ...prev[sku.skuId], ...next },
									}));
								return (
									<div key={sku.skuId} className="adm-product-edit__sku">
										<Input
											variant="bordered"
											size="lg"
											label="規格名稱"
											value={draft.spec}
											onChange={(e) => patchSku({ spec: e.target.value })}
											maxLength={100}
											disabled={!editable}
										/>
										<Input
											variant="bordered"
											size="lg"
											label="售價"
											inputMode="numeric"
											value={draft.price}
											onChange={(e) => patchSku({ price: e.target.value })}
											disabled={!editable}
											startContent={
												<span className="adm-product-edit__affix">NT$</span>
											}
										/>
										<Input
											variant="bordered"
											size="lg"
											label="特價"
											inputMode="numeric"
											value={draft.salePrice}
											onChange={(e) => patchSku({ salePrice: e.target.value })}
											disabled={!editable}
											description="留空代表沒有進行中的特價"
											startContent={
												<span className="adm-product-edit__affix">NT$</span>
											}
										/>
										<Input
											variant="bordered"
											size="lg"
											label="庫存數量"
											inputMode="numeric"
											value={draft.stockQty}
											onChange={(e) => patchSku({ stockQty: e.target.value })}
											disabled={!editable}
											endContent={
												<span className="adm-product-edit__affix">
													單位：{unitText(sku.unit)}
												</span>
											}
										/>
									</div>
								);
							})}
						</section>

						<section className="seller-card adm-product-edit__card">
							<header className="adm-product-edit__card-head">
								<h2>規格與運送</h2>
								<p>淨重、尺寸與配送方式由賣家本人維護。</p>
							</header>
							{detail.skus.map((sku) => (
								<dl key={sku.skuId} className="adm-product-edit__facts">
									<div>
										<dt>{sku.spec || "規格"}</dt>
										<dd>
											淨重 {sku.weight || "—"}・{sku.lengthCm || "—"} ×{" "}
											{sku.widthCm || "—"} × {sku.heightCm || "—"} cm
										</dd>
									</div>
									<div>
										<dt>配送方式</dt>
										<dd>
											{sku.shippingMethods.length === 0
												? "—"
												: [
														...new Set(
															sku.shippingMethods.map(
																(method) =>
																	SHIPPING_METHOD_LABEL[method.type] ??
																	method.type,
															),
														),
													].join("、")}
										</dd>
									</div>
								</dl>
							))}
						</section>

						<section className="seller-card adm-product-edit__card">
							<header className="adm-product-edit__card-head">
								<h2>發布狀態</h2>
								<p>
									{shelfState === "active"
										? "此商品目前顯示在商店頁面。"
										: "此商品目前不會在商店頁面顯示。"}
								</p>
							</header>
							<div className="adm-product-edit__status">
								<ShelfStatusControl
									status={detail.status}
									statusLabel={statusLabel}
								/>

								{canPublish && shelfState !== "review" ? (
									<Button
										type="button"
										variant={shelfState === "active" ? "bordered" : undefined}
										disabled={submitting}
										onClick={() =>
											void handleShelf(
												shelfState === "active" ? "4003" : "4004",
											)
										}
									>
										{shelfState === "active"
											? "檢視變更並下架"
											: "檢視變更並上架"}
									</Button>
								) : null}
							</div>
							<p className="adm-product-edit__version">
								<span>目前版本</span>
								<strong>{detail.version}</strong>
							</p>
						</section>
					</div>
				</div>
			</SellerPageShell>

			<div className="adm-product-edit__bar" role="toolbar">
				<span className="adm-product-edit__bar-hint">
					<AppIcon name="shield" size={16} />
					操作行為仍為 ADM；所有寫入將綁定本次 Operation Session
				</span>
				<span className="adm-product-edit__bar-actions">
					<Button
						href={productsHref}
						variant="bordered"
						className="adm-quiet-button"
						disabled={submitting}
					>
						返回
					</Button>
					{canWrite ? (
						<Button
							type="button"
							disabled={!dirty || submitting || uploading}
							isLoading={submitting}
							loadingLabel="正在寫入代行紀錄"
							onClick={() => void handleSave()}
						>
							檢視變更並儲存
						</Button>
					) : null}
				</span>
			</div>
		</>
	);
}
