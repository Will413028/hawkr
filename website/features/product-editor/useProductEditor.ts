"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { type SubmitError, submitError } from "@hawkr/api/connect/submit";
import {
	ProductStatus,
	type SellerProduct,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { productRoutes } from "@/features/seller-center/products/productRoutes";
import { listCategories } from "@/lib/catalog/public";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import type { ProductInput } from "@/lib/products/repo";
import { queryKeys } from "@/lib/query/keys";
import {
	useMediaUploadRepo,
	useProductRepo,
	useSellerDataScope,
	useShippingProfileRepo,
	useStorefrontRepo,
} from "@/lib/seller-data/scope";
import {
	draftFromProduct,
	type EditorIssue,
	emptyDraft,
	type ProductDraft,
	toProductInput,
	validateDraft,
} from "./model";

export type SubmitIntent = "save" | "publish" | "unpublish";

export interface EditorFailure {
	message: string | null;
	fields: Record<string, string>;
	conflict: boolean;
}

export type LoadStatus = "loading" | "ready" | "notFound" | "failed";

function signature(parts: readonly unknown[]): string {
	return JSON.stringify(parts, (_k, v) =>
		typeof v === "bigint" ? v.toString() : v,
	);
}

export function useProductEditor({
	productId,
	backHref,
}: {
	productId?: string;
	backHref: string;
}) {
	const scope = useSellerDataScope();
	const storefrontRepo = useStorefrontRepo();
	const mediaRepo = useMediaUploadRepo();
	const repo = useProductRepo();
	const queryClient = useQueryClient();
	const router = useObservedRouter("product_editor");
	const defaults = useDefaultErrorText();

	const canWrite = scope.hasCapability(Capability.PRODUCTS_WRITE);
	const canPublish = scope.hasCapability(Capability.PRODUCTS_PUBLISH);
	const canEnhanceImages = scope.hasCapability("imageai.enhance");

	const detailKey = React.useMemo(
		() => scope.keys.products({ detail: productId ?? null }),
		[scope, productId],
	);
	const detail = useQuery({
		queryKey: detailKey,
		queryFn: ({ signal }) => repo.get(productId ?? "", { signal }),
		enabled: productId !== undefined,
		staleTime: 0,
		gcTime: 0,
		retry: false,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
	});
	const storeCurrency = useQuery({
		queryKey: [...scope.keys.storefront(), "currency"],
		queryFn: async () => {
			const res = await storefrontRepo.fetchMyStore();
			return res.store?.currencyCode ?? "";
		},
		enabled: productId === undefined,
		staleTime: 5 * 60 * 1000,
		retry: false,
	});
	const categories = useQuery({
		queryKey: queryKeys.categories.publicTree(),
		queryFn: ({ signal }) => listCategories({ signal }),
		staleTime: 5 * 60 * 1000,
	});

	const shippingProfileRepo = useShippingProfileRepo();
	const shippingProfiles = useQuery({
		queryKey: scope.keys.products({ shippingProfiles: true }),
		queryFn: () => shippingProfileRepo.list(),
		staleTime: 0,
	});

	const [product, setProduct] = React.useState<SellerProduct | null>(null);
	const [draft, setDraft] = React.useState<ProductDraft>(emptyDraft);
	const [issues, setIssues] = React.useState<EditorIssue[]>([]);
	const [failure, setFailure] = React.useState<EditorFailure | null>(null);
	const [submitting, setSubmitting] = React.useState<SubmitIntent | null>(null);
	const seededFor = React.useRef<string | null>(null);
	const reseedRequested = React.useRef(false);
	const [uploads, setUploads] = React.useState<ReadonlySet<string>>(
		() => new Set(),
	);
	const uploading = uploads.size > 0;
	const reportUpload = React.useCallback((id: string, busy: boolean) => {
		setUploads((prev) => {
			if (prev.has(id) === busy) return prev;
			const next = new Set(prev);
			if (busy) next.add(id);
			else next.delete(id);
			return next;
		});
	}, []);
	const requestIds = React.useRef(new Map<string, string>());
	const keepDraftOnLoad = React.useRef(false);

	React.useEffect(() => {
		const loaded = detail.data;
		if (!loaded) return;
		if (seededFor.current === loaded.id && !reseedRequested.current) return;
		seededFor.current = loaded.id;
		reseedRequested.current = false;
		setProduct(loaded);
		if (keepDraftOnLoad.current) {
			keepDraftOnLoad.current = false;
			setFailure(null);
			return;
		}
		setDraft(draftFromProduct(loaded));
		setIssues([]);
		setFailure(null);
	}, [detail.data]);

	const currency: string | undefined =
		productId === undefined
			? storeCurrency.data || undefined
			: product?.skus.find((s) => s.price)?.price?.currencyCode;

	const loadStatus: LoadStatus = (() => {
		if (productId === undefined) {
			if (storeCurrency.isPending) return "loading";
			return storeCurrency.data ? "ready" : "failed";
		}
		if (product) return "ready";
		if (detail.isError) {
			const err = ConnectError.from(detail.error);
			return err.code === Code.NotFound ? "notFound" : "failed";
		}
		return "loading";
	})();

	const update = React.useCallback(
		(
			patch:
				| Partial<ProductDraft>
				| ((prev: ProductDraft) => Partial<ProductDraft>),
		) => {
			setDraft((prev) => ({
				...prev,
				...(typeof patch === "function" ? patch(prev) : patch),
			}));
			setFailure(null);
		},
		[],
	);

	const idFor = (sig: string): string => {
		const known = requestIds.current.get(sig);
		if (known) return known;
		const fresh = crypto.randomUUID();
		requestIds.current.set(sig, fresh);
		return fresh;
	};

	const reload = React.useCallback(async () => {
		if (productId === undefined) {
			await storeCurrency.refetch();
			return;
		}
		reseedRequested.current = true;
		const fresh = await detail.refetch();
		if (!fresh.data) reseedRequested.current = false;
	}, [detail, productId, storeCurrency]);

	const keepMine = React.useCallback(async () => {
		if (productId === undefined) return;
		keepDraftOnLoad.current = true;
		reseedRequested.current = true;
		const fresh = await detail.refetch();
		if (!fresh.data) {
			keepDraftOnLoad.current = false;
			reseedRequested.current = false;
		}
	}, [detail, productId]);

	const toFailure = (err: unknown): EditorFailure => {
		const e: SubmitError = submitError(err, defaults);
		if (e.kind === "conflict") {
			return { message: null, fields: {}, conflict: true };
		}
		if (e.kind === "fields") {
			return {
				message: e.message ?? null,
				fields: e.fields,
				conflict: false,
			};
		}
		return { message: e.message, fields: {}, conflict: false };
	};

	const persist = async (input: ProductInput): Promise<SellerProduct> => {
		if (product) {
			const sig = signature(["update", product.id, product.etag, input]);
			const saved = await repo.update(
				product.id,
				product.etag,
				input,
				idFor(sig),
			);
			requestIds.current.delete(sig);
			return saved;
		}
		const sig = signature(["create", input]);
		const saved = await repo.create(input, idFor(sig));
		requestIds.current.delete(sig);
		return saved;
	};

	const changeStatus = async (
		target: SellerProduct,
		status: ProductStatus,
	): Promise<SellerProduct> => {
		const sig = signature(["status", target.id, target.etag, status]);
		const next = await repo.setStatus(
			target.id,
			status,
			target.etag,
			idFor(sig),
		);
		requestIds.current.delete(sig);
		return next;
	};

	const submit = async (intent: SubmitIntent): Promise<boolean> => {
		if (submitting || uploading || !canWrite) return false;
		if (intent === "publish" && !canPublish) return false;
		if (intent === "unpublish" && !canPublish) return false;
		setFailure(null);

		if (intent === "unpublish") {
			if (!product || currency === undefined) return false;
			const dirty =
				signature([toProductInput(draft, currency)]) !==
				signature([toProductInput(draftFromProduct(product), currency)]);
			if (dirty) {
				const blocking = validateDraft(draft, { active: true });
				setIssues(blocking);
				if (blocking.length > 0) return false;
			}
			setSubmitting(intent);
			try {
				let target = product;
				if (dirty) {
					target = await persist(toProductInput(draft, currency));
					setProduct(target);
				}
				await changeStatus(target, ProductStatus.ARCHIVED);
				await queryClient.invalidateQueries({
					queryKey: scope.keys.products(),
				});
				router.push(backHref);
				return true;
			} catch (err) {
				setFailure(toFailure(err));
				return false;
			} finally {
				setSubmitting(null);
			}
		}

		const found = validateDraft(draft, {
			active: intent === "publish" || product?.status === ProductStatus.ACTIVE,
		});
		setIssues(found);
		if (found.length > 0) return false;
		if (currency === undefined) return false;

		setSubmitting(intent);
		let saved = product;
		try {
			saved = await persist(toProductInput(draft, currency));
			setProduct(saved);
			if (intent === "publish" && saved.status !== ProductStatus.ACTIVE) {
				const created = saved;
				try {
					saved = await changeStatus(created, ProductStatus.ACTIVE);
				} catch (err) {
					if (productId === undefined) {
						router.replace(productRoutes(scope).editHref(created.id));
						return false;
					}
					throw err;
				}
				setProduct(saved);
			}
			await queryClient.invalidateQueries({ queryKey: scope.keys.products() });
			router.push(backHref);
			return true;
		} catch (err) {
			setFailure(toFailure(err));
			return false;
		} finally {
			setSubmitting(null);
		}
	};

	return {
		draft,
		update,
		product,
		issues,
		failure,
		submitting,
		uploading,
		reportUpload,
		loadStatus,
		reload,
		keepMine,
		submit,
		canWrite,
		canPublish,
		canEnhanceImages,
		categories: categories.data ?? [],
		categoriesFailed: categories.isError,
		shippingProfiles: shippingProfiles.data ?? [],
		shippingProfilesFailed: shippingProfiles.isError,
		upload: mediaRepo.uploadImageFile,
	};
}
