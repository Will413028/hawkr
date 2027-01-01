"use client";

import { useQuery } from "@connectrpc/connect-query";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { DelegationStatus } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";
import {
	AdminReference,
	StoreReference,
} from "@/components/reference/Reference";
import { adminSource } from "@/components/search-select/admin-source";
import SearchSelect from "@/components/search-select/SearchSelect";
import { anyStoreSource } from "@/components/search-select/store-source";
import type { Choice } from "@/components/search-select/types";
import { useSearchTexts } from "@/components/search-select/use-search-texts";
import { Button } from "@/components/UI";
import { formatClockTime } from "@/features/delegated-operations/format";
import {
	capabilityListText,
	reasonText,
	sessionStatusText,
} from "@/features/delegated-operations/labels";
import { errorMessage } from "@/lib/error-text";
import {
	currentPage,
	currentToken,
	firstPage,
	nextPage,
	pageCount,
	previousPage,
} from "@/lib/keyset-pages";
import { enumClass, resolveDelegatedLookup } from "../governance";
import { buildSessionsRequest, SESSION_PAGE_SIZE } from "../requests";

const PAGE_SIZE = SESSION_PAGE_SIZE;

interface FilterDraft {
	actors: Choice[];
	stores: Choice[];
	dateFrom: string;
	dateTo: string;
}

const EMPTY_FILTERS: FilterDraft = {
	actors: [],
	stores: [],
	dateFrom: "",
	dateTo: "",
};

export default function SessionListConsole() {
	const router = useRouter();
	const [lookup, setLookup] = useState("");
	const [lookupError, setLookupError] = useState<string | null>(null);
	const [displayCode, setDisplayCode] = useState("");
	const [draft, setDraft] = useState<FilterDraft>(EMPTY_FILTERS);
	const [applied, setApplied] = useState<FilterDraft>(EMPTY_FILTERS);
	const [filterError, setFilterError] = useState<string | null>(null);
	const [pageTokens, setPageTokens] = useState(firstPage);

	const sessionsQuery = useQuery(
		DelegationAdminService.method.listSessions,
		buildSessionsRequest(
			{
				adminId: applied.actors[0]?.id ?? "",
				storeId: applied.stores[0]?.id ?? "",
				displayCode,
				dateFrom: applied.dateFrom,
				dateTo: applied.dateTo,
			},
			currentToken(pageTokens),
			PAGE_SIZE,
		),
	);

	const sessionPage = sessionsQuery.data ?? null;
	const records = sessionPage?.sessions ?? [];
	const page = currentPage(pageTokens);
	const total = sessionPage?.totalSize ?? 0;
	const totalPages = Math.max(1, pageCount(total, PAGE_SIZE));
	const nextPageToken = sessionPage?.nextPageToken ?? "";
	const isBlank = (filters: FilterDraft): boolean =>
		filters.actors.length === 0 &&
		filters.stores.length === 0 &&
		filters.dateFrom === "" &&
		filters.dateTo === "";
	const hasFilters = displayCode !== "" || !isBlank(applied);
	const canReset = hasFilters || !isBlank(draft);

	const search = useSearchTexts();

	const handleLookup = (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		const intent = resolveDelegatedLookup(lookup);
		if (intent.kind === "session") {
			router.push(`/admin/delegated-operations/${intent.sessionId}`);
			return;
		}
		if (intent.kind === "displayCode") {
			setDisplayCode(intent.displayCode);
			setLookupError(null);
			setPageTokens(firstPage());
			return;
		}
		setLookupError(
			"請輸入工作階段代號（OPS- 開頭）或工作階段 ID（36 個字元的識別碼）後再查詢。",
		);
	};

	const applyFilters = (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (search.block("adm-session-actor", "adm-session-store")) return;
		if (draft.dateFrom && draft.dateTo && draft.dateFrom > draft.dateTo) {
			setFilterError("起始時間不得晚於結束時間。");
			return;
		}
		setFilterError(null);
		setApplied(draft);
		setPageTokens(firstPage());
	};

	const resetFilters = () => {
		search.reset();
		setDraft(EMPTY_FILTERS);
		setApplied(EMPTY_FILTERS);
		setDisplayCode("");
		setFilterError(null);
		setPageTokens(firstPage());
	};

	return (
		<div className="adm-audit-console">
			<header className="adm-audit-header">
				<div>
					<h1>代行紀錄</h1>
					<p>
						查詢平台上的 ADM
						代行工作階段，點進任一筆可看該次代行的操作、理由與資料差異
					</p>
				</div>
				<div className="adm-audit-header-actions">
					<Link
						className="adm-audit-detail-trigger"
						href="/admin/delegated-operations/audit-logs"
					>
						跨工作階段代行紀錄
					</Link>
				</div>
			</header>

			<form className="adm-audit-lookup" onSubmit={handleLookup}>
				<div className="adm-operation-field adm-operation-field--wide">
					<label htmlFor="adm-audit-lookup">工作階段代號或 ID</label>
					<input
						id="adm-audit-lookup"
						value={lookup}
						onChange={(event) => {
							setLookup(event.target.value);
							setLookupError(null);
						}}
						autoComplete="off"
						placeholder="例如 OPS-1KXP05J5SRQPS 或 019b4a52-7c1e-7d3a-9f20-5b6c8d1e2f3a"
					/>
					<span className="adm-operation-field-note">
						代號（OPS- 開頭）會套用成下方列表的篩選；工作階段 ID
						會直接開啟那次代行的紀錄。
					</span>
				</div>
				{lookupError && (
					<div className="adm-operation-error" role="alert">
						<MaterialSymbol name="error" />
						<div>{lookupError}</div>
					</div>
				)}
				<Button type="submit">查詢</Button>
			</form>

			{displayCode && (
				<div className="adm-audit-notice" role="status">
					<MaterialSymbol name="filter_list" />
					只顯示工作階段代號 {displayCode} 的紀錄
					<Button
						variant="outline"
						type="button"
						onClick={() => {
							setDisplayCode("");
							setPageTokens(firstPage());
						}}
					>
						清除代號篩選
					</Button>
				</div>
			)}

			<div className="adm-audit-main">
				<form className="adm-audit-filters" onSubmit={applyFilters}>
					<SearchSelect
						{...search.bind("adm-session-actor")}
						label="操作者"
						source={adminSource}
						value={draft.actors}
						onChange={(actors) =>
							setDraft((current) => ({ ...current, actors }))
						}
					/>
					<SearchSelect
						{...search.bind("adm-session-store")}
						label="店家"
						source={anyStoreSource}
						value={draft.stores}
						onChange={(stores) =>
							setDraft((current) => ({ ...current, stores }))
						}
					/>
					<div className="adm-operation-field">
						<label htmlFor="adm-session-date-from">起始時間</label>
						<input
							id="adm-session-date-from"
							type="datetime-local"
							value={draft.dateFrom}
							onChange={(event) =>
								setDraft((current) => ({
									...current,
									dateFrom: event.target.value,
								}))
							}
						/>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-session-date-to">結束時間</label>
						<input
							id="adm-session-date-to"
							type="datetime-local"
							value={draft.dateTo}
							onChange={(event) =>
								setDraft((current) => ({
									...current,
									dateTo: event.target.value,
								}))
							}
						/>
					</div>
					<Button type="submit">套用篩選</Button>
					<Button
						variant="outline"
						type="button"
						onClick={resetFilters}
						disabled={!canReset}
					>
						重設
					</Button>
				</form>

				{filterError && (
					<div className="adm-operation-error" role="alert">
						<MaterialSymbol name="error" />
						<div>{filterError}</div>
					</div>
				)}

				<p className="adm-audit-summary-note">
					時間區間比對工作階段的<strong>開始時間</strong>。
				</p>

				{sessionsQuery.isError ? (
					<div className="adm-operation-error" role="alert">
						<MaterialSymbol name="error" />
						<div>{errorMessage(sessionsQuery.error)}</div>
					</div>
				) : (
					<div className="adm-audit-table-wrap">
						<table className="adm-audit-table">
							<thead>
								<tr>
									<th scope="col">工作階段</th>
									<th scope="col">目標店家</th>
									<th scope="col">操作者</th>
									<th scope="col" className="adm-audit-col-reason">
										代行原因
									</th>
									<th scope="col" className="adm-audit-col-summary">
										授權範圍
									</th>
									<th scope="col">開始時間</th>
									<th scope="col">狀態</th>
								</tr>
							</thead>
							<tbody>
								{records.length === 0 ? (
									<tr>
										<td colSpan={7} className="adm-audit-empty">
											{sessionsQuery.isLoading
												? "正在載入代行工作階段…"
												: hasFilters
													? "目前的篩選條件沒有符合的代行工作階段。"
													: "平台上還沒有任何代行工作階段。"}
										</td>
									</tr>
								) : (
									records.map((record) => (
										<tr key={record.id}>
											<td>
												<strong>{record.displayCode}</strong>
												<span>ID {record.id}</span>
											</td>
											<td>
												<strong>
													<StoreReference
														id={record.target?.storeId}
														name={record.target?.storeName}
													/>
												</strong>
											</td>
											<td>
												<strong>
													<AdminReference
														id={record.actor?.adminId}
														name={record.actor?.displayName}
													/>
												</strong>
											</td>
											<td className="adm-audit-col-reason">
												<strong>{reasonText(record.reason)}</strong>
												{record.caseReference && (
													<span>案件編號 {record.caseReference}</span>
												)}
											</td>

											<td className="adm-audit-col-summary">
												{capabilityListText(record.capabilities)}
											</td>
											<td>{formatClockTime(record.issueTime)}</td>
											<td>
												<span
													className={`adm-audit-status adm-audit-status--${enumClass(DelegationStatus, record.status)}`}
												>
													{sessionStatusText(record.status)}
												</span>
												<Link
													className="adm-audit-detail-trigger"
													href={`/admin/delegated-operations/${record.id}`}
												>
													查看代行紀錄
												</Link>
											</td>
										</tr>
									))
								)}
							</tbody>
						</table>
					</div>
				)}

				{sessionPage && total > 0 && (
					<div className="adm-audit-pagination">
						<span>
							顯示第 {(page - 1) * PAGE_SIZE + 1} 至{" "}
							{(page - 1) * PAGE_SIZE + records.length} 筆，
							{hasFilters
								? `符合篩選條件的共 ${total} 筆`
								: `共 ${total} 個代行工作階段`}
						</span>
						<div>
							<Button
								variant="outline"
								type="button"
								disabled={page <= 1}
								onClick={() => setPageTokens(previousPage)}
							>
								上一頁
							</Button>
							<span className="adm-audit-page-indicator">
								{page} / {totalPages}
							</span>
							<Button
								variant="outline"
								type="button"
								disabled={nextPageToken === ""}
								onClick={() =>
									setPageTokens((tokens) => nextPage(tokens, nextPageToken))
								}
							>
								下一頁
							</Button>
						</div>
					</div>
				)}
			</div>
		</div>
	);
}
