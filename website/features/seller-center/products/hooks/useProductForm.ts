"use client";

import * as React from "react";
import { useInvalidateSellerProducts } from "@/lib/hooks/useSellerProducts";
import {
	gallerySignature,
	resolveStagedImages,
} from "@/lib/media/resolve-staged-images";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import {
	createProduct,
	fetchSellerProductEdit,
	type ImageGalleryUpdate,
	type ProductSku,
	type SellerProductDetail,
	updateProduct,
	updateProductStatus,
} from "@/lib/products/seller-repo";
import {
	applyImagesUpdate,
	draftToSubmitBody,
	emptyDraft,
	NEW_SKU_TEMPLATE,
	normaliseDraftFromApi,
	type ShelfSubmitAction,
	validateDraft,
} from "../adapters/productFormAdapter";

export interface UseProductFormArgs {
	mode: "create" | "edit";
	productId?: number | string;

	onMutated?: () => void;
	onPublishFailed?: () => void;
}

export interface UseProductFormResult {
	mode: "create" | "edit";
	draft: SellerProductDetail;
	loading: boolean;

	loadStatus: ProductLoadStatus;
	submitting: boolean;

	errors: string[];
	update(patch: Partial<SellerProductDetail>): void;
	updateSku(index: number, patch: Partial<ProductSku>): void;
	addSku(): void;
	removeSku(index: number): void;
	handleImagesChange(next: ImageGalleryUpdate): void;

	submit(action: ShelfSubmitAction): Promise<boolean>;
	unshelf(): Promise<void>;

	reload(): Promise<void>;
	clearError(): void;
}

export type ProductLoadStatus = "pending" | "ready" | "failed" | "notFound";

export function useProductForm({
	mode,
	productId,
	onMutated,
	onPublishFailed,
}: UseProductFormArgs): UseProductFormResult {
	const router = useObservedRouter("seller_product_form");
	const invalidateSellerProducts = useInvalidateSellerProducts();
	const [draft, setDraft] = React.useState<SellerProductDetail>(emptyDraft());
	const [loading, setLoading] = React.useState(mode === "edit");
	const [loadStatus, setLoadStatus] = React.useState<ProductLoadStatus>(
		mode === "edit" ? "pending" : "ready",
	);
	const [submitting, setSubmitting] = React.useState(false);
	const [errors, setErrors] = React.useState<string[]>([]);
	const submitInFlight = React.useRef(false);
	const initialImagesSig = React.useRef<string | null>(null);
	const loadDraft = React.useCallback(async () => {
		if (mode !== "edit" || !productId) return;
		setLoading(true);
		setErrors([]);
		try {
			const p = await fetchSellerProductEdit(productId);
			if (p) {
				const next = normaliseDraftFromApi({
					...emptyDraft(),
					...p,
				} as Parameters<typeof normaliseDraftFromApi>[0]);
				initialImagesSig.current = gallerySignature(next.images ?? []);
				setDraft(next);
				setLoadStatus("ready");
			} else {
				setLoadStatus("notFound");
			}
		} catch (e) {
			setLoadStatus((prev) => (prev === "ready" ? prev : "failed"));
			setErrors([e instanceof Error ? e.message : "載入失敗"]);
		} finally {
			setLoading(false);
		}
	}, [mode, productId]);

	React.useEffect(() => {
		void loadDraft();
	}, [loadDraft]);

	const update = React.useCallback((patch: Partial<SellerProductDetail>) => {
		setDraft((prev) => ({ ...prev, ...patch }));
	}, []);

	const updateSku = React.useCallback(
		(index: number, patch: Partial<ProductSku>) => {
			setDraft((prev) => ({
				...prev,
				skus: (prev.skus ?? []).map((s, i) =>
					i === index ? { ...s, ...patch } : s,
				),
			}));
		},
		[],
	);

	const addSku = React.useCallback(() => {
		setDraft((prev) => ({
			...prev,
			skus: [...(prev.skus ?? []), { ...NEW_SKU_TEMPLATE }],
		}));
	}, []);

	const removeSku = React.useCallback((index: number) => {
		setDraft((prev) => ({
			...prev,
			skus: (prev.skus ?? []).filter((_, i) => i !== index),
		}));
	}, []);

	const handleImagesChange = React.useCallback((next: ImageGalleryUpdate) => {
		setDraft((prev) => applyImagesUpdate(prev, next));
	}, []);

	const submit = React.useCallback(
		async (action: ShelfSubmitAction): Promise<boolean> => {
			if (submitInFlight.current) return false;
			if (mode === "edit" && loadStatus !== "ready") return false;
			const problems = validateDraft(draft);
			if (problems.length > 0) {
				setErrors(problems);
				return false;
			}
			submitInFlight.current = true;
			setSubmitting(true);
			setErrors([]);
			let succeeded = false;
			try {
				const galleryUnchanged =
					mode === "edit" &&
					initialImagesSig.current !== null &&
					gallerySignature(draft.images ?? []) === initialImagesSig.current;
				const images = galleryUnchanged
					? undefined
					: await resolveStagedImages(draft.images ?? []);
				const body = draftToSubmitBody(draft, undefined, {
					includeStock: true,
					...(images ? { images } : {}),
				});
				if (mode === "create") {
					await createProduct(body);
					void invalidateSellerProducts();
				} else if (productId) {
					await updateProduct(productId, body);
					if (action === "publish") {
						await updateProductStatus(productId, "4004");
					}
				}
				void invalidateSellerProducts();
				if (onMutated) {
					setSubmitting(false);
					onMutated();
				} else {
					router.push("/seller-center/products");
				}
				succeeded = true;
				return true;
			} catch (e2) {
				setErrors([e2 instanceof Error ? e2.message : "儲存失敗"]);
				setSubmitting(false);
				if (action === "publish") onPublishFailed?.();
				return false;
			} finally {
				submitInFlight.current = succeeded;
			}
		},
		[
			draft,
			loadStatus,
			mode,
			onMutated,
			onPublishFailed,
			productId,
			router,
			invalidateSellerProducts,
		],
	);

	const unshelf = React.useCallback(async () => {
		if (!productId) return;
		setSubmitting(true);
		setErrors([]);
		try {
			await updateProductStatus(productId, "4003");
			await loadDraft();
			onMutated?.();
			setSubmitting(false);
		} catch (e2) {
			setErrors([e2 instanceof Error ? e2.message : "下架失敗"]);
			setSubmitting(false);
		}
	}, [loadDraft, onMutated, productId]);

	const clearError = React.useCallback(() => setErrors([]), []);

	return {
		mode,
		draft,
		loading,
		loadStatus,
		submitting,
		errors,
		update,
		updateSku,
		addSku,
		removeSku,
		handleImagesChange,
		submit,
		unshelf,
		reload: loadDraft,
		clearError,
	};
}
