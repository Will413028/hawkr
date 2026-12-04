"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import type { CreateMeasureRequestSchema } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { SellerGovernanceAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import Image from "next/image";
import { useRouter } from "next/navigation";
import type React from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import {
	type GovernanceNotice,
	GovernanceNoticeBanner,
} from "@/app/admin/merchants/[id]/GovernanceNotice";
import { MEASURE_CREATED_TEXT } from "@/app/admin/merchants/[id]/store-detail";
import StatCard from "@/components/UI/StatCard";
import { codeLabel, PRODUCT_STATUS_LABEL, ProductStatus } from "@/lib/codemeta";
import { formatDate as formatTaipeiDate } from "@/lib/format";
import { formatProductPriceRange } from "@/lib/product-price";
import { getStatusMeta } from "@/lib/product-status";
import { api } from "@/services/api";
import { useEnvironment } from "@/services/environment";
import ProductTakedownDialog from "./ProductTakedownDialog";

interface Product {
	id: string;
	name: string;
	origin?: string;
	status: string;
	categoryId?: string;
	categoryName?: string;
	storeId: string;
	sellerName?: string;
	priceMin?: string;
	priceMax?: string;
	stock?: string;
	createdAt?: string;
	imageUrl?: string;
}

interface ProductListResponse {
	code: number;
	data: {
		records: Product[];
		total: string;
	};
}

const ProductList: React.FC = () => {
	const { environment } = useEnvironment();
	const router = useRouter();
	const [products, setProducts] = useState<Product[]>([]);
	const [loading, setLoading] = useState(true);
	const [searchKeyword, setSearchKeyword] = useState("");
	const [currentPage, setCurrentPage] = useState(1);
	const [totalCount, setTotalCount] = useState(0);
	const [takedownProduct, setTakedownProduct] = useState<Product | null>(null);
	const [notice, setNotice] = useState<GovernanceNotice | null>(null);
	const noticeRef = useRef<HTMLDivElement>(null);
	const createMeasure = useMutation(
		SellerGovernanceAdminService.method.createMeasure,
	);
	const pageSize = 10;
	const searchKeywordRef = useRef(searchKeyword);
	searchKeywordRef.current = searchKeyword;

	const loadProducts = useCallback(async () => {
		setLoading(true);
		try {
			const params = new URLSearchParams({
				page: currentPage.toString(),
				page_size: pageSize.toString(),
			});
			if (searchKeywordRef.current) {
				params.append("keyword", searchKeywordRef.current);
			}

			const res = await api.get<ProductListResponse>(
				`/api/v1/admin/products?${params}`,
			);
			if (res?.data) {
				setProducts(res.data.records || []);
				setTotalCount(Number(res.data.total) || 0);
			}
		} catch (error) {
			console.error("Failed to load products:", error);
			setProducts([]);
		} finally {
			setLoading(false);
		}
	}, [currentPage]);

	useEffect(() => {
		loadProducts();
		void environment;
	}, [loadProducts, environment]);

	useEffect(() => {
		if (notice) noticeRef.current?.scrollIntoView({ block: "nearest" });
	}, [notice]);

	const openDialog = (open: () => void) => {
		setNotice(null);
		open();
	};

	const handleSearch = () => {
		setCurrentPage(1);
		loadProducts();
	};

	const handleProductTakedown = async (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
	) => {
		await createMeasure.mutateAsync(request);
		setTakedownProduct(null);
		setNotice({ tone: "success", text: MEASURE_CREATED_TEXT });
		await loadProducts();
	};

	const totalProducts = totalCount;
	const publishedProducts = products.filter(
		(p) => p.status === ProductStatus.ACTIVE,
	).length;
	const draftProducts = products.filter(
		(p) => p.status === ProductStatus.DRAFT,
	).length;

	const getStatusBadge = (status: string) => {
		const meta = getStatusMeta(status);
		return (
			<span className={`status-badge ${meta.className}`}>
				<MaterialSymbol name={meta.icon} />{" "}
				{codeLabel(PRODUCT_STATUS_LABEL, status)}
			</span>
		);
	};

	const formatDate = (unixSeconds?: string) => {
		if (!unixSeconds) return "--";
		const seconds = Number(unixSeconds);
		if (Number.isNaN(seconds)) return "--";
		return formatTaipeiDate(seconds);
	};

	const totalPages = Math.ceil(totalCount / pageSize);

	return (
		<div>
			<div className="page-header">
				<div>
					<div className="page-title">商品管理</div>
					<div className="page-subtitle">
						商品總數：<span className="count">{totalProducts}</span> 件
					</div>
				</div>
				<div className="header-actions">
					<button type="button" className="btn" onClick={loadProducts}>
						<MaterialSymbol name="refresh" /> 重新整理
					</button>
				</div>
			</div>
			<GovernanceNoticeBanner notice={notice} ref={noticeRef} />

			<div className="stats-row">
				<StatCard
					label="商品總數"
					value={totalProducts}
					icon="shopping_bag"
					variant="success"
				/>

				<StatCard
					label={codeLabel(PRODUCT_STATUS_LABEL, ProductStatus.ACTIVE)}
					value={publishedProducts}
					icon="check_circle"
					variant="success"
				/>
				<StatCard
					label={codeLabel(PRODUCT_STATUS_LABEL, ProductStatus.DRAFT)}
					value={draftProducts}
					icon="edit"
					variant="warning"
				/>
			</div>

			<div className="filter-bar">
				<div className="filter-search">
					<MaterialSymbol name="search" />
					<input
						type="text"
						placeholder="搜尋商品名稱..."
						value={searchKeyword}
						onChange={(e) => setSearchKeyword(e.target.value)}
						onKeyPress={(e) => e.key === "Enter" && handleSearch()}
					/>
				</div>
				<button type="button" className="btn" onClick={handleSearch}>
					<MaterialSymbol name="search" /> 搜尋
				</button>
			</div>

			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th>商品資訊</th>
							<th>分類</th>
							<th>產地</th>
							<th>庫存</th>
							<th>狀態</th>
							<th>建立時間</th>
							<th>操作</th>
						</tr>
					</thead>
					<tbody>
						{loading ? (
							<tr>
								<td
									colSpan={7}
									style={{ textAlign: "center", padding: "40px" }}
								>
									載入中...
								</td>
							</tr>
						) : products.length === 0 ? (
							<tr>
								<td
									colSpan={7}
									style={{ textAlign: "center", padding: "40px" }}
								>
									無商品資料
								</td>
							</tr>
						) : (
							products.map((p) => (
								<tr
									key={p.id}
									onClick={() => router.push(`/admin/products/${p.id}`)}
									style={{ cursor: "pointer" }}
								>
									<td>
										<div className="shop-info">
											<div
												className="shop-logo"
												style={{ borderRadius: "10px", background: "#f3f4f6" }}
											>
												{p.imageUrl ? (
													<Image
														src={p.imageUrl}
														alt={p.name}
														width={50}
														height={50}
														unoptimized
														onError={(e) => {
															const img = e.target as HTMLImageElement;
															img.style.display = "none";
															const fallback =
																img.nextElementSibling as HTMLElement;
															if (fallback) fallback.style.display = "flex";
														}}
													/>
												) : null}
												<MaterialSymbol
													name="eco"
													style={{
														fontSize: "24px",
														color: "var(--color-ink-500)",
														display: p.imageUrl ? "none" : "flex",
													}}
												/>
											</div>
											<div className="shop-details">
												<div className="shop-name">{p.name}</div>
												<div className="shop-type">ID: {p.id}</div>
												<div className="shop-type">
													{formatProductPriceRange(p.priceMin, p.priceMax)}
												</div>
											</div>
										</div>
									</td>
									<td>
										<div className="cell-main">{p.categoryName || "--"}</div>
									</td>
									<td>
										<div className="cell-main">{p.origin || "--"}</div>
									</td>
									<td>
										<div className="cell-main">{p.stock ?? "--"}</div>
									</td>
									<td>{getStatusBadge(p.status)}</td>
									<td>
										<div className="cell-sub">{formatDate(p.createdAt)}</div>
									</td>
									<td>
										<button
											type="button"
											className="btn-reset action-link"
											onClick={(e) => {
												e.stopPropagation();
												openDialog(() => setTakedownProduct(p));
											}}
										>
											下架商品
										</button>
									</td>
								</tr>
							))
						)}
					</tbody>
				</table>
			</div>

			{totalPages > 1 && (
				<div
					style={{
						display: "flex",
						justifyContent: "center",
						gap: "8px",
						marginTop: "24px",
					}}
				>
					<button
						type="button"
						className="btn btn-sm"
						onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
						disabled={currentPage === 1}
					>
						<MaterialSymbol name="keyboard_arrow_left" /> 上一頁
					</button>
					<span style={{ padding: "6px 12px", color: "#6b7280" }}>
						第 {currentPage} / {totalPages} 頁
					</span>
					<button
						type="button"
						className="btn btn-sm"
						onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
						disabled={currentPage === totalPages}
					>
						下一頁 <MaterialSymbol name="keyboard_arrow_right" />
					</button>
				</div>
			)}

			{takedownProduct && (
				<ProductTakedownDialog
					product={{
						...takedownProduct,
						storeName: takedownProduct.sellerName,
					}}
					onClose={() => setTakedownProduct(null)}
					onConfirm={handleProductTakedown}
				/>
			)}
		</div>
	);
};

export default ProductList;
