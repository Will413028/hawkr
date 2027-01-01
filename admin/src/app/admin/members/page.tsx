"use client";

import { useQuery as useConnectQuery } from "@connectrpc/connect-query";
import { BuyerAdminService } from "@hawkr/api/gen/hawkr/admin/buyer/v1alpha1/buyer_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { keepPreviousData } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import type React from "react";
import { useState } from "react";
import {
	AccountReference,
	BuyerReference,
} from "@/components/reference/Reference";
import { RevealAccountEmailDialog } from "@/components/reveal/RevealContactDialogs";
import { formatStat } from "@/lib/format";
import {
	currentPage,
	currentToken,
	EMPTY_PAGE_TEXT,
	firstPage,
	nextPage,
	pageCount,
	previousPage,
} from "@/lib/keyset-pages";
import { referenceText } from "@/lib/reference/text";
import { useReferences } from "@/lib/reference/use-references";
import { useRevealed } from "@/lib/use-revealed";
import {
	accountSearch,
	buyerHref,
	enforcedMeasureText,
	formatCreateDate,
	MEMBER_TABS,
	type MemberListState,
	memberListHref,
	parseMemberList,
} from "./account-list";
import "@/styles/pages/MemberList.css";
import "@/styles/pages/MerchantManagement.css";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";

const MemberList: React.FC = () => {
	const buyerQuery = useConnectQuery(
		BuyerAdminService.method.getBuyerStats,
		{},
	);

	const router = useRouter();
	const listState = parseMemberList(useSearchParams());
	const { tab } = listState;
	const enforced = tab.key !== "all";
	const [search, setSearch] = useState({
		keyword: "",
		pageTokens: firstPage(),
	});
	const searching = !enforced && search.keyword !== "";
	const pageTokens = searching ? search.pageTokens : listState.pageTokens;
	const listHref = memberListHref(listState);
	const [searchKeyword, setSearchKeyword] = useState("");
	const [revealed, setRevealed] = useRevealed<{ id: string; email: string }>();
	const [revealId, setRevealId] = useState<string | null>(null);
	const pageSize = 10;

	const listQuery = useConnectQuery(
		IdentityAdminService.method.listAccounts,
		{
			pageSize,
			pageToken: currentToken(pageTokens),
			...accountSearch(search.keyword),
		},
		{ placeholderData: keepPreviousData, enabled: !enforced },
	);
	const enforcedQuery = useConnectQuery(
		ModerationAdminService.method.listEnforcedBuyers,
		{
			pageSize,
			pageToken: currentToken(pageTokens),
			kinds: [...tab.kinds],
		},
		{ placeholderData: keepPreviousData, enabled: enforced },
	);
	const active = enforced ? enforcedQuery : listQuery;

	const rows = enforced
		? (enforcedQuery.data?.buyers ?? []).map((buyer) => ({
				key: buyer.buyerId,
				accountId: buyer.accountId,
				buyerId: buyer.buyerId,
				email: buyer.email,
				createTime: buyer.createTime,
				measures: buyer.measures.map((measure) => ({
					id: measure.measureId,
					text: enforcedMeasureText(measure),
				})),
			}))
		: (listQuery.data?.accounts ?? []).map((account) => ({
				key: account.id,
				accountId: account.id,
				buyerId: account.buyerId,
				email: account.email,
				createTime: account.createTime,
				measures: [],
			}));
	const accountOf = useReferences(
		"account",
		rows.map((row) => row.accountId),
	);
	const columns = enforced
		? ["帳號", "Email", "建立時間", "生效中的處分"]
		: ["帳號", "Email", "建立時間"];
	const page = currentPage(pageTokens);
	const totalPages = pageCount(
		enforced
			? (enforcedQuery.data?.totalSize ?? 0)
			: (listQuery.data?.totalSize ?? 0),
		pageSize,
	);
	const nextPageToken = active.isPlaceholderData
		? ""
		: (active.data?.nextPageToken ?? "");

	const go = (next: Partial<MemberListState>) => {
		setRevealed(null);
		router.replace(memberListHref({ ...listState, ...next }));
	};
	const changePage = (update: typeof previousPage) => {
		const next = update(pageTokens);
		if (searching) setSearch({ ...search, pageTokens: next });
		go(searching ? {} : { pageTokens: next });
	};

	const applySearch = () => {
		setSearch({ keyword: searchKeyword.trim(), pageTokens: firstPage() });
		go({ pageTokens: firstPage() });
	};

	return (
		<div className="member-list-page">
			<div className="page-header">
				<div className="header-left">
					<h1 className="page-title">買家管理</h1>
					<p className="page-subtitle">管理平台所有買家帳號</p>
				</div>
			</div>

			<div className="stats-row">
				<div className="stat-card">
					<div className="stat-icon blue">
						<MaterialSymbol name="person" />
					</div>
					<div className="stat-content">
						<div className="stat-label">買家用戶</div>
						<div className="stat-value">
							{formatStat(
								buyerQuery.data?.totalBuyers,
								buyerQuery.isLoading,
								buyerQuery.isError,
							)}
						</div>
					</div>
				</div>
			</div>

			<div className="merchant-toolbar">
				<div className="merchant-filter-tabs">
					{MEMBER_TABS.map((item) => (
						<button
							key={item.key}
							type="button"
							className={`filter-tab ${tab.key === item.key ? "active" : ""}`}
							aria-pressed={tab.key === item.key}
							onClick={() => {
								setSearch({ ...search, pageTokens: firstPage() });
								go({ tab: item, pageTokens: firstPage() });
							}}
						>
							{item.label}
						</button>
					))}
				</div>
			</div>

			{!enforced && (
				<div className="toolbar">
					<div className="search-input">
						<MaterialSymbol name="search" />
						<input
							type="text"
							placeholder="搜尋帳號 ID / 完整 Email"
							value={searchKeyword}
							onChange={(e) => setSearchKeyword(e.target.value)}
							onKeyDown={(e) => {
								if (e.key === "Enter") applySearch();
							}}
						/>
					</div>
					<button type="button" className="btn-search" onClick={applySearch}>
						<MaterialSymbol name="search" /> 搜尋
					</button>
				</div>
			)}

			<div className="table-container">
				<table className="member-table">
					<thead>
						<tr>
							{columns.map((column) => (
								<th key={column}>{column}</th>
							))}
						</tr>
					</thead>
					<tbody>
						{active.isLoading ? (
							<tr>
								<td colSpan={columns.length} className="loading-cell">
									<MaterialSymbol
										name="progress_activity"
										className="icon-spin"
									/>
									<p>載入中…</p>
								</td>
							</tr>
						) : active.isError ? (
							<tr>
								<td colSpan={columns.length} className="empty-cell">
									<MaterialSymbol name="error" />
									<p>載入失敗，請重新整理</p>
								</td>
							</tr>
						) : rows.length === 0 ? (
							<tr>
								<td colSpan={columns.length} className="empty-cell">
									<MaterialSymbol name="person_remove" />
									<p>
										{page > 1
											? EMPTY_PAGE_TEXT
											: enforced
												? `沒有${tab.label}的買家`
												: "查無符合條件的會員"}
									</p>
								</td>
							</tr>
						) : (
							rows.map((row) => (
								<tr key={row.key}>
									<td>
										{row.accountId ? (
											<span className="merchant-name">
												<AccountReference
													id={row.accountId}
													href={buyerHref(row.accountId, listHref)}
												/>
											</span>
										) : (
											<BuyerReference id={row.buyerId} />
										)}
									</td>
									<td>
										{revealed?.id === row.accountId
											? revealed.email || "-"
											: row.email || "-"}
										{row.email && revealed?.id !== row.accountId && (
											<>
												{" "}
												<button
													type="button"
													className="btn-reset"
													aria-label={`查看帳號「${referenceText("account", accountOf(row.accountId))}」的完整信箱`}
													onClick={() => setRevealId(row.accountId)}
												>
													查看完整信箱
												</button>
											</>
										)}
									</td>
									<td>{formatCreateDate(row.createTime)}</td>
									{enforced && (
										<td>
											{row.measures.map((measure) => (
												<div key={measure.id}>{measure.text}</div>
											))}
										</td>
									)}
								</tr>
							))
						)}
					</tbody>
				</table>
			</div>

			{(totalPages > 1 || page > 1) && (
				<div className="pagination">
					<button
						type="button"
						className="btn-page"
						disabled={page <= 1}
						onClick={() => changePage(previousPage)}
					>
						<MaterialSymbol name="keyboard_arrow_left" /> 上一頁
					</button>
					<span className="page-info">
						第 {page} / {Math.max(page, totalPages)} 頁
					</span>
					<button
						type="button"
						className="btn-page"
						disabled={!nextPageToken}
						onClick={() => changePage((t) => nextPage(t, nextPageToken))}
					>
						下一頁 <MaterialSymbol name="keyboard_arrow_right" />
					</button>
				</div>
			)}

			{revealId && (
				<RevealAccountEmailDialog
					accountId={revealId}
					onClose={() => setRevealId(null)}
					onRevealed={(email) => {
						setRevealed({ id: revealId, email });
						setRevealId(null);
					}}
				/>
			)}
		</div>
	);
};

export default MemberList;
