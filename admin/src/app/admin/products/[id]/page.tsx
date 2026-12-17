"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { ConnectError } from "@connectrpc/connect";
import { skipToken, useQuery } from "@connectrpc/connect-query";
import { CatalogAdminService } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import { type MoneyValue, moneyToNumber } from "@hawkr/api/proto/money";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { catalogProductAvailability } from "@hawkr/ui-text/keys";
import Image from "next/image";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { Button } from "@/components/UI";
import { errorMessage } from "@/lib/error-text";
import { formatDateTime } from "@/lib/format";
import { formatProductPriceRange } from "@/lib/product-price";
import { getStatusMeta, productStatusText } from "@/lib/product-status";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { imageUri } from "@/utils/image";
import "@/styles/pages/ProductDetail.css";
import { categoryLabel, storeLabel } from "../product-list";
import { useCategoryNames, useStoreNames } from "../use-product-lookups";
import DescriptionBlockView from "./DescriptionBlockView";

function amount(value: MoneyValue): string {
	return `NT$ ${moneyToNumber(value).toLocaleString()}`;
}

export default function ProductDetailPage() {
	const params = useParams<{ id: string }>();
	const productId = params.id;
	const router = useRouter();

	const query = useQuery(
		CatalogAdminService.method.getProduct,
		productId ? { productId } : skipToken,
	);
	const product = query.data?.product;
	const categories = useCategoryNames();
	const stores = useStoreNames(product ? [product.storeId] : []);

	if (query.isLoading) {
		return <div style={{ padding: 40, textAlign: "center" }}>載入中...</div>;
	}

	if (!product) {
		return (
			<div style={{ padding: 40, textAlign: "center" }}>
				<p style={{ marginBottom: 16 }} role="alert">
					{query.error instanceof ConnectError
						? errorMessage(query.error)
						: "找不到商品資料"}
				</p>
				<Button
					variant="primary"
					onClick={() => router.push("/admin/products")}
				>
					返回列表
				</Button>
			</div>
		);
	}

	const statusMeta = getStatusMeta(product.status);

	return (
		<div>
			<div className="detail-header">
				<div className="detail-header-left">
					<button
						type="button"
						className="btn-back"
						aria-label="返回列表"
						onClick={() => router.push("/admin/products")}
					>
						<MaterialSymbol name="arrow_back" />
					</button>
					<div className="detail-title-section">
						<div className="detail-title-row">
							<h1 className="detail-title">{product.title}</h1>
							<span className={`status-badge ${statusMeta.className}`}>
								<MaterialSymbol name={statusMeta.icon} />{" "}
								{productStatusText(product.status)}
							</span>
						</div>
					</div>
				</div>
			</div>

			<div className="product-detail-cards">
				<div className="card">
					<div className="card-header">
						<h3>
							<MaterialSymbol name="info" /> 基本資訊
						</h3>
					</div>
					<div className="card-body">
						<div className="info-grid">
							<div className="info-field">
								<div className="field-label">店家</div>
								<div className="field-value">
									<Link href={`/admin/merchants/${product.storeId}`}>
										{storeLabel(stores.names, product.storeId)}
									</Link>
								</div>
							</div>
							<div className="info-field">
								<div className="field-label">分類</div>
								<div className="field-value">
									{categoryLabel(categories.names, product.categoryId)}
								</div>
							</div>
							<div className="info-field">
								<div className="field-label">價格</div>
								<div className="field-value">
									{formatProductPriceRange(product.minPrice, product.maxPrice)}
								</div>
							</div>
							<div className="info-field">
								<div className="field-label">評分</div>
								<div className="field-value">
									{product.ratingAverage === undefined
										? "-"
										: product.ratingAverage.toFixed(1)}
								</div>
							</div>
							<div className="info-field">
								<div className="field-label">銷量 / 收藏 / 評論</div>
								<div className="field-value">
									{product.salesCount} / {product.favoriteCount} /{" "}
									{product.reviewCount}
								</div>
							</div>
							<div className="info-field">
								<div className="field-label">首次上架</div>
								<div className="field-value">
									{product.firstPublishTime
										? formatDateTime(timestampDate(product.firstPublishTime))
										: "-"}
								</div>
							</div>
							<div className="info-field">
								<div className="field-label">建立 / 更新</div>
								<div className="field-value">
									{product.createTime
										? formatDateTime(timestampDate(product.createTime))
										: "-"}{" "}
									/{" "}
									{product.updateTime
										? formatDateTime(timestampDate(product.updateTime))
										: "-"}
								</div>
							</div>
							<div className="info-field">
								<div className="field-label">標籤</div>
								<div className="field-value">
									{product.hashtags.length > 0
										? product.hashtags.map((tag) => tag.display).join(" ")
										: "-"}
								</div>
							</div>
						</div>
					</div>
				</div>

				<div className="card">
					<div className="card-header">
						<h3>
							<MaterialSymbol name="image" /> 商品圖片
						</h3>
					</div>
					<div className="card-body">
						{product.gallery.length > 0 ? (
							<div className="product-gallery-grid">
								{product.gallery.map((item) => {
									const src = imageUri(item.image, "card");
									return src ? (
										<div className="product-gallery-thumb" key={item.assetId}>
											<Image
												src={src}
												alt={item.alt || product.title}
												width={200}
												height={200}
												unoptimized
											/>
										</div>
									) : null;
								})}
							</div>
						) : (
							<p>尚無商品圖片</p>
						)}
					</div>
				</div>

				<div className="card">
					<div className="card-header">
						<h3>
							<MaterialSymbol name="description" /> 商品描述
						</h3>
					</div>
					<div className="card-body">
						{product.description.length > 0 ? (
							product.description.map((block, i) => (
								<DescriptionBlockView key={i} block={block} />
							))
						) : (
							<p>尚無商品描述</p>
						)}
					</div>
				</div>

				<div className="card">
					<div className="card-header">
						<h3>
							<MaterialSymbol name="sell" /> SKU 規格
						</h3>
					</div>
					<div className="card-body" style={{ overflowX: "auto" }}>
						{product.axes.length > 0 && (
							<p>
								{product.axes
									.map((axis) => `${axis.name}：${axis.values.join("、")}`)
									.join("；")}
							</p>
						)}
						{product.skus.length > 0 ? (
							<table className="data-table">
								<thead>
									<tr>
										<th>規格</th>
										<th>售價</th>
										<th>原價</th>
										<th>庫存</th>
										<th>供貨</th>
									</tr>
								</thead>
								<tbody>
									{product.skus.map((sku) => (
										<tr key={sku.id}>
											<td>
												{[sku.option1, sku.option2]
													.filter(Boolean)
													.join(" / ") || "-"}
											</td>
											<td>{sku.price ? amount(sku.price) : "-"}</td>
											<td>
												{sku.compareAtPrice === undefined
													? "-"
													: amount(sku.compareAtPrice)}
											</td>
											<td>{sku.stockQty}</td>
											<td>
												{staffTextOrUnknown(
													catalogProductAvailability(sku.availability),
												)}
											</td>
										</tr>
									))}
								</tbody>
							</table>
						) : (
							<p>尚無 SKU 資料</p>
						)}
					</div>
				</div>
			</div>
		</div>
	);
}
