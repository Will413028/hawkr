"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { GovernanceNote } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useState } from "react";
import { noteError } from "@/app/admin/measures/measure-actions";
import { GovernanceNoticeBanner } from "@/app/admin/merchants/[id]/GovernanceNotice";
import { AdminReference } from "@/components/reference/Reference";
import { Button } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import {
	currentPage,
	currentToken,
	firstPage,
	nextPage,
	previousPage,
} from "@/lib/keyset-pages";
import { severityChangeText } from "./notes";

export interface NotesQuery {
	data: { notes: GovernanceNote[]; nextPageToken: string } | undefined;
	isLoading: boolean;
	isError: boolean;
	isFetching: boolean;
	error: unknown;
	refetch: () => unknown;
}

export interface NotesCreate {
	create: (body: string) => Promise<unknown>;
	isPending: boolean;
}

export interface NotesSectionProps {
	titleId: string;

	bodyId: string;

	scopeId: string;

	useNotes: (scopeId: string, pageToken: string) => NotesQuery;

	useCreateNote: (scopeId: string) => NotesCreate;
}

export default function NotesSection({
	titleId,
	bodyId,
	scopeId,
	useNotes,
	useCreateNote,
}: NotesSectionProps) {
	const [pageTokens, setPageTokens] = useState(firstPage);
	const [body, setBody] = useState("");
	const [error, setError] = useState<string | null>(null);
	const list = useNotes(scopeId, currentToken(pageTokens));
	const { create, isPending } = useCreateNote(scopeId);
	const notes = list.data?.notes ?? [];
	const nextPageToken = list.data?.nextPageToken ?? "";
	const page = currentPage(pageTokens);

	const submit = async () => {
		if (isPending) return;
		const invalid = noteError(body);
		if (invalid) {
			setError(invalid);
			return;
		}
		setError(null);
		try {
			await create(body);
			setBody("");
		} catch (caught) {
			setError(
				connectErrorText(
					caught,
					"新增註記失敗，註記沒有送出；請確認網路狀態後再試一次。",
				),
			);
		}
	};

	return (
		<section className="detail-card" aria-labelledby={titleId}>
			<div className="section-title">
				<MaterialSymbol name="sticky_note_2" />
				<h2 id={titleId}>內部註記</h2>
			</div>
			<div className="card-body">
				<p className="adm-operation-field-note">
					只有後台看得到。送出後不能修改或刪除，要更正請再寫一則。不要寫檢舉人的聯絡方式。
				</p>
				{list.isLoading ? (
					<p role="status">載入中...</p>
				) : list.isError ? (
					<div className="tab-empty-state" role="alert">
						<MaterialSymbol name="error" />
						<span>{connectErrorText(list.error, "註記讀取失敗")}</span>
						<Button variant="outline" onClick={() => void list.refetch()}>
							重試
						</Button>
					</div>
				) : notes.length === 0 ? (
					<p>還沒有註記</p>
				) : (
					<ol style={{ listStyle: "none", padding: 0, margin: 0 }}>
						{notes.map((note) => (
							<li key={note.id} style={{ marginBottom: 12 }}>
								<div className="adm-operation-field-note">
									<AdminReference id={note.createdByAdminId} />・
									{note.createTime
										? formatDateTimeShort(timestampDate(note.createTime))
										: "-"}
								</div>
								{note.severityChange && (
									<div style={{ fontWeight: 700 }}>
										{severityChangeText(note.severityChange)}
									</div>
								)}
								<div style={{ whiteSpace: "pre-wrap" }}>{note.body}</div>
							</li>
						))}
					</ol>
				)}
				{(page > 1 || nextPageToken) && (
					<div style={{ display: "flex", gap: 8, margin: "8px 0" }}>
						<Button
							variant="outline"
							disabled={page <= 1 || list.isFetching}
							onClick={() => setPageTokens(previousPage(pageTokens))}
						>
							上一頁
						</Button>
						<Button
							variant="outline"
							disabled={!nextPageToken || list.isFetching}
							onClick={() => setPageTokens(nextPage(pageTokens, nextPageToken))}
						>
							下一頁
						</Button>
					</div>
				)}
				<textarea
					id={bodyId}
					aria-label="內部註記"
					className="form-textarea"
					rows={3}
					placeholder="寫下調查經過或判斷依據（最多 2000 字）"
					value={body}
					disabled={isPending}
					onChange={(e) => {
						setBody(e.target.value);
						setError(null);
					}}
				/>
				<GovernanceNoticeBanner
					notice={error ? { tone: "error", text: error } : null}
				/>
				<Button
					variant="primary"
					onClick={() => void submit()}
					disabled={isPending}
				>
					新增註記
				</Button>
			</div>
		</section>
	);
}
