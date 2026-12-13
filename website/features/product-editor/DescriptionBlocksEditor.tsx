"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Button from "@/components/ui/Button";
import { ImageUploader } from "@/components/ui/ImageUploader";
import { Input, Textarea } from "@/components/ui/Input";
import {
	type BlockDraft,
	type BlockType,
	emptyBlock,
	type ImageDraft,
	LIMITS,
} from "./model";
import { type UploadImage, useSingleImageUpload } from "./ProductGallery";

const BLOCK_TYPES: readonly BlockType[] = [
	"paragraph",
	"image",
	"list",
	"table",
];

function ImageBlock({
	image,
	onChange,
	upload,
	disabled,
	onBusyChange,
}: {
	image: ImageDraft;
	onChange: (next: (prev: ImageDraft) => ImageDraft) => void;
	upload: UploadImage;
	disabled?: boolean;
	onBusyChange?: (id: string, busy: boolean) => void;
}) {
	const t = useTranslations("productEditor.description");
	const single = useSingleImageUpload(upload);
	const uploadingNow = single.progress !== null;
	const busyId = `block:${image.key}`;
	React.useEffect(() => {
		onBusyChange?.(busyId, uploadingNow);
		return () => onBusyChange?.(busyId, false);
	}, [busyId, uploadingNow, onBusyChange]);
	return (
		<div className="flex flex-col gap-3">
			<ImageUploader
				variant="card"
				size="sm"
				accept="image/*"
				crop="product"
				value={image.previewUrl}
				uploading={single.progress !== null}
				progress={single.progress ?? undefined}
				disabled={disabled}
				error={single.error}
				onPick={(file) => {
					void single.pick(file).then((picked) => {
						if (picked) onChange((prev) => ({ ...picked, alt: prev.alt }));
					});
				}}
				onClear={() =>
					onChange((prev) => ({ key: prev.key, previewUrl: "", alt: prev.alt }))
				}
				fullWidth
			/>
			<Input
				variant="bordered"
				label={t("imageAlt")}
				value={image.alt}
				maxLength={LIMITS.altRunes}
				disabled={disabled}
				onChange={(e) => onChange((prev) => ({ ...prev, alt: e.target.value }))}
			/>
		</div>
	);
}

function ListBlock({
	items,
	onChange,
	disabled,
}: {
	items: string[];
	onChange: (items: string[]) => void;
	disabled?: boolean;
}) {
	const t = useTranslations("productEditor.description");
	return (
		<div className="flex flex-col gap-2">
			{items.map((item, i) => (
				<div key={i} className="flex items-end gap-2">
					<Input
						variant="bordered"
						wrapperClassName="flex-1"
						label={t("listItem", { n: i + 1 })}
						value={item}
						maxLength={LIMITS.listItemRunes}
						disabled={disabled}
						onChange={(e) =>
							onChange(items.map((x, j) => (j === i ? e.target.value : x)))
						}
					/>
					<Button
						type="button"
						variant="bordered"
						color="default"
						isIconOnly
						aria-label={t("removeListItem", { n: i + 1 })}
						disabled={disabled || items.length <= 1}
						onClick={() => onChange(items.filter((_, j) => j !== i))}
					>
						<AppIcon name="delete" size={16} />
					</Button>
				</div>
			))}
			<div>
				<Button
					type="button"
					variant="bordered"
					color="default"
					disabled={disabled || items.length >= LIMITS.listItems}
					onClick={() => onChange([...items, ""])}
				>
					{t("addListItem")}
				</Button>
			</div>
		</div>
	);
}

function TableBlock({
	rows,
	onChange,
	disabled,
}: {
	rows: string[][];
	onChange: (rows: string[][]) => void;
	disabled?: boolean;
}) {
	const t = useTranslations("productEditor.description");
	const cols = rows[0]?.length ?? 1;
	return (
		<div className="flex flex-col gap-2">
			<div className="flex flex-col gap-2 overflow-x-auto">
				{rows.map((row, r) => (
					<div key={r} className="flex items-end gap-2">
						{row.map((cell, c) => (
							<Input
								key={c}
								variant="bordered"
								wrapperClassName="min-w-[8rem] flex-1"
								label={t("cell", { row: r + 1, col: c + 1 })}
								value={cell}
								maxLength={LIMITS.tableCellRunes}
								disabled={disabled}
								onChange={(e) =>
									onChange(
										rows.map((rr, i) =>
											i === r
												? rr.map((x, j) => (j === c ? e.target.value : x))
												: rr,
										),
									)
								}
							/>
						))}
						<Button
							type="button"
							variant="bordered"
							color="default"
							isIconOnly
							aria-label={t("removeRow", { n: r + 1 })}
							disabled={disabled || rows.length <= 1}
							onClick={() => onChange(rows.filter((_, i) => i !== r))}
						>
							<AppIcon name="delete" size={16} />
						</Button>
					</div>
				))}
			</div>
			<div className="flex flex-wrap gap-2">
				<Button
					type="button"
					variant="bordered"
					color="default"
					disabled={disabled || rows.length >= LIMITS.tableRows}
					onClick={() =>
						onChange([...rows, Array.from({ length: cols }, () => "")])
					}
				>
					{t("addRow")}
				</Button>
				<Button
					type="button"
					variant="bordered"
					color="default"
					disabled={disabled || cols >= LIMITS.tableCells}
					onClick={() => onChange(rows.map((r) => [...r, ""]))}
				>
					{t("addColumn")}
				</Button>
				<Button
					type="button"
					variant="light"
					color="danger"
					disabled={disabled || cols <= 1}
					onClick={() => onChange(rows.map((r) => r.slice(0, -1)))}
				>
					{t("removeColumn")}
				</Button>
			</div>
		</div>
	);
}

export default function DescriptionBlocksEditor({
	blocks,
	onChange,
	upload,
	disabled,
	onBusyChange,
}: {
	blocks: BlockDraft[];
	onChange: (update: (prev: BlockDraft[]) => BlockDraft[]) => void;
	upload: UploadImage;
	disabled?: boolean;
	onBusyChange?: (id: string, busy: boolean) => void;
}) {
	const t = useTranslations("productEditor.description");
	const replace = (key: string, next: (b: BlockDraft) => BlockDraft) =>
		onChange((prev) => prev.map((b) => (b.key === key ? next(b) : b)));
	const move = (index: number, to: number) =>
		onChange((prev) => {
			if (to < 0 || to >= prev.length) return prev;
			const next = prev.slice();
			const [item] = next.splice(index, 1);
			if (item) next.splice(to, 0, item);
			return next;
		});

	return (
		<div className="flex flex-col gap-4">
			{blocks.map((block, i) => (
				<fieldset
					key={block.key}
					className="m-0 flex flex-col gap-3 rounded-lg border border-hk-border-soft p-4"
					disabled={disabled}
				>
					<legend className="px-1 text-sm font-semibold text-hk-heading">
						{t(`type.${block.type}`)}
					</legend>
					{block.type === "paragraph" && (
						<Textarea
							variant="bordered"
							label={t("paragraph")}
							value={block.text}
							minRows={3}
							onChange={(e) =>
								replace(block.key, (b) =>
									b.type === "paragraph" ? { ...b, text: e.target.value } : b,
								)
							}
						/>
					)}
					{block.type === "image" && (
						<ImageBlock
							image={block.image}
							upload={upload}
							disabled={disabled}
							onBusyChange={onBusyChange}
							onChange={(next) =>
								replace(block.key, (b) =>
									b.type === "image" ? { ...b, image: next(b.image) } : b,
								)
							}
						/>
					)}
					{block.type === "list" && (
						<ListBlock
							items={block.items}
							disabled={disabled}
							onChange={(items) =>
								replace(block.key, (b) =>
									b.type === "list" ? { ...b, items } : b,
								)
							}
						/>
					)}
					{block.type === "table" && (
						<TableBlock
							rows={block.rows}
							disabled={disabled}
							onChange={(rows) =>
								replace(block.key, (b) =>
									b.type === "table" ? { ...b, rows } : b,
								)
							}
						/>
					)}
					<div className="flex flex-wrap gap-2">
						<Button
							type="button"
							variant="light"
							color="default"
							disabled={disabled || i === 0}
							onClick={() => move(i, i - 1)}
						>
							{t("moveUp")}
						</Button>
						<Button
							type="button"
							variant="light"
							color="default"
							disabled={disabled || i === blocks.length - 1}
							onClick={() => move(i, i + 1)}
						>
							{t("moveDown")}
						</Button>
						<Button
							type="button"
							variant="light"
							color="danger"
							disabled={disabled}
							onClick={() =>
								onChange((prev) => prev.filter((b) => b.key !== block.key))
							}
						>
							{t("removeBlock")}
						</Button>
					</div>
				</fieldset>
			))}
			<div className="flex flex-wrap gap-2">
				{BLOCK_TYPES.map((type) => (
					<Button
						key={type}
						type="button"
						variant="bordered"
						color="default"
						disabled={disabled || blocks.length >= LIMITS.blocks}
						onClick={() => onChange((prev) => [...prev, emptyBlock(type)])}
					>
						{t(`add.${type}`)}
					</Button>
				))}
			</div>
		</div>
	);
}
