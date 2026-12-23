"use client";

import type { SellerProduct } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { catalogProductStatus } from "@hawkr/ui-text/keys";
import { useQuery } from "@tanstack/react-query";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Avatar from "@/components/shared/Avatar";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import ProductDetailLayout from "@/features/product/ProductDetailLayout";
import { productRoutes } from "@/features/seller-center/products/productRoutes";
import { addressLineOf } from "@/lib/addresses/postal";
import { listCategories } from "@/lib/catalog/public";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import { type MyStore, storeImageUrls } from "@/lib/seller/store";
import { townLocation } from "@/lib/seller/store-form";
import { sellerProductPreviewView } from "@/lib/seller/storefront-preview";
import {
	useProductRepo,
	useSellerDataScope,
	useStorefrontRepo,
} from "@/lib/seller-data/scope";
import DelegatedAreaUnauthorized from "../components/DelegatedAreaUnauthorized";
import {
	classifyDelegatedLoadFailure,
	type DelegatedLoadFailureKind,
	delegatedProductLoadFailureCopy,
} from "../load-failure";
import { useDelegatedSession } from "../state/DelegatedSessionContext";

export default function DelegatedProductPreviewPage({
	productId,
}: {
	productId: string;
}) {
	const scope = useSellerDataScope();
	const storefrontRepo = useStorefrontRepo();
	const { summary, hasCapability, sessionId } = useDelegatedSession();
	const storeId = scope.ownerStoreId ?? summary?.target.storeId ?? "";
	const canRead = hasCapability(Capability.PRODUCTS_READ);
	const productsHref = `/adm/${encodeURIComponent(sessionId)}/products`;
	const editHref = productRoutes(scope).editHref(productId);
	const repo = useProductRepo();
	const ut = useUiText();
	const categories = useQuery({
		queryKey: queryKeys.categories.publicTree(),
		queryFn: ({ signal }) => listCategories({ signal }),
		staleTime: 5 * 60 * 1000,
	});

	const [detail, setDetail] = React.useState<SellerProduct | null>(null);
	const [storefront, setStorefront] = React.useState<MyStore | null>(null);
	const [loading, setLoading] = React.useState(true);
	const [loadFailure, setLoadFailure] =
		React.useState<DelegatedLoadFailureKind | null>(null);

	const load = React.useCallback(async () => {
		setLoading(true);
		setLoadFailure(null);
		try {
			setDetail(await repo.get(productId));
		} catch (e) {
			setLoadFailure(classifyDelegatedLoadFailure(e));
		} finally {
			setLoading(false);
		}
	}, [productId, repo]);

	React.useEffect(() => {
		void load();
	}, [load]);

	React.useEffect(() => {
		if (!storeId || !hasCapability(Capability.STOREFRONT_READ)) return;
		let cancelled = false;
		void (async () => {
			try {
				const self = await storefrontRepo.fetchMyStore();
				if (!cancelled) setStorefront(self);
			} catch {}
		})();
		return () => {
			cancelled = true;
		};
	}, [hasCapability, storefrontRepo, storeId]);

	if (!canRead) {
		return (
			<DelegatedAreaUnauthorized
				reason="本次工作階段沒有核發商品讀取權限，因此看不到這個商品的買家視角預覽。需要處理請返回 ADM 重新建立工作階段。"
				backHref={productsHref}
				backLabel="返回商品管理"
			/>
		);
	}

	if (loading) {
		return (
			<section className="adm-panel" aria-busy="true">
				<p className="adm-panel__hint" role="status">
					正在載入預覽…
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

	const seller = previewSellerView(storefront);
	const view = sellerProductPreviewView(detail, categories.data ?? [], {
		id: storeId,
		storeCode: "",
		name: seller?.storeName ?? "",
		location: [seller?.city, seller?.district].filter(Boolean).join(""),
	});
	const statusLabel =
		optionalText(ut, catalogProductStatus(detail.status)) ?? "";

	return (
		<SellerPageShell
			className="adm-product-preview"
			title="買家視角預覽"
			subtitle={`商品管理 / ${detail.title || "未命名商品"}（目前狀態：${statusLabel}）`}
			actions={
				<Link href={editHref} className="seller-orders__btn">
					<AppIcon name="edit" size={16} />
					返回編輯
				</Link>
			}
		>
			<p className="adm-panel__hint" role="note">
				{
					"這是依商品目前已儲存的內容算出來的買家視角。買家實際看得到這一頁，要等商品上架之後；評價與評分來自買家端，預覽一律顯示「尚無評價」。"
				}
			</p>
			<ProductDetailLayout
				previewMode
				productId={detail.id}
				view={view}
				seller={seller}
				sellerStats={null}
				reviews={[]}
				reviewTotal={detail.reviewCount}
				sellerIntroSlot={<PreviewSellerCard seller={seller} />}
			/>
		</SellerPageShell>
	);
}

interface PreviewSellerView {
	storeId: string;
	storeName: string;
	description: string;
	prize: string;
	contactPhone: string;
	city: string;
	district: string;
	addressLine: string;
	websiteUrl: string;
	logoUrl: string | undefined;
	coverUrl: string | undefined;
}

function previewSellerView(my: MyStore | null): PreviewSellerView | null {
	const store = my?.store;
	if (!store) return null;
	const location = townLocation(store.address?.locality ?? "");
	const images = storeImageUrls(store);
	return {
		storeId: store.id,
		storeName: store.storeName,
		description: store.description,
		prize: store.prize,
		contactPhone: store.contactPhone,
		city: location.county,
		district: location.town,
		addressLine: addressLineOf(store.address),
		websiteUrl: store.websiteUrl,
		logoUrl: images.logoUrl,
		coverUrl: images.coverUrl,
	};
}

function PreviewSellerCard({ seller }: { seller: PreviewSellerView | null }) {
	const name = seller?.storeName ?? "";
	const location = [seller?.city, seller?.district].filter(Boolean).join(" ");
	return (
		<aside
			className="flex flex-col items-end gap-3 justify-self-end w-full max-w-[230px] text-right max-md:max-w-none max-md:pt-3.5 max-md:border-t max-md:border-hk-border-soft/75"
			aria-label="商家資訊"
		>
			<div className="flex gap-3 items-center justify-end w-full">
				<div className="min-w-0">
					{location ? (
						<span className="block mb-0.5 overflow-hidden text-hk-muted text-xs leading-[1.4] text-ellipsis whitespace-nowrap">
							{location}
						</span>
					) : null}
					<strong className="block overflow-hidden text-hk-heading text-base font-extrabold leading-[1.35] text-ellipsis whitespace-nowrap max-md:text-[0.9375rem]">
						{name || "Hawkr 商家"}
					</strong>
				</div>
				<div className="grid flex-shrink-0 w-16 h-16 overflow-hidden place-items-center bg-hk-cream border-2 border-hk-border-soft rounded-full max-md:w-[58px] max-md:h-[58px]">
					<Avatar
						src={seller?.logoUrl}
						name={name || "商"}
						alt={name}
						entity="seller"
						loading="eager"
						fallback="empty"
					/>
				</div>
			</div>
		</aside>
	);
}
