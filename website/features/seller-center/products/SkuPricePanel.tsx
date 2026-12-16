"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Drawer } from "@/components/shared/Drawer";
import Button from "@/components/ui/Button";
import { DrawerSkeleton } from "@/components/ui/DrawerSkeleton";
import { Input } from "@/components/ui/Input";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useProductRepo, useSellerDataScope } from "@/lib/seller-data/scope";
import { actionFailure, saveSkuPrices } from "./productActions";
import {
	initialPriceEdits,
	priceEditsValid,
	type SkuPriceEdit,
	type SkuPriceEdits,
	skuLabel,
} from "./skuPrice";

interface Props {
	productId: string | null;
	onClose: () => void;
	onSaved: () => void;
}

export default function SkuPricePanel({ productId, onClose, onSaved }: Props) {
	const t = useTranslations("sellerCenter.products.price");
	const scope = useSellerDataScope();
	const repo = useProductRepo();
	const queryClient = useQueryClient();
	const defaults = useDefaultErrorText();
	const detailKey = React.useMemo(
		() => scope.keys.products({ detail: productId }),
		[scope, productId],
	);
	const detail = useQuery({
		queryKey: detailKey,
		queryFn: ({ signal }) => repo.get(productId ?? "", { signal }),
		enabled: productId !== null,
		staleTime: 0,
		gcTime: 0,
		retry: false,
	});
	const product = detail.data;
	const [edits, setEdits] = React.useState<SkuPriceEdits>({});
	const [saving, setSaving] = React.useState(false);
	const [error, setError] = React.useState<string | null>(null);

	React.useEffect(() => {
		if (product) setEdits(initialPriceEdits(product));
	}, [product]);

	const update = (skuId: string, patch: Partial<SkuPriceEdit>) =>
		setEdits((prev) => ({
			...prev,
			[skuId]: { ...(prev[skuId] ?? { price: "", compareAt: "" }), ...patch },
		}));

	const valid = priceEditsValid(edits);

	const save = async () => {
		if (!product || saving) return;
		if (!valid) {
			setError(t("invalid"));
			return;
		}
		setSaving(true);
		setError(null);
		try {
			await saveSkuPrices(repo, product, edits);
			onSaved();
			onClose();
		} catch (e) {
			const failure = actionFailure(e, defaults);
			if (failure.kind === "conflict") {
				setError(t("conflict"));
				await queryClient.invalidateQueries({ queryKey: detailKey });
			} else {
				setError(failure.message);
			}
		} finally {
			setSaving(false);
		}
	};

	const footer = product ? (
		<div className="flex w-full justify-end">
			<Button
				size="sm"
				disabled={saving || !valid}
				isLoading={saving}
				loadingLabel={t("saving")}
				onClick={() => void save()}
			>
				{t("save")}
			</Button>
		</div>
	) : undefined;

	return (
		<Drawer
			open={productId !== null}
			onClose={onClose}
			side="right"
			title={t("title")}
			description={product?.title}
			className="max-w-md"
			footer={footer}
		>
			{detail.isError ? (
				<p className="m-0 text-sm" role="alert">
					{t("loadFailed")}
				</p>
			) : !product ? (
				<DrawerSkeleton />
			) : (
				<div className="flex flex-col gap-3">
					{product.skus.map((sku) => (
						<div
							key={sku.id}
							className="flex flex-col gap-3 rounded-hkui-lg border border-hk-border-soft p-4"
						>
							<strong className="text-sm font-semibold text-foreground">
								{skuLabel(sku) || t("defaultSku")}
							</strong>
							<div className="grid grid-cols-2 gap-3">
								<Input
									variant="bordered"
									size="lg"
									inputMode="numeric"
									label={t("price")}
									value={edits[sku.id]?.price ?? ""}
									onChange={(e) => update(sku.id, { price: e.target.value })}
								/>
								<Input
									variant="bordered"
									size="lg"
									inputMode="numeric"
									label={t("compareAt")}
									value={edits[sku.id]?.compareAt ?? ""}
									onChange={(e) =>
										update(sku.id, { compareAt: e.target.value })
									}
								/>
							</div>
						</div>
					))}
					{error && (
						<p className="m-0 text-sm text-danger" role="alert">
							{error}
						</p>
					)}
				</div>
			)}
		</Drawer>
	);
}
