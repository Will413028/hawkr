"use client";

import type { SellerProduct } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { createStockRepo } from "@/lib/products/stock";
import { useProductRepo, useSellerDataScope } from "@/lib/seller-data/scope";
import { skuLabel } from "../products/skuPrice";
import { skuStockLevel } from "./inventoryFilter";
import {
	adjustStock,
	createStockRequestIds,
	parseStockInput,
	STOCK_MAX,
	type StockResult,
	setStock,
} from "./stockActions";

interface Props {
	productId: string;
	canWrite: boolean;
	threshold: number | undefined;
	onChanged: () => void;
}

export default function SkuStockPanel({
	productId,
	canWrite,
	threshold,
	onChanged,
}: Props) {
	const t = useTranslations("sellerCenter.inventory");
	const scope = useSellerDataScope();
	const productRepo = useProductRepo();
	const queryClient = useQueryClient();
	const defaults = useDefaultErrorText();
	const stockRepo = React.useMemo(
		() => createStockRepo(scope.transport),
		[scope.transport],
	);
	const requestIds = React.useMemo(() => createStockRequestIds(), []);
	const deps = React.useMemo(
		() => ({ stock: stockRepo, defaults, requestIds }),
		[stockRepo, defaults, requestIds],
	);
	const detailKey = React.useMemo(
		() => scope.keys.products({ stockDetail: productId }),
		[scope, productId],
	);
	const detail = useQuery({
		queryKey: detailKey,
		queryFn: ({ signal }) => productRepo.get(productId, { signal }),
		staleTime: 0,
		retry: false,
	});
	const product = detail.data;
	const detailUpdatedAt = detail.dataUpdatedAt;
	React.useEffect(() => {
		void detailUpdatedAt;
		requestIds.clear();
	}, [detailUpdatedAt, requestIds]);
	const [drafts, setDrafts] = React.useState<Record<string, string>>({});
	const [busySku, setBusySku] = React.useState<string | null>(null);
	const [notes, setNotes] = React.useState<Record<string, string>>({});

	const note = (skuId: string, value: string | null) =>
		setNotes((prev) => {
			const next = { ...prev };
			if (value) next[skuId] = value;
			else delete next[skuId];
			return next;
		});

	const finish = async (skuId: string, result: StockResult) => {
		if (result.kind === "ok") {
			queryClient.setQueryData<SellerProduct>(detailKey, (prev) =>
				prev
					? {
							...prev,
							skus: prev.skus.map((s) => (s.id === skuId ? result.sku : s)),
						}
					: prev,
			);
			setDrafts((prev) => {
				const next = { ...prev };
				delete next[skuId];
				return next;
			});
			note(skuId, null);
			onChanged();
			return;
		}
		if (result.kind === "mismatch") {
			setDrafts((prev) => {
				const next = { ...prev };
				delete next[skuId];
				return next;
			});
			note(skuId, t("mismatch", { current: result.current }));
			await queryClient.invalidateQueries({ queryKey: detailKey });
			onChanged();
			return;
		}
		note(skuId, result.message);
	};

	const act = async (
		skuId: string,
		run: () => Promise<StockResult>,
	): Promise<void> => {
		if (busySku !== null) return;
		setBusySku(skuId);
		try {
			await finish(skuId, await run());
		} finally {
			setBusySku(null);
		}
	};

	if (detail.isError) {
		return (
			<p className="m-0 text-sm" role="alert">
				{t("loadFailed")}
			</p>
		);
	}
	if (!product) {
		return (
			<p className="m-0 text-sm" role="status">
				{t("loadingSkus")}
			</p>
		);
	}

	return (
		<ul className="m-0 flex list-none flex-col gap-2 p-0">
			{product.skus.map((sku) => {
				const label = skuLabel(sku) || t("defaultSku");
				const level = skuStockLevel(sku.stockQty, threshold);
				const draft = drafts[sku.id] ?? String(sku.stockQty);
				const parsed = parseStockInput(draft);
				const busy = busySku !== null;
				const skuNote = notes[sku.id];
				return (
					<li
						key={sku.id}
						className="flex flex-col gap-2 rounded-hkui-lg border border-hk-border-soft p-3"
					>
						<div className="flex flex-wrap items-center justify-between gap-2">
							<strong className="text-sm font-semibold text-foreground">
								{label}
							</strong>
							<span
								className={
									level === "ok"
										? "seller-orders__status seller-orders__status--complete"
										: "seller-orders__status seller-orders__status--pending"
								}
							>
								{t(`level.${level}`)}
							</span>
						</div>
						{canWrite ? (
							<div className="flex flex-wrap items-end gap-2">
								<Button
									size="sm"
									variant="bordered"
									aria-label={t("decrease", { name: label })}
									disabled={busy || sku.stockQty <= 0}
									isLoading={busySku === sku.id}
									loadingLabel={t("saving")}
									onClick={() =>
										void act(sku.id, () => adjustStock(deps, sku, -1))
									}
								>
									-1
								</Button>
								<Input
									variant="bordered"
									size="sm"
									inputMode="numeric"
									aria-label={t("quantityOf", { name: label })}
									value={draft}
									onChange={(e) =>
										setDrafts((prev) => ({
											...prev,
											[sku.id]: e.target.value,
										}))
									}
								/>
								<Button
									size="sm"
									variant="bordered"
									aria-label={t("increase", { name: label })}
									disabled={busy || sku.stockQty >= STOCK_MAX}
									isLoading={busySku === sku.id}
									loadingLabel={t("saving")}
									onClick={() =>
										void act(sku.id, () => adjustStock(deps, sku, 1))
									}
								>
									+1
								</Button>
								<Button
									size="sm"
									disabled={busy || parsed === null || parsed === sku.stockQty}
									isLoading={busySku === sku.id}
									loadingLabel={t("saving")}
									onClick={() =>
										parsed !== null &&
										void act(sku.id, () => setStock(deps, sku, parsed))
									}
								>
									{t("set")}
								</Button>
							</div>
						) : (
							<span className="text-sm">
								{t("stockUnits", { count: sku.stockQty })}
							</span>
						)}
						{skuNote && (
							<p className="m-0 text-sm text-danger" role="alert">
								{skuNote}
							</p>
						)}
					</li>
				);
			})}
		</ul>
	);
}
