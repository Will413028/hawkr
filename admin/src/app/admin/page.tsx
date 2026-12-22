"use client";

import { useQuery as useConnectQuery } from "@connectrpc/connect-query";
import { CatalogAdminService } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useRouter } from "next/navigation";
import type React from "react";
import { useCallback, useEffect, useState } from "react";
import StatsCard from "@/components/UI/StatsCard";
import { formatStat } from "@/lib/format";

const Dashboard: React.FC = () => {
	const router = useRouter();
	const storeStats = useConnectQuery(
		SellerAdminService.method.getStoreStats,
		{},
	);
	const refetchStoreStats = storeStats.refetch;
	const productStats = useConnectQuery(
		CatalogAdminService.method.getProductStats,
		{},
	);
	const refetchProductStats = productStats.refetch;
	const [lastUpdate, setLastUpdate] = useState<string>("--");

	const stampUpdate = useCallback(() => {
		setLastUpdate(new Date().toLocaleTimeString("zh-TW"));
	}, []);

	useEffect(() => {
		stampUpdate();
	}, [stampUpdate]);

	return (
		<div>
			<div className="page-header">
				<div>
					<h1 className="page-title">平台總覽</h1>
					<p className="page-subtitle">
						Hawkr 管理後台數據概覽 · 更新時間: {lastUpdate}
					</p>
				</div>
				<div className="header-actions">
					<button
						type="button"
						className="btn"
						onClick={() => {
							stampUpdate();
							void refetchStoreStats();
							void refetchProductStats();
						}}
						disabled={storeStats.isFetching || productStats.isFetching}
					>
						<MaterialSymbol name="refresh" />
						刷新
					</button>
				</div>
			</div>

			<div className="stats-row-v2">
				<button
					type="button"
					className="btn-reset stat-card-clickable"
					onClick={() => router.push("/admin/merchants")}
				>
					<StatsCard
						label="入駐商家"
						value={formatStat(
							storeStats.data?.totalStores,
							storeStats.isLoading,
							storeStats.isError,
						)}
						icon="storefront"
						variant="success"
					/>
				</button>
				<div className="stat-card-clickable">
					<StatsCard
						label="商品總數"
						value={formatStat(
							productStats.data?.totalProducts,
							productStats.isLoading,
							productStats.isError,
						)}
						icon="inventory_2"
						variant="success"
					/>
				</div>
				<button
					type="button"
					className="btn-reset stat-card-clickable"
					onClick={() => router.push("/admin/merchants?filter=pending")}
				>
					<StatsCard
						label="賣家待審核"
						value={formatStat(
							storeStats.data?.kycAwaitingReviewStores,
							storeStats.isLoading,
							storeStats.isError,
						)}
						icon="pending_actions"
						variant="warning"
					/>
				</button>
			</div>

			<div className="card">
				<div className="card-header">
					<h3>
						<MaterialSymbol name="grid_view" /> 快捷操作
					</h3>
				</div>
				<div className="card-body">
					<div className="admin-quick-actions">
						<button
							type="button"
							className="btn admin-quick-action"
							onClick={() => router.push("/admin/merchants")}
						>
							<MaterialSymbol name="shield_person" />
							<span>賣家管理</span>
						</button>
						<button
							type="button"
							className="btn admin-quick-action"
							onClick={() => router.push("/admin/products")}
						>
							<MaterialSymbol name="potted_plant" />
							<span>商品管理</span>
						</button>
						<button
							type="button"
							className="btn admin-quick-action"
							onClick={() => router.push("/admin/transactions")}
						>
							<MaterialSymbol name="currency_exchange" />
							<span>訂單管理</span>
						</button>
					</div>
				</div>
			</div>
		</div>
	);
};

export default Dashboard;
