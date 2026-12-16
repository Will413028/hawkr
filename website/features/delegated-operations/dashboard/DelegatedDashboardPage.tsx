"use client";

import { ProductStatus } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { catalogProductStatus } from "@hawkr/ui-text/keys";
import { useQuery } from "@tanstack/react-query";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { SummaryStatCard } from "@/features/seller-center/components/SummaryStatCard";
import { delegatedFetch } from "@/lib/api/delegated";
import { useMyProductCount } from "@/lib/hooks/useSellerProducts";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import { createDelegatedPostRepo } from "@/lib/seller-data/delegated-repos";
import { DELEGATED_ORDER_STAT_CARDS, orderStatusText } from "../orders/display";
import { EMPTY_DELEGATED_ORDER_FILTERS } from "../orders/filters";
import { useDelegatedOrderStatusTotals } from "../orders/useDelegatedOrders";
import { useDelegatedSession } from "../state/DelegatedSessionContext";
import {
	canRenderDelegatedWorkspace,
	DELEGATED_PENDING_IDENTITY,
	delegatedIdentityOf,
} from "../state/session";

const ORDER_STAT_STATUSES = DELEGATED_ORDER_STAT_CARDS.map(
	(card) => card.status,
);

function statValue(total: number | null | undefined): string {
	return total == null ? "—" : total.toLocaleString();
}

const COUNT_WORD: Record<number, string> = { 1: "一", 2: "兩", 3: "三" };

export function sectionsSentence(sections: ReadonlyArray<string>): string {
	if (sections.length === 0) return "";
	const names = sections.join("、");
	return `這裡的每一個數字都是本次代行「${names}」${COUNT_WORD[sections.length] ?? sections.length}支唯讀清單的總數，與清單頁逐格相同。`;
}

export default function DelegatedDashboardPage() {
	const { summary, state, hasCapability } = useDelegatedSession();
	const ut = useUiText();
	const statusLabel = (status: ProductStatus) =>
		optionalText(ut, catalogProductStatus(status)) ?? "";
	const storeId = summary?.target.storeId ?? "";
	const ready = canRenderDelegatedWorkspace(state) && Boolean(summary);
	const canReadOrders = ready && hasCapability("orders.read");
	const canReadProducts = ready && hasCapability("products.read");
	const canReadPosts = ready && hasCapability("posts.read");
	const base = `/adm/${encodeURIComponent(storeId)}`;

	const { totals: orderTotals } = useDelegatedOrderStatusTotals(
		ORDER_STAT_STATUSES,
		EMPTY_DELEGATED_ORDER_FILTERS,
	);
	const productsAll = useMyProductCount(undefined, {
		enabled: canReadProducts,
	});
	const productsActive = useMyProductCount(
		{ status: ProductStatus.ACTIVE },
		{ enabled: canReadProducts },
	);
	const productsInactive = useMyProductCount(
		{ status: ProductStatus.ARCHIVED },
		{ enabled: canReadProducts },
	);
	const productsDraft = useMyProductCount(
		{ status: ProductStatus.DRAFT },
		{ enabled: canReadProducts },
	);
	const postTotal = useDelegatedPostTotal(canReadPosts);
	const grantedSections = [
		canReadOrders ? "訂單" : "",
		canReadProducts ? "商品" : "",
		canReadPosts ? "動態" : "",
	].filter(Boolean);

	if (!canReadOrders && !canReadProducts && !canReadPosts) {
		return (
			<section className="adm-panel">
				<h1 className="adm-panel__title">本次代行沒有可彙總的資料</h1>
				<p className="adm-panel__hint">
					{
						"總覽由訂單、商品與動態三份唯讀清單的總數組成，本次工作階段一項讀取權限都沒有核發。需要查看請返回 ADM 重新建立工作階段。"
					}
				</p>
			</section>
		);
	}

	return (
		<SellerPageShell
			className="adm-dashboard"
			title="賣家總覽"
			subtitle={`以平台管理員身分檢視 ${summary?.target.storeName ?? ""}`.trim()}
		>
			<div className="adm-dashboard__note" role="note">
				<AppIcon name="info" size={20} />
				<span>
					{sectionsSentence(grantedSections)}{" "}
					營收、瀏覽數與追蹤者屬於統計端點，不在代行授權範圍，因此不呈現。
				</span>
			</div>

			{canReadOrders ? (
				<section className="adm-dashboard__section">
					<div className="adm-dashboard__section-head">
						<h2>訂單</h2>
						<Link className="adm-dashboard__link" href={`${base}/orders`}>
							前往訂單管理
							<AppIcon name="arrow-right" size={16} />
						</Link>
					</div>
					<div className="adm-dashboard__stats">
						{DELEGATED_ORDER_STAT_CARDS.map((card) => (
							<SummaryStatCard
								key={card.status || "all"}
								label={
									"label" in card
										? card.label
										: orderStatusText(card.status, "")
								}
								value={statValue(orderTotals[card.status])}
								tint={card.tint}
								icon={<AppIcon name={card.icon} size={20} />}
							/>
						))}
					</div>
				</section>
			) : null}

			{canReadProducts ? (
				<section className="adm-dashboard__section">
					<div className="adm-dashboard__section-head">
						<h2>商品</h2>
						<Link className="adm-dashboard__link" href={`${base}/products`}>
							前往商品管理
							<AppIcon name="arrow-right" size={16} />
						</Link>
					</div>
					<div className="adm-dashboard__stats">
						<SummaryStatCard
							label="總商品數"
							value={statValue(productsAll.data?.count)}
							tint="primary"
							icon={<AppIcon name="category" size={20} />}
						/>

						<SummaryStatCard
							label={statusLabel(ProductStatus.ACTIVE)}
							value={statValue(productsActive.data?.count)}
							tint="info"
							icon={<AppIcon name="check" size={20} />}
						/>
						<SummaryStatCard
							label={statusLabel(ProductStatus.ARCHIVED)}
							value={statValue(productsInactive.data?.count)}
							tint="accent"
							icon={<AppIcon name="danger" size={20} />}
						/>
						<SummaryStatCard
							label={statusLabel(ProductStatus.DRAFT)}
							value={statValue(productsDraft.data?.count)}
							tint="secondary"
							icon={<AppIcon name="document" size={20} />}
						/>
					</div>
				</section>
			) : null}

			{canReadPosts ? (
				<section className="adm-dashboard__section">
					<div className="adm-dashboard__section-head">
						<h2>動態</h2>
						<Link className="adm-dashboard__link" href={`${base}/posts`}>
							前往動態管理
							<AppIcon name="arrow-right" size={16} />
						</Link>
					</div>
					<div className="adm-dashboard__stats">
						<SummaryStatCard
							label="動態總數"
							value={statValue(postTotal)}
							tint="accent"
							icon={<AppIcon name="edit" size={20} />}
						/>
					</div>
				</section>
			) : null}
		</SellerPageShell>
	);
}

function useDelegatedPostTotal(enabled: boolean): number | null {
	const { summary } = useDelegatedSession();
	const storeId = summary?.target.storeId ?? "";
	const identity = summary
		? delegatedIdentityOf(summary)
		: DELEGATED_PENDING_IDENTITY;
	const repo = React.useMemo(
		() => (storeId ? createDelegatedPostRepo(delegatedFetch, storeId) : null),
		[storeId],
	);
	const query = useQuery({
		queryKey: queryKeys.delegated.posts(identity, { kind: "total" }),
		queryFn: () => {
			if (!repo) throw new Error("代行貼文資料層尚未就緒（缺少目標店家）");
			return repo.fetchPostCount();
		},
		enabled: enabled && repo !== null,
	});
	return enabled ? (query.data ?? null) : null;
}
