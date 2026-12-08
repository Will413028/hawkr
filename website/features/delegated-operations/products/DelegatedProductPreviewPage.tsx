"use client";

import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Avatar from "@/components/shared/Avatar";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { deriveDetailLayoutProps } from "@/features/product/deriveDetailLayoutProps";
import ProductDetailLayout from "@/features/product/ProductDetailLayout";
import { PRODUCT_STATUS_LABEL } from "@/lib/codemeta/enums";
import { type MyStore, storeImageUrls } from "@/lib/seller/store";
import { townLocation } from "@/lib/seller/store-form";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import DelegatedAreaUnauthorized from "../components/DelegatedAreaUnauthorized";
import {
	classifyDelegatedLoadFailure,
	type DelegatedLoadFailureKind,
	delegatedProductLoadFailureCopy,
} from "../load-failure";
import { useDelegatedSession } from "../state/DelegatedSessionContext";
import { delegatedPreviewProduct } from "./preview-props";
import {
	createDelegatedProductEditRepo,
	type DelegatedProductDetail,
} from "./repo";

export default function DelegatedProductPreviewPage({
	productId,
}: {
	productId: string;
}) {
	const scope = useSellerDataScope();
	const { summary, hasCapability } = useDelegatedSession();
	const storeId = scope.ownerStoreId ?? summary?.target.storeId ?? "";
	const canRead = hasCapability("products.read");
	const productsHref = `/adm/${encodeURIComponent(storeId)}/products`;
	const editHref = `${productsHref}/${encodeURIComponent(productId)}/edit`;
	const repo = React.useMemo(
		() => createDelegatedProductEditRepo(storeId),
		[storeId],
	);

	const [detail, setDetail] = React.useState<DelegatedProductDetail | null>(
		null,
	);
	const [storefront, setStorefront] = React.useState<MyStore | null>(null);
	const [loading, setLoading] = React.useState(true);
	const [loadFailure, setLoadFailure] =
		React.useState<DelegatedLoadFailureKind | null>(null);

	const load = React.useCallback(async () => {
		setLoading(true);
		setLoadFailure(null);
		try {
			setDetail(await repo.detail(productId));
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
		if (!storeId || !hasCapability("storefront.read")) return;
		let cancelled = false;
		void (async () => {
			try {
				const self = await scope.repos.storefront.fetchMyStore();
				if (!cancelled) setStorefront(self);
			} catch {}
		})();
		return () => {
			cancelled = true;
		};
	}, [hasCapability, scope.repos.storefront, storeId]);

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
	const derived = deriveDetailLayoutProps({
		product: delegatedPreviewProduct(detail, storeId),
		seller,
		sellerStats: null,
		reviewsResult: null,
		descriptionImageDimEntries: [],
	});
	const statusLabel =
		detail.statusLabel || PRODUCT_STATUS_LABEL[detail.status] || detail.status;

	return (
		<SellerPageShell
			className="adm-product-preview"
			title="買家視角預覽"
			subtitle={`商品管理 / ${detail.name || "未命名商品"}（目前狀態：${statusLabel}）`}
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
				productId={detail.productId || productId}
				{...derived}
				sellerIntroSlot={
					derived.sellerStoreId ? <PreviewSellerCard seller={seller} /> : null
				}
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
	addressDetail: string;
	websiteUrl: string;
	logoUrl: string | undefined;
	coverUrl: string | undefined;
}

function previewSellerView(my: MyStore | null): PreviewSellerView | null {
	const store = my?.store;
	if (!store) return null;
	const location = townLocation(store.address?.townCode ?? "");
	const images = storeImageUrls(store);
	return {
		storeId: store.id,
		storeName: store.storeName,
		description: store.description,
		prize: store.prize,
		contactPhone: store.contactPhone,
		city: location.county,
		district: location.town,
		addressDetail: store.address?.addressDetail ?? "",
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
