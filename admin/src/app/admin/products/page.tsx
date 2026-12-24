"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { CatalogAdminService } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import type { CreateMeasureRequestSchema } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { SellerGovernanceAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { ProductStatus } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import Image from "next/image";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type React from "react";
import { useEffect, useRef, useState } from "react";
import {
	type GovernanceNotice,
	GovernanceNoticeBanner,
} from "@/app/admin/merchants/[id]/GovernanceNotice";
import { MEASURE_CREATED_TEXT } from "@/app/admin/merchants/[id]/store-detail";
import StatCard from "@/components/UI/StatCard";
import { errorMessage } from "@/lib/error-text";
import { formatIsoDate, formatStat } from "@/lib/format";
import {
	currentPage,
	currentToken,
	firstPage,
	nextPage,
	type PageTokens,
	previousPage,
} from "@/lib/keyset-pages";
import { formatProductPriceRange } from "@/lib/product-price";
import { getStatusMeta, productStatusText } from "@/lib/product-status";
import { imageUri } from "@/utils/image";
import ProductTakedownDialog from "./ProductTakedownDialog";
import {
	categoryLabel,
	PRODUCT_STATUS_FILTERS,
	parseProductListState,
	productListRequest,
	productListSearch,
	storeLabel,
	tokensFromCursor,
} from "./product-list";
import { useCategoryNames, useStoreNames } from "./use-product-lookups";

const COLUMN_COUNT = 6;

interface TakedownTarget {
	id: string;
	name: string;
	storeId: string;
	storeName: string;
}

const ProductList: React.FC = () => {
	const router = useRouter();
	const pathname = usePathname();
	const searchParams = useSearchParams();
	const initial = useRef(parseProductListState(searchParams)).current;
	const [searchKeyword, setSearchKeyword] = useState(initial.query);
	const [appliedKeyword, setAppliedKeyword] = useState(initial.query);
	const [status, setStatus] = useState(initial.status);
	const [tokens, setTokens] = useState<PageTokens>(() =>
		tokensFromCursor(initial.cursor),
	);
	const [takedownProduct, setTakedownProduct] = useState<TakedownTarget | null>(
		null,
	);
	const [notice, setNotice] = useState<GovernanceNotice | null>(null);
	const noticeRef = useRef<HTMLDivElement>(null);
	const createMeasure = useMutation(
		SellerGovernanceAdminService.method.createMeasure,
	);

	const list = useQuery(
		CatalogAdminService.method.listProducts,
		productListRequest({ query: appliedKeyword, status, tokens }),
	);
	const stats = useQuery(CatalogAdminService.method.getProductStats, {});
	const products = list.data?.products ?? [];
	const nextPageToken = list.data?.nextPageToken ?? "";
	const page = currentPage(tokens);
	const categories = useCategoryNames();
	const stores = useStoreNames(products.map((p) => p.storeId));

	useEffect(() => {
		if (notice) noticeRef.current?.scrollIntoView({ block: "nearest" });
	}, [notice]);

	const show = (next: {
		query: string;
		status: ProductStatus;
		tokens: PageTokens;
	}) => {
		setAppliedKeyword(next.query);
		setStatus(next.status);
		setTokens(next.tokens);
		const search = productListSearch({
			query: next.query,
			status: next.status,
			cursor: currentToken(next.tokens),
		});
		router.replace(search ? `${pathname}?${search}` : pathname);
	};

	const openDialog = (open: () => void) => {
		setNotice(null);
		open();
	};

	const handleSearch = () =>
		show({ query: searchKeyword, status, tokens: firstPage() });

	const handleStatus = (next: ProductStatus) =>
		show({ query: appliedKeyword, status: next, tokens: firstPage() });

	const handleProductTakedown = async (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
	) => {
		await createMeasure.mutateAsync(request);
		setTakedownProduct(null);
		setNotice({ tone: "success", text: MEASURE_CREATED_TEXT });
		await Promise.all([list.refetch(), stats.refetch()]);
	};

	const statValue = (value: number | undefined) =>
		formatStat(value, stats.isLoading, stats.isError);
	const totalCount = list.data?.totalSize ?? 0;

	const getStatusBadge = (productStatus: ProductStatus) => {
		const meta = getStatusMeta(productStatus);
		return (
			<span className={`status-badge ${meta.className}`}>
				<MaterialSymbol name={meta.icon} /> {productStatusText(productStatus)}
			</span>
		);
	};

	const renderRows = () => {
		if (list.isLoading) {
			return (
				<tr>
					<td
						colSpan={COLUMN_COUNT}
						style={{ textAlign: "center", padding: "40px" }}
					>
						載入中...
					</td>
				</tr>
			);
		}
		if (list.error) {
			return (
				<tr>
					<td
						colSpan={COLUMN_COUNT}
						style={{ textAlign: "center", padding: "40px" }}
						role="alert"
					>
						{errorMessage(list.error)}
					</td>
				</tr>
			);
		}
		if (products.length === 0) {
			return (
				<tr>
					<td
						colSpan={COLUMN_COUNT}
						style={{ textAlign: "center", padding: "40px" }}
					>
						無商品資料
					</td>
				</tr>
			);
		}
		return products.map((p) => {
			const cover = imageUri(p.coverImage, "thumb");
			const storeName = storeLabel(stores.names, p.storeId);
			return (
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
								{cover ? (
									<Image
										src={cover}
										alt={p.title}
										width={50}
										height={50}
										unoptimized
									/>
								) : (
									<MaterialSymbol
										name="image"
										style={{
											fontSize: "24px",
											color: "var(--color-ink-500)",
										}}
									/>
								)}
							</div>
							<div className="shop-details">
								<div className="shop-name">{p.title}</div>
								<div className="shop-type">ID: {p.id}</div>
								<div className="shop-type">
									{formatProductPriceRange(p.minPrice, p.maxPrice)}
								</div>
							</div>
						</div>
					</td>
					<td>
						<Link
							href={`/admin/merchants/${p.storeId}`}
							className="cell-main"
							onClick={(e) => e.stopPropagation()}
						>
							{storeName}
						</Link>
					</td>
					<td>
						<div className="cell-main">
							{categoryLabel(categories.names, p.categoryId)}
						</div>
					</td>
					<td>{getStatusBadge(p.status)}</td>
					<td>
						<div className="cell-sub">
							{p.createTime ? formatIsoDate(timestampDate(p.createTime)) : "--"}
						</div>
					</td>
					<td>
						<button
							type="button"
							className="btn-reset action-link"
							onClick={(e) => {
								e.stopPropagation();
								openDialog(() =>
									setTakedownProduct({
										id: p.id,
										name: p.title,
										storeId: p.storeId,
										storeName,
									}),
								);
							}}
						>
							下架商品
						</button>
					</td>
				</tr>
			);
		});
	};

	return (
		<div>
			<div className="page-header">
				<div>
					<div className="page-title">商品管理</div>
					<div className="page-subtitle">
						共 <span className="count">{totalCount}</span> 筆
					</div>
				</div>
				<div className="header-actions">
					<button
						type="button"
						className="btn"
						onClick={() => Promise.all([list.refetch(), stats.refetch()])}
					>
						<MaterialSymbol name="refresh" /> 重新整理
					</button>
				</div>
			</div>
			<GovernanceNoticeBanner notice={notice} ref={noticeRef} />

			<div className="stats-row">
				<StatCard
					label="商品總數"
					value={statValue(stats.data?.totalProducts)}
					icon="shopping_bag"
					variant="success"
				/>
				<StatCard
					label={productStatusText(ProductStatus.ACTIVE)}
					value={statValue(stats.data?.activeProducts)}
					icon="check_circle"
					variant="success"
				/>
				<StatCard
					label={productStatusText(ProductStatus.DRAFT)}
					value={statValue(stats.data?.draftProducts)}
					icon="edit"
					variant="warning"
				/>
				<StatCard
					label={productStatusText(ProductStatus.ARCHIVED)}
					value={statValue(stats.data?.archivedProducts)}
					icon="cancel"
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
				<div className="filter-tabs">
					<button
						type="button"
						className={`filter-tab ${status === ProductStatus.UNSPECIFIED ? "active" : ""}`}
						onClick={() => handleStatus(ProductStatus.UNSPECIFIED)}
					>
						全部
					</button>
					{PRODUCT_STATUS_FILTERS.map((filter) => (
						<button
							key={filter}
							type="button"
							className={`filter-tab ${status === filter ? "active" : ""}`}
							onClick={() => handleStatus(filter)}
						>
							{productStatusText(filter)}
						</button>
					))}
				</div>
			</div>

			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th>商品資訊</th>
							<th>店家</th>
							<th>分類</th>
							<th>狀態</th>
							<th>建立時間</th>
							<th>操作</th>
						</tr>
					</thead>
					<tbody>{renderRows()}</tbody>
				</table>
			</div>

			{(page > 1 || nextPageToken) && (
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
						onClick={() =>
							show({
								query: appliedKeyword,
								status,
								tokens: previousPage(tokens),
							})
						}
						disabled={page <= 1}
					>
						<MaterialSymbol name="keyboard_arrow_left" /> 上一頁
					</button>
					<span style={{ padding: "6px 12px", color: "#6b7280" }}>
						第 {page} 頁
					</span>
					<button
						type="button"
						className="btn btn-sm"
						onClick={() =>
							show({
								query: appliedKeyword,
								status,
								tokens: nextPage(tokens, nextPageToken),
							})
						}
						disabled={!nextPageToken}
					>
						下一頁 <MaterialSymbol name="keyboard_arrow_right" />
					</button>
				</div>
			)}

			{takedownProduct && (
				<ProductTakedownDialog
					product={takedownProduct}
					onClose={() => setTakedownProduct(null)}
					onConfirm={handleProductTakedown}
				/>
			)}
		</div>
	);
};

export default ProductList;
