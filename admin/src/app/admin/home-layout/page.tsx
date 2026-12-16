"use client";

import { create } from "@bufbuild/protobuf";
import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import { submitError } from "@hawkr/api/connect/submit";
import { CatalogAdminService } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import {
	DiscoveryAdminService,
	type HomeBlock,
	type HomeBlockInput,
	HomeBlockInputSchema,
} from "@hawkr/api/gen/hawkr/admin/discovery/v1alpha1/discovery_pb";
import { HomeBlockKind } from "@hawkr/api/gen/hawkr/discovery/v1alpha1/discovery_pb";
import { discoveryHomeBlockKind } from "@hawkr/ui-text/keys";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";
import { useCallback, useEffect, useMemo, useState } from "react";
import {
	ConflictRow,
	FieldErrorText,
	VersionConflictNotice,
} from "@/components/connect/FormFeedback";
import { Button } from "@/components/UI";
import { errorMessage } from "@/lib/error-text";
import { staffTextOrUnknown } from "@/lib/ui-text";
import {
	exactFieldErrorAtPath,
	fieldErrorAtPath,
	handleSubmitFailure,
	homeLayoutReplaceRequest,
	moveHomeBlock,
	reindexHomeBlockFieldErrors,
} from "../collections/collection-layout";

type DraftBlock = {
	clientId: string;
	kind: HomeBlockKind;
	collectionId: string;
	titleZhTw: string;
	titleEn: string;
	introZhTw: string;
	introEn: string;
};

let draftBlockSequence = 0;

function nextDraftBlockId(): string {
	draftBlockSequence += 1;
	return `home-block-${draftBlockSequence}`;
}

const kinds = [
	HomeBlockKind.COLLECTION,
	HomeBlockKind.RECOMMENDED_SELLERS,
	HomeBlockKind.POSTS,
];
const inputClass =
	"min-h-11 w-full rounded-[var(--admin-radius-control)] border border-[var(--hk-border)] bg-[var(--hk-paper)] px-3 text-sm text-[var(--hk-ink)] focus-visible:outline-2 focus-visible:outline-[var(--admin-primary-strong)]";
const labelClass = "grid gap-1.5 text-sm font-semibold text-[var(--hk-body)]";
const cardClass =
	"grid gap-4 rounded-[var(--admin-radius-card)] border border-[var(--hk-border)] bg-[var(--hk-paper)] p-5";

function CollectionPicker({
	index,
	value,
	collections,
	onChange,
	fieldErrors,
}: {
	index: number;
	value: string;
	collections: Array<{ id: string; name: string }>;
	onChange: (value: string) => void;
	fieldErrors: Record<string, string>;
}) {
	return (
		<label className={labelClass}>
			商品集合
			<select
				className={inputClass}
				value={value}
				onChange={(event) => onChange(event.target.value)}
			>
				<option value="">選擇商品集合</option>
				{collections.map((collection) => (
					<option key={collection.id} value={collection.id}>
						{collection.name}
					</option>
				))}
			</select>
			<FieldErrorText
				message={fieldErrorAtPath(
					fieldErrors,
					`blocks[${index}].collection_id`,
				)}
			/>
		</label>
	);
}

function toDraft(block: HomeBlock): DraftBlock {
	return {
		clientId: nextDraftBlockId(),
		kind: block.kind,
		collectionId: block.collectionId ?? "",
		titleZhTw: block.titleZhTw,
		titleEn: block.titleEn,
		introZhTw: block.introZhTw,
		introEn: block.introEn,
	};
}

function toInput(block: DraftBlock): HomeBlockInput {
	return create(HomeBlockInputSchema, {
		kind: block.kind,
		collectionId:
			block.kind === HomeBlockKind.COLLECTION
				? block.collectionId.trim()
				: undefined,
		titleZhTw: block.titleZhTw.trim(),
		titleEn: block.titleEn.trim(),
		introZhTw: block.introZhTw.trim(),
		introEn: block.introEn.trim(),
	});
}

export default function HomeLayoutPage() {
	const transport = useTransport();
	const discoveryClient = useMemo(
		() => createClient(DiscoveryAdminService, transport),
		[transport],
	);
	const catalogClient = useMemo(
		() => createClient(CatalogAdminService, transport),
		[transport],
	);
	const [blocks, setBlocks] = useState<DraftBlock[]>([]);
	const [etag, setEtag] = useState("");
	const [collections, setCollections] = useState<
		Array<{ id: string; name: string }>
	>([]);
	const [latest, setLatest] = useState<{ blocks: HomeBlock[]; etag: string }>();
	const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
	const [error, setError] = useState("");
	const [loading, setLoading] = useState(true);
	const [saving, setSaving] = useState(false);

	const load = useCallback(async () => {
		setLoading(true);
		setError("");
		try {
			const layout = await discoveryClient.getHomeLayout({});
			const pages = [] as Array<{ id: string; name: string }>;
			let pageToken = "";
			do {
				const page = await catalogClient.listCollections({
					pageSize: 100,
					pageToken,
				});
				pages.push(...page.collections.map(({ id, name }) => ({ id, name })));
				pageToken = page.nextPageToken;
			} while (pageToken);
			setBlocks(layout.blocks.map(toDraft));
			setEtag(layout.etag);
			setCollections(pages);
		} catch (caught) {
			setError(errorMessage(caught));
		} finally {
			setLoading(false);
		}
	}, [catalogClient, discoveryClient]);

	useEffect(() => {
		void load();
	}, [load]);

	const updateBlock = (
		index: number,
		key: keyof DraftBlock,
		value: string | HomeBlockKind,
	) => {
		setBlocks((current) =>
			current.map((block, blockIndex) =>
				blockIndex === index ? { ...block, [key]: value } : block,
			),
		);
		setFieldErrors((current) => {
			const next = { ...current };
			const field = key.replace(
				/[A-Z]/g,
				(letter) => `_${letter.toLowerCase()}`,
			);
			delete next[`blocks[${index}].${field}`];
			return next;
		});
	};

	const moveBlock = (from: number, to: number) => {
		const next = moveHomeBlock(blocks, from, to);
		setBlocks(next);
		setFieldErrors((current) =>
			reindexHomeBlockFieldErrors(current, blocks, next),
		);
	};

	const removeBlock = (index: number) => {
		const next = blocks.filter((_, blockIndex) => blockIndex !== index);
		setBlocks(next);
		setFieldErrors((current) =>
			reindexHomeBlockFieldErrors(current, blocks, next),
		);
	};

	const save = async (overwrite = false) => {
		setSaving(true);
		setError("");
		setFieldErrors({});
		try {
			await discoveryClient.replaceHomeLayout(
				homeLayoutReplaceRequest(
					blocks.map(toInput),
					overwrite && latest ? latest.etag : etag,
				),
			);
			await load();
			setLatest(undefined);
		} catch (caught) {
			const failure = submitError(
				caught,
				defaultErrorTextZhTW,
				DiscoveryAdminService.method.replaceHomeLayout,
			);
			await handleSubmitFailure(failure, {
				onConflict: async () => {
					try {
						const response = await discoveryClient.getHomeLayout({});
						setLatest({ blocks: response.blocks, etag: response.etag });
					} catch (reloadError) {
						setError(errorMessage(reloadError));
					}
				},
				onFields: (fields, message) => {
					setFieldErrors(fields);
					setError(message ?? "");
				},
				onMessage: (message) => setError(message),
			});
		} finally {
			setSaving(false);
		}
	};

	if (loading)
		return (
			<p role="status" className="p-6 text-[var(--hk-muted-text)]">
				載入首頁版面中…
			</p>
		);
	if (error && !etag)
		return (
			<div className="grid gap-4 p-6">
				<p role="alert">{error}</p>
				<Button variant="outline" onClick={() => void load()}>
					重新載入
				</Button>
			</div>
		);

	return (
		<div className="mx-auto grid max-w-5xl gap-5 p-5 text-[var(--hk-ink)]">
			<header className="flex flex-wrap items-center justify-between gap-3">
				<div>
					<h1 className="text-2xl font-bold">首頁版面</h1>
					<p className="mt-1 text-sm text-[var(--hk-muted-text)]">
						調整首頁區塊順序、種類與繁中／英文內容，最多 20 段。
					</p>
				</div>
				<span className="text-sm text-[var(--hk-muted-text)]">
					{blocks.length} / 20 段
				</span>
			</header>
			{latest && (
				<VersionConflictNotice
					title="首頁版面已由其他人更新"
					onOverwrite={() => void save(true)}
					onUseLatest={() => {
						setBlocks(latest.blocks.map(toDraft));
						setEtag(latest.etag);
						setLatest(undefined);
					}}
					busy={saving}
				>
					<ConflictRow label="目前區塊數" value={latest.blocks.length} />
					<ConflictRow
						label="目前順序"
						value={latest.blocks
							.map((block) =>
								staffTextOrUnknown(discoveryHomeBlockKind(block.kind)),
							)
							.join("、")}
					/>
				</VersionConflictNotice>
			)}
			{error && (
				<p
					role="alert"
					className="rounded-lg border border-[var(--admin-danger)] bg-[var(--admin-danger-soft)] p-3 text-[var(--admin-danger)]"
				>
					{error}
				</p>
			)}
			{blocks.length === 0 && (
				<p className="rounded-lg border border-[var(--hk-border)] bg-[var(--hk-paper)] p-5 text-sm text-[var(--hk-muted-text)]">
					首頁目前沒有區塊。
				</p>
			)}
			{blocks.map((block, index) => (
				<section
					key={block.clientId}
					className={cardClass}
					aria-label={`首頁區塊 ${index + 1}`}
				>
					<header className="flex flex-wrap items-center justify-between gap-2">
						<h2 className="text-lg font-bold">
							第 {index + 1} 段：
							{staffTextOrUnknown(discoveryHomeBlockKind(block.kind))}
						</h2>
						<div className="flex gap-2">
							<Button
								size="sm"
								variant="outline"
								disabled={index === 0}
								onClick={() => moveBlock(index, index - 1)}
							>
								上移
							</Button>
							<Button
								size="sm"
								variant="outline"
								disabled={index === blocks.length - 1}
								onClick={() => moveBlock(index, index + 1)}
							>
								下移
							</Button>
							<Button
								size="sm"
								variant="danger"
								onClick={() => removeBlock(index)}
							>
								移除
							</Button>
						</div>
					</header>
					<FieldErrorText
						message={exactFieldErrorAtPath(fieldErrors, `blocks[${index}]`)}
					/>
					<label className={labelClass}>
						區塊種類
						<select
							className={inputClass}
							value={block.kind}
							onChange={(event) =>
								updateBlock(
									index,
									"kind",
									Number(event.target.value) as HomeBlockKind,
								)
							}
						>
							{kinds.map((kind) => (
								<option key={kind} value={kind}>
									{staffTextOrUnknown(discoveryHomeBlockKind(kind))}
								</option>
							))}
						</select>
						<FieldErrorText
							message={fieldErrorAtPath(fieldErrors, `blocks[${index}].kind`)}
						/>
					</label>
					{block.kind === HomeBlockKind.COLLECTION && (
						<CollectionPicker
							index={index}
							value={block.collectionId}
							collections={collections}
							fieldErrors={fieldErrors}
							onChange={(value) => updateBlock(index, "collectionId", value)}
						/>
					)}
					<div className="grid gap-4 sm:grid-cols-2">
						<label className={labelClass}>
							標題（繁體中文）
							<input
								className={inputClass}
								maxLength={100}
								value={block.titleZhTw}
								onChange={(event) =>
									updateBlock(index, "titleZhTw", event.target.value)
								}
								aria-invalid={Boolean(
									fieldErrorAtPath(fieldErrors, `blocks[${index}].title_zh_tw`),
								)}
							/>
							<FieldErrorText
								message={fieldErrorAtPath(
									fieldErrors,
									`blocks[${index}].title_zh_tw`,
								)}
							/>
						</label>
						<label className={labelClass}>
							標題（英文）
							<input
								className={inputClass}
								maxLength={100}
								value={block.titleEn}
								onChange={(event) =>
									updateBlock(index, "titleEn", event.target.value)
								}
								aria-invalid={Boolean(
									fieldErrorAtPath(fieldErrors, `blocks[${index}].title_en`),
								)}
							/>
							<FieldErrorText
								message={fieldErrorAtPath(
									fieldErrors,
									`blocks[${index}].title_en`,
								)}
							/>
						</label>
						<label className={labelClass}>
							介紹（繁體中文）
							<textarea
								className={`${inputClass} min-h-24 py-2`}
								maxLength={100}
								value={block.introZhTw}
								onChange={(event) =>
									updateBlock(index, "introZhTw", event.target.value)
								}
								aria-invalid={Boolean(
									fieldErrorAtPath(fieldErrors, `blocks[${index}].intro_zh_tw`),
								)}
							/>
							<FieldErrorText
								message={fieldErrorAtPath(
									fieldErrors,
									`blocks[${index}].intro_zh_tw`,
								)}
							/>
						</label>
						<label className={labelClass}>
							介紹（英文）
							<textarea
								className={`${inputClass} min-h-24 py-2`}
								maxLength={100}
								value={block.introEn}
								onChange={(event) =>
									updateBlock(index, "introEn", event.target.value)
								}
								aria-invalid={Boolean(
									fieldErrorAtPath(fieldErrors, `blocks[${index}].intro_en`),
								)}
							/>
							<FieldErrorText
								message={fieldErrorAtPath(
									fieldErrors,
									`blocks[${index}].intro_en`,
								)}
							/>
						</label>
					</div>
				</section>
			))}
			<FieldErrorText message={exactFieldErrorAtPath(fieldErrors, "blocks")} />
			<div className="flex flex-wrap justify-between gap-3">
				<Button
					variant="outline"
					disabled={blocks.length >= 20}
					onClick={() =>
						setBlocks((current) => [
							...current,
							{
								clientId: nextDraftBlockId(),
								kind: HomeBlockKind.COLLECTION,
								collectionId: "",
								titleZhTw: "",
								titleEn: "",
								introZhTw: "",
								introEn: "",
							},
						])
					}
				>
					新增區塊
				</Button>
				<Button
					loading={saving}
					disabled={!etag || blocks.length > 20}
					onClick={() => void save()}
				>
					儲存首頁版面
				</Button>
			</div>
		</div>
	);
}
