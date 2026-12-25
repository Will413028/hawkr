"use client";

import { procurementRunFailureReason } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon, { type AppIconName } from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import { Button, Chip } from "@/components/ui";
import type {
	ProcurementCandidate,
	ProcurementCandidateSearch,
} from "@/features/procurement-assistant/types";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import Link from "@/lib/intl/native-link";
import {
	type CandidateSellerGroup,
	candidatesToToggleForSeller,
	canGroupBySeller,
	countSelectedRecipients,
	groupPlatformCandidates,
	sellerSelectionState,
} from "./candidate-grouping";

const FACT_GLYPH_BY_SLOT: Record<string, AppIconName> = {
	item: "goods",
	item_resolution: "goods",
	quantity: "cubes",
	unit: "scan",
	spec: "box",
	budget_per_unit: "tag",
	delivery_address: "location",
	delivery_date: "calendar",
};

function factGlyph(key: string): AppIconName {
	return FACT_GLYPH_BY_SLOT[key] ?? "check";
}

function CandidateIdentity({
	name,
	logoUrl,
}: {
	name: string;
	logoUrl?: string | null;
}) {
	return (
		<span className="assistant-candidate-identity">
			<span className="assistant-candidate-identity__avatar" aria-hidden="true">
				{logoUrl ? (
					<AppImage
						src={logoUrl}
						alt=""
						width={32}
						height={32}
						preset="avatar"
					/>
				) : (
					<AppIcon name="home" size={19} />
				)}
			</span>
			<strong>{name}</strong>
		</span>
	);
}

interface CandidateBrowserProps {
	candidateSet: ProcurementCandidateSearch;
	candidatesStale: boolean;
	pendingSelectionCandidateIds: ReadonlySet<string>;
	onToggleSelection: (candidate: ProcurementCandidate) => void;
	onOpenCandidate: (candidate: ProcurementCandidate) => void;
	onRetrySearch: () => void;
	onStartRfqDraft: (candidates: ProcurementCandidate[]) => void;

	rfqDraftEnabled: boolean;
	headingRef?: React.Ref<HTMLHeadingElement>;
}

function formatFactsAsOf(iso: string): string {
	return formatTaipeiDateTime(iso) || iso;
}

function CandidateRow({
	candidate,
	disabled,
	pending,
	onToggle,
	onOpen,
}: {
	candidate: ProcurementCandidate;
	disabled: boolean;
	pending: boolean;
	onToggle: () => void;
	onOpen: () => void;
}) {
	const checkboxId = `procurement-candidate-${candidate.candidateId}`;
	const matchedFacts = candidate.matchedFacts;
	const unverifiableFacts = candidate.unverifiableFacts;
	return (
		<tr
			className="assistant-candidate-row"
			data-selected={candidate.selected || undefined}
			aria-busy={pending || undefined}
		>
			<td className="assistant-candidate-row__select">
				<label
					className="assistant-candidate-row__select-control"
					htmlFor={checkboxId}
				>
					<input
						id={checkboxId}
						type="checkbox"
						checked={candidate.selected}
						disabled={disabled || pending}
						onChange={onToggle}
						aria-label={`${candidate.selected ? "取消選取" : "選取"} ${candidate.displayName}`}
					/>
					<span
						className="assistant-candidate-row__selection-mark"
						data-selected={candidate.selected || undefined}
						aria-hidden="true"
					>
						{candidate.selected ? <AppIcon name="check" size={17} /> : null}
					</span>
					<span className="assistant-candidate-row__select-text">
						{pending ? "更新中" : candidate.selected ? "已選" : "選取"}
					</span>
				</label>
			</td>

			<td className="assistant-candidate-row__identity">
				<CandidateIdentity
					name={candidate.displayName}
					logoUrl={candidate.logoUrl}
				/>
			</td>

			<td className="assistant-candidate-row__actions">
				<button
					type="button"
					className="assistant-candidate-row__details"
					onClick={onOpen}
					aria-label={`查看 ${candidate.displayName} 詳情`}
				>
					查看詳情
					<AppIcon name="chevron-right" size={17} aria-hidden="true" />
				</button>
			</td>

			<td className="assistant-candidate-row__facts">
				<span className="assistant-candidate-row__mobile-label">符合條件</span>
				{matchedFacts.length > 0 ? (
					<ul>
						{matchedFacts.map((fact) => (
							<li key={fact.key}>
								<AppIcon
									name={factGlyph(fact.key)}
									size={15}
									aria-hidden="true"
								/>
								<span>{fact.label}</span>
							</li>
						))}
					</ul>
				) : (
					<span className="assistant-candidate-row__empty">尚無已查核條件</span>
				)}
			</td>

			<td className="assistant-candidate-row__pending">
				<span className="assistant-candidate-row__mobile-label">待確認</span>
				{unverifiableFacts.length > 0 ? (
					<ul>
						{unverifiableFacts.map((fact) => (
							<li key={fact.key}>
								<AppIcon name="warning" size={15} aria-hidden="true" />
								<span>{fact.description}</span>
							</li>
						))}
					</ul>
				) : (
					<span className="assistant-candidate-row__empty">
						沒有額外待確認項目
					</span>
				)}
			</td>

			<td className="assistant-candidate-row__date">
				<span className="assistant-candidate-row__mobile-label">資料時間</span>
				<time dateTime={candidate.factsAsOf}>
					{formatFactsAsOf(candidate.factsAsOf)}
				</time>
			</td>

			<td className="assistant-candidate-row__status">
				<span className="assistant-candidate-row__mobile-label">狀態</span>
				<Chip variant="flat" color="warning" size="sm">
					待進一步查核
				</Chip>
			</td>
		</tr>
	);
}

function SellerRow({
	group,
	disabled,
	pending,
	onToggle,
}: {
	group: CandidateSellerGroup;
	disabled: boolean;
	pending: boolean;
	onToggle: () => void;
}) {
	const checkboxId = `procurement-seller-${group.storeId}`;
	const selection = sellerSelectionState(group);
	const checked = selection === "all";
	const inputRef = React.useRef<HTMLInputElement>(null);

	React.useEffect(() => {
		if (inputRef.current) {
			inputRef.current.indeterminate = selection === "partial";
		}
	}, [selection]);

	return (
		<tr
			className="assistant-candidate-row"
			data-selected={checked || undefined}
			aria-busy={pending || undefined}
		>
			<td className="assistant-candidate-row__select">
				<label
					className="assistant-candidate-row__select-control"
					htmlFor={checkboxId}
				>
					<input
						ref={inputRef}
						id={checkboxId}
						type="checkbox"
						checked={checked}
						disabled={disabled || pending}
						onChange={onToggle}
						aria-label={`${checked ? "取消選取" : "選取"} ${group.sellerName}`}
					/>
					<span
						className="assistant-candidate-row__selection-mark"
						data-selected={checked || undefined}
						data-partial={selection === "partial" || undefined}
						aria-hidden="true"
					>
						{checked ? <AppIcon name="check" size={17} /> : null}
					</span>
					<span className="assistant-candidate-row__select-text">
						{pending
							? "更新中"
							: selection === "all"
								? "已選"
								: selection === "partial"
									? "部分已選"
									: "選取"}
					</span>
				</label>
			</td>

			<td className="assistant-candidate-row__identity">
				<CandidateIdentity name={group.sellerName} logoUrl={group.logoUrl} />
				<span className="assistant-candidate-row__meta">
					<span className="assistant-candidate-row__match-count">
						{group.candidates.length} 項符合的商品
					</span>
				</span>
			</td>

			<td className="assistant-candidate-row__actions">
				{group.storeCode ? (
					<Link
						className="assistant-candidate-row__details"
						href={`/sellers/${group.storeCode}`}
					>
						查看商家
						<AppIcon name="chevron-right" size={17} aria-hidden="true" />
					</Link>
				) : null}
			</td>

			<td className="assistant-candidate-row__facts">
				<span className="assistant-candidate-row__mobile-label">符合條件</span>
				{group.matchedFacts.length > 0 ? (
					<ul>
						{group.matchedFacts.map((fact) => (
							<li key={fact.key}>
								<AppIcon
									name={factGlyph(fact.key)}
									size={15}
									aria-hidden="true"
								/>
								<span>{fact.label}</span>
							</li>
						))}
					</ul>
				) : (
					<span className="assistant-candidate-row__empty">尚無已查核條件</span>
				)}
			</td>

			<td className="assistant-candidate-row__pending">
				<span className="assistant-candidate-row__mobile-label">待確認</span>
				{group.unverifiableFacts.length > 0 ? (
					<ul>
						{group.unverifiableFacts.map((fact) => (
							<li key={fact.key}>
								<AppIcon name="warning" size={15} aria-hidden="true" />
								<span>{fact.description}</span>
							</li>
						))}
					</ul>
				) : (
					<span className="assistant-candidate-row__empty">
						沒有額外待確認項目
					</span>
				)}
			</td>

			<td className="assistant-candidate-row__date">
				<span className="assistant-candidate-row__mobile-label">資料時間</span>
				<time dateTime={group.factsAsOf}>
					{formatFactsAsOf(group.factsAsOf)}
				</time>
			</td>

			<td className="assistant-candidate-row__status">
				<span className="assistant-candidate-row__mobile-label">狀態</span>
				<Chip variant="flat" color="warning" size="sm">
					待進一步查核
				</Chip>
			</td>
		</tr>
	);
}

function CandidatePanel({
	candidates,
	disabled,
	pendingSelectionCandidateIds,
	onToggleSelection,
	onOpenCandidate,
	query,
	onQueryChange,
}: {
	candidates: ProcurementCandidate[];
	disabled: boolean;
	pendingSelectionCandidateIds: ReadonlySet<string>;
	onToggleSelection: (candidate: ProcurementCandidate) => void;
	onOpenCandidate: (candidate: ProcurementCandidate) => void;
	query: string;
	onQueryChange: (value: string) => void;
}) {
	const t = useTranslations("procurementAssistant");
	const normalizedQuery = query.trim().toLocaleLowerCase("zh-Hant");
	const visibleCandidates = normalizedQuery
		? candidates.filter((candidate) =>
				[candidate.displayName, ...candidate.matchedFacts.map((f) => f.label)]
					.join(" ")
					.toLocaleLowerCase("zh-Hant")
					.includes(normalizedQuery),
			)
		: candidates;
	const selectedCount = candidates.filter((c) => c.selected).length;
	const grouped = canGroupBySeller(visibleCandidates)
		? groupPlatformCandidates(visibleCandidates)
		: null;

	const renderRow = (candidate: ProcurementCandidate) => (
		<CandidateRow
			key={candidate.candidateId}
			candidate={candidate}
			disabled={disabled}
			pending={pendingSelectionCandidateIds.has(candidate.candidateId)}
			onToggle={() => onToggleSelection(candidate)}
			onOpen={() => onOpenCandidate(candidate)}
		/>
	);

	const onToggleSeller = (group: CandidateSellerGroup) => {
		for (const candidate of candidatesToToggleForSeller(group).candidates) {
			onToggleSelection(candidate);
		}
	};

	return (
		<div className="assistant-lane">
			<div className="assistant-lane__intro">
				<div>
					<strong>
						{grouped
							? `${grouped.groups.length + grouped.ungrouped.length} 家商家`
							: `${candidates.length} 筆候選`}
					</strong>
					<span>已選 {selectedCount} 筆</span>
				</div>
				<p>候選不是供貨承諾；正式報價才代表賣家願意承接。</p>
			</div>
			<div className="assistant-lane__filter">
				<AppIcon name="search" size={18} aria-hidden="true" />
				<input
					type="search"
					value={query}
					onChange={(event) => onQueryChange(event.currentTarget.value)}
					placeholder={t("candidateSearchPlaceholder")}
					aria-label={t("candidateSearchLabel")}
				/>
				{query ? (
					<button type="button" onClick={() => onQueryChange("")}>
						清除
					</button>
				) : null}
			</div>

			{visibleCandidates.length > 0 ? (
				<table
					className="assistant-candidate-table"
					aria-label={t("candidateTableLabel")}
				>
					<thead className="assistant-candidate-table__head">
						<tr>
							<th scope="col">選取</th>
							<th scope="col">候選</th>
							<th scope="col">符合條件</th>
							<th scope="col">待確認</th>
							<th scope="col">資料時間</th>
							<th scope="col">狀態</th>
							<th scope="col">操作</th>
						</tr>
					</thead>

					<tbody className="assistant-candidate-table__body">
						{grouped
							? [
									...grouped.groups.map((group) => (
										<SellerRow
											key={`seller-${group.storeId}`}
											group={group}
											disabled={disabled}
											pending={group.candidates.some((c) =>
												pendingSelectionCandidateIds.has(c.candidateId),
											)}
											onToggle={() => onToggleSeller(group)}
										/>
									)),
									...grouped.ungrouped.map(renderRow),
								]
							: visibleCandidates.map(renderRow)}
					</tbody>
				</table>
			) : (
				<div className="assistant-lane__empty" role="status">
					<AppIcon name="search" size={24} aria-hidden="true" />
					<strong>{t("candidateNoMatch")}</strong>
					<p>已選名單不受影響；清除搜尋即可查看全部候選。</p>
					<Button
						variant="bordered"
						color="default"
						onClick={() => onQueryChange("")}
					>
						清除搜尋
					</Button>
				</div>
			)}
		</div>
	);
}

export default function CandidateBrowser({
	candidateSet,
	candidatesStale,
	pendingSelectionCandidateIds,
	onToggleSelection,
	onOpenCandidate,
	onRetrySearch,
	onStartRfqDraft,
	rfqDraftEnabled,
	headingRef,
}: CandidateBrowserProps) {
	const ut = useUiText();
	const te = useTranslations("errors.procurement");
	const [query, setQuery] = React.useState("");

	if (candidateSet.status === "FAILED") {
		return (
			<section
				className="assistant-artifact assistant-candidates"
				aria-labelledby="candidate-title"
			>
				<header className="assistant-artifact__head">
					<h3 id="candidate-title" ref={headingRef} tabIndex={-1}>
						{te("candidateSearchFailedTitle")}
					</h3>
				</header>
				<div className="assistant-invalidated" role="alert">
					<AppIcon name="danger" size={20} aria-hidden="true" />
					<div>
						<strong>
							{optionalText(
								ut,
								procurementRunFailureReason(candidateSet.failureReason),
							) ?? null}
						</strong>
						<p>{te("candidateSearchRetryHint")}</p>
					</div>
				</div>
				<Button onClick={onRetrySearch}>重新搜尋</Button>
			</section>
		);
	}

	const candidates = candidateSet.candidates;
	const selectedCandidates = candidates.filter(
		(candidate) => candidate.selected,
	);
	const selectedCount = selectedCandidates.length;
	const selectedRecipientCount = countSelectedRecipients(selectedCandidates);

	return (
		<section
			className="assistant-artifact assistant-candidates"
			aria-labelledby="candidate-title"
		>
			<header className="assistant-artifact__head">
				<div>
					<h3 id="candidate-title" ref={headingRef} tabIndex={-1}>
						候選名單
					</h3>
					<p>勾選加入比較清單，不會通知商家。</p>
				</div>
			</header>

			{candidatesStale ? (
				<div className="assistant-invalidated" role="alert">
					<AppIcon name="warning" size={20} aria-hidden="true" />
					<div>
						<strong>{te("candidatesChangedTitle")}</strong>
						<p>{te("candidatesChangedHint")}</p>
					</div>
					<Button variant="bordered" color="default" onClick={onRetrySearch}>
						重新搜尋
					</Button>
				</div>
			) : null}

			<CandidatePanel
				candidates={candidates}
				disabled={candidatesStale}
				pendingSelectionCandidateIds={pendingSelectionCandidateIds}
				onToggleSelection={onToggleSelection}
				onOpenCandidate={onOpenCandidate}
				query={query}
				onQueryChange={setQuery}
			/>

			<div className="assistant-rfq-action-bar">
				<div className="assistant-rfq-action-bar__count" aria-live="polite">
					<span>
						<AppIcon name="users" size={19} aria-hidden="true" />
					</span>
					<div>
						<strong>
							{selectedCount > 0
								? `已選 ${selectedRecipientCount} 家`
								: "尚未選擇商家"}
						</strong>
						<small>
							{rfqDraftEnabled
								? "下一步可整理詢價內容，現在不會通知商家。"
								: "詢價草稿尚未開放；選取候選不會建立或通知任何人。"}
						</small>
					</div>
				</div>
				{rfqDraftEnabled ? (
					<Button
						disabled={
							selectedCount === 0 ||
							candidatesStale ||
							pendingSelectionCandidateIds.size > 0
						}
						onClick={() => onStartRfqDraft(selectedCandidates)}
						endContent={
							<AppIcon name="arrow-right" size={18} aria-hidden="true" />
						}
					>
						建立詢價草稿
					</Button>
				) : null}
			</div>
		</section>
	);
}
