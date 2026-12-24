"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import { metadataList } from "@hawkr/api/connect/errors";
import {
	ContactKind,
	type PreviewProspectRequestSchema,
	type Prospect,
	type ProspectMatchReason,
	ProspectStatus,
	SellerProspectAdminService,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/prospect_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { GovernanceNoticeBanner } from "@/app/admin/merchants/[id]/GovernanceNotice";
import { Button, Dialog } from "@/components/UI";
import type { ActionResult } from "@/lib/connect-action";
import { localErrorText } from "@/lib/error-text";
import {
	contactKindText,
	matchReasonsText,
	primaryContactValue,
	prospectStatusText,
	vendorTypeText,
} from "@/lib/seller-prospects";
import "@/styles/pages/DelegatedOperations.css";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";

export type MatchDialogMode = "create" | "update" | "restore";

export function matchFoundIds(result: ActionResult): string[] | null {
	if (result.ok || result.kind !== "message") return null;
	if (result.reason !== ErrorReason.PROSPECT_MATCH_FOUND) return null;
	const ids = metadataList(result.metadata?.prospectIds);
	return ids.length > 0 ? ids : null;
}

export function taxIdHolderId(result: ActionResult): string | null {
	if (result.ok || result.kind !== "message") return null;
	if (result.reason !== ErrorReason.PROSPECT_TAX_ID_HELD) return null;
	return metadataList(result.metadata?.prospectIds)[0] ?? null;
}

export function keepConfirmed(
	confirmed: readonly string[],
	nextIds: readonly string[],
): string[] {
	return confirmed.filter((id) => nextIds.includes(id));
}

const TEXT = {
	title: "可能是同一家業者",
	create:
		"下列業者的聯絡方式與這次填寫的相同。是同一家的話請取消：進行中的請改去編輯它，已入駐的不需要再建立；確認都不是同一家，逐一勾選後再送出。",
	update:
		"下列業者的聯絡方式與這次修改後的相同。是同一家的話：進行中的可以與它合併，已入駐的請封存這筆；確認都不是同一家，逐一勾選後再儲存。",
	restore:
		"下列業者的聯絡方式與這筆相同。是同一家的話不需要還原；確認都不是同一家，逐一勾選後再還原。",
	confirm: {
		create: "確認不是同一家並建立",
		update: "確認不是同一家並儲存",
		restore: "確認不是同一家並還原",
	},
	distinct: "不是同一家",
	merge: "與這家合併",
	converted: "已入駐，不能合併",
	loading: "正在讀取相符的業者…",
	loadFailed: "無法讀取相符的業者。",
} as const;

interface MatchRow {
	id: string;
	prospect?: Prospect;

	reasons?: readonly ProspectMatchReason[];
}

export default function ProspectMatchDialog({
	mode,
	prospectIds,
	candidate,
	initiallyConfirmed,
	onConfirm,
	onMerge,
	onCancel,
}: {
	mode: MatchDialogMode;
	prospectIds: readonly string[];

	candidate: MessageInitShape<typeof PreviewProspectRequestSchema>;
	initiallyConfirmed: readonly string[];

	onConfirm: (ids: string[]) => Promise<void>;

	onMerge?: (other: Prospect) => void;
	onCancel: () => void;
}) {
	const transport = useTransport();
	const [confirmed, setConfirmed] = useState<ReadonlySet<string>>(
		() => new Set(keepConfirmed(initiallyConfirmed, prospectIds)),
	);
	const [submitting, setSubmitting] = useState(false);
	const [error, setError] = useState<string | null>(null);

	const rows = useQuery({
		queryKey: ["seller-prospects", "match-dialog", prospectIds, candidate],
		queryFn: async (): Promise<MatchRow[]> => {
			const client = createClient(SellerProspectAdminService, transport);
			const preview = await client.previewProspect(candidate);
			const reasonsById = new Map(
				preview.matches.flatMap((match) =>
					match.prospect ? [[match.prospect.id, match.matchedOn] as const] : [],
				),
			);
			return Promise.all(
				prospectIds.map(async (id): Promise<MatchRow> => {
					const fetched = await client.getProspect({ id });
					return {
						id,
						prospect: fetched.prospect,
						reasons: reasonsById.get(id),
					};
				}),
			);
		},
		retry: false,
	});

	const loaded = rows.data !== undefined;
	const allConfirmed = prospectIds.every((id) => confirmed.has(id));

	const toggle = (id: string, checked: boolean) => {
		setError(null);
		setConfirmed((prev) => {
			const next = new Set(prev);
			if (checked) next.add(id);
			else next.delete(id);
			return next;
		});
	};

	const submit = async () => {
		if (submitting || !loaded || !allConfirmed) return;
		setError(null);
		setSubmitting(true);
		try {
			await onConfirm([...prospectIds]);
		} catch (caught) {
			setError(localErrorText(caught) ?? null);
		} finally {
			setSubmitting(false);
		}
	};

	return (
		<Dialog
			title={TEXT.title}
			maxWidth={640}
			onClose={onCancel}
			busy={submitting}
			footer={
				<>
					<Button
						variant="outline"
						type="button"
						onClick={onCancel}
						disabled={submitting}
					>
						取消
					</Button>
					<Button
						variant="primary"
						type="button"
						onClick={() => void submit()}
						loading={submitting}
						disabled={!loaded || !allConfirmed}
					>
						{TEXT.confirm[mode]}
					</Button>
				</>
			}
		>
			<p className="adm-operation-field-note">{TEXT[mode]}</p>
			{rows.isLoading ? (
				<p
					aria-live="polite"
					style={{ fontSize: 13, color: "var(--gray-600)" }}
				>
					<MaterialSymbol name="progress_activity" /> {TEXT.loading}
				</p>
			) : rows.isError ? (
				<div>
					<GovernanceNoticeBanner
						notice={{ tone: "error", text: TEXT.loadFailed }}
					/>
					<Button variant="outline" onClick={() => void rows.refetch()}>
						重試
					</Button>
				</div>
			) : (
				<ul style={{ listStyle: "none", margin: 0, padding: 0 }}>
					{(rows.data ?? []).map((row) => (
						<MatchRowItem
							key={row.id}
							row={row}
							checked={confirmed.has(row.id)}
							disabled={submitting}
							onToggle={(checked) => toggle(row.id, checked)}
							onMerge={onMerge}
						/>
					))}
				</ul>
			)}
			{error ? (
				<GovernanceNoticeBanner notice={{ tone: "error", text: error }} />
			) : null}
		</Dialog>
	);
}

function MatchRowItem({
	row,
	checked,
	disabled,
	onToggle,
	onMerge,
}: {
	row: MatchRow;
	checked: boolean;
	disabled: boolean;
	onToggle: (checked: boolean) => void;
	onMerge?: (other: Prospect) => void;
}) {
	const prospect = row.prospect;
	const email = prospect
		? primaryContactValue(prospect.contacts, ContactKind.EMAIL)
		: "";
	const phone = prospect
		? primaryContactValue(prospect.contacts, ContactKind.PHONE)
		: "";
	return (
		<li
			style={{
				padding: "10px 14px",
				marginBottom: 8,
				border: "1px solid var(--gray-300)",
				borderRadius: 8,
			}}
		>
			<a
				href={`/admin/seller-prospects/${row.id}`}
				target="_blank"
				rel="noopener noreferrer"
				style={{ fontWeight: 600 }}
			>
				{prospect?.displayName || "（未命名）"}
			</a>
			<div style={{ fontSize: 13, color: "var(--gray-700)" }}>
				{prospect
					? `${vendorTypeText(prospect.vendorType)} · ${prospectStatusText(prospect.status)}`
					: null}
				{row.reasons ? ` · ${matchReasonsText(row.reasons)}` : null}
			</div>
			{email || phone ? (
				<div style={{ fontSize: 13, color: "var(--gray-700)" }}>
					{email ? `${contactKindText(ContactKind.EMAIL)} · ${email}` : null}
					{email && phone ? " ｜ " : null}
					{phone ? `${contactKindText(ContactKind.PHONE)} · ${phone}` : null}
				</div>
			) : null}
			<div style={{ display: "flex", alignItems: "center", gap: 16 }}>
				<label
					style={{
						display: "inline-flex",
						alignItems: "center",
						gap: 6,
						minHeight: 44,
						cursor: "pointer",
					}}
				>
					<input
						type="checkbox"
						checked={checked}
						disabled={disabled}
						onChange={(e) => onToggle(e.target.checked)}
						style={{ width: "auto", minWidth: 0 }}
					/>
					{TEXT.distinct}
				</label>
				{onMerge && prospect?.status === ProspectStatus.ACTIVE ? (
					<Button
						variant="outline"
						size="sm"
						type="button"
						disabled={disabled}
						onClick={() => onMerge(prospect)}
					>
						{TEXT.merge}
					</Button>
				) : null}
				{onMerge && prospect?.status === ProspectStatus.CONVERTED ? (
					<span style={{ fontSize: 13, color: "var(--gray-700)" }}>
						{TEXT.converted}
					</span>
				) : null}
			</div>
		</li>
	);
}
