"use client";

import { ProductStatus } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { catalogProductStatus } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { BackLink } from "@/components/shared/BackLink";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import { Input, Select } from "@/components/ui/Input";
import type { CatalogCategory } from "@/lib/catalog/public";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import DescriptionBlocksEditor from "./DescriptionBlocksEditor";
import { type EditorIssue, LIMITS, LOW_STOCK_THRESHOLD_MAX } from "./model";
import OptionsSkuEditor from "./OptionsSkuEditor";
import ProductGallery from "./ProductGallery";
import SectionCard from "./SectionCard";
import { type SubmitIntent, useProductEditor } from "./useProductEditor";

function CategoryField({
	tree,
	value,
	onChange,
	failed,
	disabled,
}: {
	tree: CatalogCategory[];
	value: string;
	onChange: (id: string) => void;
	failed: boolean;
	disabled?: boolean;
}) {
	const t = useTranslations("productEditor.basic");
	const parentOf = tree.find((g) => g.children.some((c) => c.id === value));
	const [picked, setPicked] = React.useState<string>("");
	const groupId = parentOf?.id ?? picked;
	const group = tree.find((g) => g.id === groupId);
	return (
		<div className="grid grid-cols-1 gap-3 min-[640px]:grid-cols-2">
			<Select
				variant="bordered"
				label={t("categoryGroup")}
				isRequired
				value={groupId}
				disabled={disabled}
				errorMessage={failed ? t("categoriesFailed") : undefined}
				onChange={(e) => {
					setPicked(e.target.value);
					onChange("");
				}}
			>
				<option value="">{t("categoryPlaceholder")}</option>
				{tree.map((g) => (
					<option key={g.id} value={g.id}>
						{g.name}
					</option>
				))}
			</Select>
			<Select
				variant="bordered"
				label={t("categoryLeaf")}
				isRequired
				value={value}
				disabled={disabled || !group}
				onChange={(e) => onChange(e.target.value)}
			>
				<option value="">{t("categoryPlaceholder")}</option>
				{(group?.children ?? []).map((c) => (
					<option key={c.id} value={c.id}>
						{c.name}
					</option>
				))}
			</Select>
		</div>
	);
}

function Skeleton() {
	const t = useTranslations("productEditor");
	return (
		<div
			className="mx-auto w-full max-w-[960px] px-5 pt-6"
			aria-busy="true"
			role="status"
		>
			<div className="h-8 w-1/3 animate-pulse rounded-md bg-hk-surface-muted motion-reduce:animate-none" />
			<span className="visually-hidden">{t("loading")}</span>
		</div>
	);
}

function LoadFailure({
	notFound,
	backHref,
	onRetry,
}: {
	notFound: boolean;
	backHref: string;
	onRetry: () => void;
}) {
	const t = useTranslations("productEditor.loadFailure");
	return (
		<div
			className="grid min-h-64 place-items-center px-6 py-12 text-center"
			role={notFound ? "status" : "alert"}
		>
			<div className="max-w-sm">
				<h3 className="m-0 text-lg font-bold text-hk-heading">
					{notFound ? t("notFoundTitle") : t("failedTitle")}
				</h3>
				<p className="mb-5 mt-2 text-sm leading-6 text-hk-muted">
					{notFound ? t("notFoundBody") : t("failedBody")}
				</p>
				{notFound ? (
					<Link
						href={backHref}
						className="text-sm font-semibold text-hk-primary"
					>
						{t("back")}
					</Link>
				) : (
					<Button type="button" color="primary" onClick={onRetry}>
						{t("retry")}
					</Button>
				)}
			</div>
		</div>
	);
}

export default function ProductEditorPage({
	productId,
	backHref,
}: {
	productId?: string;
	backHref: string;
}) {
	const t = useTranslations("productEditor");
	const ut = useUiText();
	const editor = useProductEditor({ productId, backHref });
	const { draft, update, product, submitting } = editor;
	const [pendingIntent, setPendingIntent] = React.useState<SubmitIntent | null>(
		null,
	);

	if (editor.loadStatus === "loading") return <Skeleton />;
	if (editor.loadStatus === "notFound" || editor.loadStatus === "failed") {
		return (
			<LoadFailure
				notFound={editor.loadStatus === "notFound"}
				backHref={backHref}
				onRetry={() => void editor.reload()}
			/>
		);
	}

	const status = product?.status ?? ProductStatus.DRAFT;
	const busy = submitting !== null;
	const readOnly = !editor.canWrite;
	const issueText = (i: EditorIssue) => t(`issues.${i.code}`, i.params);
	const messages = [
		...editor.issues.map(issueText),
		...Object.values(editor.failure?.fields ?? {}),
		...(editor.failure?.message ? [editor.failure.message] : []),
	];

	const run = async (intent: SubmitIntent) => {
		setPendingIntent(intent);
		await editor.submit(intent);
		setPendingIntent(null);
	};

	const saveIntent: SubmitIntent = "save";
	const statusIntent: SubmitIntent =
		status === ProductStatus.ACTIVE ? "unpublish" : "publish";

	return (
		<div className="product-form-page mx-auto w-full max-w-[960px] px-5 pt-6 pb-[calc(120px+var(--hkui-space-6))]">
			<header className="mb-5 flex flex-col gap-[6px]">
				<BackLink
					fallbackHref={backHref}
					className="inline-flex items-center gap-1 w-fit text-sm text-hk-muted hover:text-hk-primary no-underline py-1 transition-colors duration-150"
					aria-label={t("back")}
				>
					<AppIcon name="arrow-left" size={14} />
					{t("back")}
				</BackLink>
				<div className="flex items-center gap-3">
					<h1 className="font-sans text-3xl font-bold tracking-tight text-hk-heading m-0">
						{product ? t("titleEdit") : t("titleCreate")}
					</h1>
					<span
						className="text-xs font-semibold px-2.5 py-1 rounded-full bg-hk-surface-muted text-hk-muted dark:bg-white/8"
						data-testid="product-status"
					>
						{optionalText(ut, catalogProductStatus(status))}
					</span>
				</div>
				{readOnly && (
					<p className="m-0 text-sm text-hk-muted" role="note">
						{t("readOnly")}
					</p>
				)}
			</header>

			<form
				className="product-editor-form flex flex-col gap-5 min-w-0"
				onSubmit={(e) => {
					e.preventDefault();
					if (!readOnly) void run(saveIntent);
				}}
			>
				<SectionCard
					id="section-basic"
					title={t("basic.title")}
					description={t("basic.description")}
				>
					<Input
						variant="bordered"
						size="lg"
						label={t("basic.name")}
						isRequired
						value={draft.title}
						disabled={readOnly}
						maxLength={LIMITS.titleRunes}
						onChange={(e) => update({ title: e.target.value })}
						description={t("basic.nameCount", {
							count: [...draft.title].length,
							max: LIMITS.titleRunes,
						})}
					/>
					<CategoryField
						tree={editor.categories}
						value={draft.categoryId}
						failed={editor.categoriesFailed}
						disabled={readOnly}
						onChange={(id) => update({ categoryId: id })}
					/>
					<Input
						variant="bordered"
						label={t("basic.hashtags")}
						value={draft.hashtags}
						disabled={readOnly}
						description={t("basic.hashtagsHint", { max: LIMITS.hashtags })}
						onChange={(e) => update({ hashtags: e.target.value })}
					/>
				</SectionCard>

				<SectionCard
					id="section-images"
					title={t("gallery.title")}
					description={t("gallery.description", { max: LIMITS.galleryItems })}
				>
					<ProductGallery
						images={draft.gallery}
						max={LIMITS.galleryItems}
						upload={editor.upload}
						disabled={readOnly}
						aiEnhance={editor.canEnhanceImages}
						onBusyChange={editor.reportUpload}
						onChange={(fn) => update((prev) => ({ gallery: fn(prev.gallery) }))}
					/>
				</SectionCard>

				<SectionCard
					id="section-description"
					title={t("description.title")}
					description={t("description.description")}
				>
					<DescriptionBlocksEditor
						blocks={draft.description}
						upload={editor.upload}
						disabled={readOnly}
						onBusyChange={editor.reportUpload}
						onChange={(fn) =>
							update((prev) => ({ description: fn(prev.description) }))
						}
					/>
				</SectionCard>

				<SectionCard
					id="section-options"
					title={t("options.title")}
					description={t("options.description")}
				>
					<OptionsSkuEditor
						draft={draft}
						disabled={readOnly}
						onChange={update}
					/>
				</SectionCard>

				<SectionCard
					id="section-shipping"
					title={t("shipping.title")}
					description={t("shipping.description")}
				>
					<Select
						variant="bordered"
						label={t("shipping.profile")}
						value={draft.shippingProfileId}
						disabled={readOnly}
						errorMessage={
							editor.shippingProfilesFailed ? t("shipping.failed") : undefined
						}
						onChange={(e) => update({ shippingProfileId: e.target.value })}
					>
						{editor.shippingProfiles.map((p) => (
							<option key={p.profileId} value={p.isDefault ? "" : p.profileId}>
								{p.isDefault
									? t("shipping.defaultOption", { name: p.name })
									: p.name}
							</option>
						))}
					</Select>
				</SectionCard>

				<SectionCard
					id="section-advanced"
					title={t("advanced.title")}
					description={t("advanced.description")}
				>
					<Input
						variant="bordered"
						inputMode="numeric"
						label={t("advanced.lowStock")}
						value={draft.lowStockThreshold}
						disabled={readOnly}
						description={t("advanced.lowStockHint", {
							max: LOW_STOCK_THRESHOLD_MAX,
						})}
						onChange={(e) => update({ lowStockThreshold: e.target.value })}
					/>
				</SectionCard>

				{editor.failure?.conflict && (
					<div
						className="m-0 py-3 px-4 bg-hk-danger/10 text-hk-danger rounded-md text-sm flex flex-wrap items-center gap-3"
						role="alert"
					>
						<span>{t("conflict.message")}</span>
						<Button
							type="button"
							variant="bordered"
							color="default"
							onClick={() => void editor.reload()}
						>
							{t("conflict.reload")}
						</Button>
						<Button
							type="button"
							variant="bordered"
							color="default"
							onClick={() => void editor.keepMine()}
						>
							{t("conflict.keepMine")}
						</Button>
					</div>
				)}
				{messages.length > 0 && (
					<div
						className="m-0 py-3 px-4 bg-hk-danger/10 text-hk-danger rounded-md text-sm"
						role="alert"
					>
						<ul className="m-0 ps-5 list-disc flex flex-col gap-1">
							{messages.map((m) => (
								<li key={m}>{m}</li>
							))}
						</ul>
					</div>
				)}
			</form>

			<div
				className="fixed left-0 right-0 bottom-0 bg-hk-surface-card border-t border-hk-border-soft shadow-hk-lift px-5 py-3 flex gap-4 justify-between items-center z-[var(--z-sticky)] dark:bg-white/4 dark:border-[#f5dea5]/14"
				role="toolbar"
			>
				<div className="flex flex-col gap-[2px] min-w-0 max-[640px]:hidden">
					<strong className="text-base font-semibold text-hk-heading whitespace-nowrap overflow-hidden text-ellipsis">
						{draft.title || t("untitled")}
					</strong>
				</div>
				{editor.uploading && (
					<p className="m-0 text-sm text-hk-muted" role="status">
						{t("uploadingHint")}
					</p>
				)}
				<div className="flex gap-2 flex-wrap justify-end max-[640px]:w-full max-[640px]:[&>*]:flex-1">
					<Button
						href={backHref}
						variant="bordered"
						color="default"
						disabled={busy}
					>
						{t("actions.cancel")}
					</Button>
					{!readOnly && (
						<Button
							variant="bordered"
							disabled={busy || editor.uploading}
							isLoading={pendingIntent === "save"}
							loadingLabel={t("progress.save")}
							onClick={() => void run("save")}
						>
							{t("actions.save")}
						</Button>
					)}
					{!readOnly && editor.canPublish && (
						<Button
							variant={statusIntent === "publish" ? undefined : "bordered"}
							color={statusIntent === "publish" ? "primary" : "danger"}
							disabled={busy || editor.uploading}
							isLoading={pendingIntent === statusIntent}
							loadingLabel={t(`progress.${statusIntent}`)}
							onClick={() => void run(statusIntent)}
						>
							{t(`actions.${statusIntent}`)}
						</Button>
					)}
				</div>
			</div>
		</div>
	);
}
