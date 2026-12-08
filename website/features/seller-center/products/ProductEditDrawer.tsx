"use client";

import * as React from "react";
import { Drawer } from "@/components/shared/Drawer";
import Button from "@/components/ui/Button";
import { DrawerSkeleton } from "@/components/ui/DrawerSkeleton";
import { Input } from "@/components/ui/Input";
import { ossImageUrl } from "@/lib/media/cdn";
import type { SellerProductDetail } from "@/lib/products/seller-repo";
import ShelfStatusControl from "../components/ShelfStatusControl";
import { resolveStatusButtons } from "./adapters/productFormAdapter";
import ProductFormSections, {
	LOCKED_SURFACE_CLASS,
	LockedOverlay,
	ProductFormErrors,
} from "./components/ProductFormSections";
import ProductLoadFailure from "./components/ProductLoadFailure";
import { useProductForm } from "./hooks/useProductForm";

export function openDrawerOnPlainClick(
	e: React.MouseEvent,
	open: () => void,
): void {
	if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0)
		return;
	e.preventDefault();
	e.stopPropagation();
	open();
}

interface Props {
	productId: string | null;

	expanded: boolean;
	onClose: () => void;
	onToggleExpanded: () => void;

	onMutated?: () => void;
	onPublishFailed?: () => void;
}

export default function ProductEditDrawer({
	productId,
	expanded,
	onClose,
	onToggleExpanded,
	onMutated,
	onPublishFailed,
}: Props) {
	const form = useProductForm({
		mode: "edit",
		productId: productId ?? undefined,
		onMutated,
		onPublishFailed,
	});
	const [pendingSubmitAction, setPendingSubmitAction] = React.useState<
		Parameters<typeof form.submit>[0] | null
	>(null);

	const { submit } = form;
	const submitAndClose = React.useCallback(
		async (action: Parameters<typeof submit>[0]) => {
			const succeeded = await submit(action);
			if (succeeded) onClose();
			return succeeded;
		},
		[submit, onClose],
	);
	const submitFromButton = React.useCallback(
		async (action: Parameters<typeof submit>[0]) => {
			if (form.submitting) return;
			setPendingSubmitAction(action);
			try {
				const succeeded = await submitAndClose(action);
				if (!succeeded) setPendingSubmitAction(null);
			} catch (error) {
				setPendingSubmitAction(null);
				throw error;
			}
		},
		[form.submitting, submitAndClose],
	);

	const ready = !!productId && !form.loading && form.loadStatus === "ready";
	const locked = ready && Number(form.draft.status ?? 0) === 1;

	const { primary, secondary } = resolveStatusButtons(
		"edit",
		Number(form.draft.status ?? 0),
	);

	const handleShelfToggle = (target: "4003" | "4004") => {
		if (target === "4003") {
			void form.unshelf();
		} else {
			void submitAndClose("publish");
		}
	};

	const footer = ready ? (
		<div className="flex w-full items-center justify-between gap-3">
			<Button
				type="button"
				variant="bordered"
				color="default"
				size="sm"
				disabled={form.submitting}
				onClick={onToggleExpanded}
			>
				{expanded ? "收合" : "展開編輯更多"}
			</Button>
			{!locked && (
				<div className="flex gap-2">
					<Button
						variant="bordered"
						size="sm"
						disabled={form.submitting}
						isLoading={
							form.submitting && pendingSubmitAction === primary.action
						}
						loadingLabel={`${primary.label}中…`}
						onClick={() => void submitFromButton(primary.action)}
					>
						{primary.label}
					</Button>
					{secondary && (
						<Button
							size="sm"
							disabled={form.submitting}
							isLoading={
								form.submitting && pendingSubmitAction === secondary.action
							}
							loadingLabel={`${secondary.label}中…`}
							onClick={() => void submitFromButton(secondary.action)}
						>
							{secondary.label}
						</Button>
					)}
				</div>
			)}
		</div>
	) : undefined;

	return (
		<Drawer
			open={!!productId}
			onClose={onClose}
			onMutated={onMutated}
			side="right"
			title={expanded ? "編輯商品" : "快速編輯"}
			description={ready ? form.draft.name || "未命名商品" : undefined}
			className={`overflow-clip transition-[max-width] duration-300 ease-[var(--hkui-ease)] ${
				expanded ? "max-w-3xl" : "max-w-md"
			}`}
			footer={footer}
		>
			{!ready &&
			!form.loading &&
			(form.loadStatus === "failed" || form.loadStatus === "notFound") ? (
				<ProductLoadFailure
					status={form.loadStatus}
					onRetry={() => void form.reload()}
				/>
			) : !ready ? (
				<DrawerSkeleton />
			) : (
				<div className="flex flex-col gap-5">
					<ProductSummary
						draft={form.draft}
						busy={form.submitting && pendingSubmitAction === null}
						onToggleShelf={
							form.submitting && pendingSubmitAction !== null
								? undefined
								: handleShelfToggle
						}
					/>
					<LockableContent locked={locked}>
						{expanded ? (
							<ProductFormSections variant="drawer" form={form} />
						) : (
							<QuickSkuFields form={form} />
						)}
					</LockableContent>
					{!expanded && !locked && (
						<p className="m-0 text-xs text-hk-muted">
							只調整原價與庫存即可直接儲存；名稱、圖片、描述、認證等請按「展開編輯更多」。
						</p>
					)}
				</div>
			)}
		</Drawer>
	);
}

function ProductSummary({
	draft,
	busy,
	onToggleShelf,
}: {
	draft: SellerProductDetail;
	busy: boolean;
	onToggleShelf?: (target: "4003" | "4004") => void;
}) {
	const mainImage = draft.main_image || draft.images?.[0]?.url || "";
	return (
		<div className="flex items-center gap-3">
			<span className="grid size-14 shrink-0 place-items-center overflow-hidden rounded-hkui-lg bg-hk-surface-muted dark:bg-white/6">
				{mainImage ? (
					// biome-ignore lint/performance/noImgElement: Seller product images may be remote API URLs.
					<img
						src={ossImageUrl(mainImage, "productThumb")}
						alt=""
						className="size-full object-cover"
						loading="lazy"
					/>
				) : (
					<span aria-hidden="true" />
				)}
			</span>
			<div className="flex min-w-0 flex-col items-start gap-1.5">
				<strong className="truncate text-sm font-bold text-hk-heading">
					{draft.name || "未命名商品"}
				</strong>

				<ShelfStatusControl
					status={draft.status}
					busy={busy}
					onToggle={onToggleShelf}
				/>
			</div>
		</div>
	);
}

function QuickSkuFields({ form }: { form: ReturnType<typeof useProductForm> }) {
	const skus = form.draft.skus ?? [];
	const single = skus.length <= 1;

	return (
		<div className="flex flex-col gap-3">
			{skus.map((sku, i) => (
				<div
					// biome-ignore lint/suspicious/noArrayIndexKey: SKUs have no stable client-side id; index identifies the row's position in the form
					key={i}
					className="flex flex-col gap-3 rounded-hkui-lg border border-hk-border-soft p-4 dark:border-[#f5dea5]/14"
				>
					<strong className="text-sm font-semibold text-foreground">
						{sku.sku_name?.trim() || (single ? "預設規格" : `規格 ${i + 1}`)}
					</strong>
					<div className="grid grid-cols-2 gap-3">
						<Input
							variant="bordered"
							size="lg"
							type="number"
							min="0"
							label="原價 (NT$)"
							value={Number(sku.price) > 0 ? String(sku.price) : ""}
							placeholder="0"
							onChange={(e) => form.updateSku(i, { price: e.target.value })}
						/>
						<Input
							variant="bordered"
							size="lg"
							type="number"
							min="0"
							label="庫存"
							value={Number(sku.stock) > 0 ? String(sku.stock) : ""}
							placeholder="0"
							onChange={(e) =>
								form.updateSku(i, { stock: Number(e.target.value) })
							}
						/>
					</div>
				</div>
			))}

			<ProductFormErrors errors={form.errors} />
		</div>
	);
}

function LockableContent({
	locked,
	children,
}: {
	locked: boolean;
	children: React.ReactNode;
}) {
	if (!locked) return <>{children}</>;
	return (
		<div className="relative">
			<div className={LOCKED_SURFACE_CLASS} aria-hidden="true">
				{children}
			</div>
			<LockedOverlay />
		</div>
	);
}
