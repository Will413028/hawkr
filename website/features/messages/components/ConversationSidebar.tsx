"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Avatar from "@/components/shared/Avatar";
import ConversationActionsMenu from "@/features/procurement-assistant/ConversationActionsMenu";
import HawkrAgentMark from "@/features/procurement-assistant/HawkrAgentMark";
import { conversationRangeLabel } from "@/lib/chat/list-range";
import { peerName, previewText } from "@/lib/chat/map";
import type { Conversation } from "@/lib/chat/types";
import { formatTaipeiShortDate } from "@/lib/date/taipei";
import { useUiText } from "@/lib/i18n/ui-text";
import Link from "@/lib/intl/native-link";

interface ConversationSidebarProps {
	items: Conversation[];
	loading?: boolean;
	error?: string | null;
	activeTargetId?: string;
	threadHrefBase: string;

	peerKind: "seller" | "buyer";
	title?: string;
	subtitle?: string;
	onRefresh?: () => void;

	collapsed?: boolean;

	onToggleCollapsed?: () => void;

	assistantEntry?: {
		active?: boolean;
	};

	onAssistantRoute?: boolean;

	agentConversations?: AgentConversationRow[];

	agentLoading?: boolean;

	agentAvailable?: boolean;

	agentHasMore?: boolean;

	onNewAgentChat?: () => void;

	onAgentRowRename?: (id: string, title: string) => Promise<boolean>;

	onAgentRowPrefetch?: (row: AgentConversationRow) => void;

	onAgentRowDelete?: (row: AgentConversationRow) => void;
}

export interface AgentConversationRow {
	id: string;
	href: string;
	title: string;
	preview: string;

	updatedAt: number;
	active?: boolean;
}

type FilterKey = "all" | "unread";
type SectionKey = "human" | "agent";

function formatTime(ts: number): string {
	if (!Number.isFinite(ts) || ts <= 0) return "";
	const ms = ts < 1e12 ? ts * 1000 : ts;
	const d = new Date(ms);
	if (Number.isNaN(d.getTime())) return "";
	const diff = Date.now() - d.getTime();
	const min = Math.floor(diff / 60_000);
	if (min < 1) return "剛剛";
	if (min < 60) return `${min} 分鐘前`;
	const hr = Math.floor(min / 60);
	if (hr < 24) return `${hr} 小時前`;
	const day = Math.floor(hr / 24);
	if (day < 7) return `${day} 天前`;
	return formatTaipeiShortDate(ms);
}

function CollapseIcon({ collapsed }: { collapsed: boolean }) {
	return (
		<AppIcon
			name="chevron-left"
			size={18}
			title={collapsed ? "展開側欄" : "收起側欄"}
			style={{
				transform: collapsed ? "rotate(180deg)" : undefined,
				transition: "transform 200ms cubic-bezier(0.16, 1, 0.3, 1)",
			}}
		/>
	);
}

const MAX_TITLE_RUNES = 40;

const ICON_RAIL_MEDIA_QUERY = "(min-width: 960px) and (max-width: 1199px)";

function useIconRailViewport(): boolean {
	const [matches, setMatches] = React.useState(false);

	React.useEffect(() => {
		if (typeof window.matchMedia !== "function") return;
		const media = window.matchMedia(ICON_RAIL_MEDIA_QUERY);
		const sync = () => setMatches(media.matches);
		sync();
		media.addEventListener("change", sync);
		return () => media.removeEventListener("change", sync);
	}, []);

	return matches;
}

function RenameField({
	initial,
	onSubmit,
	onCancel,
}: {
	initial: string;
	onSubmit: (title: string) => void | Promise<void>;
	onCancel: () => void;
}) {
	const [value, setValue] = React.useState(initial);
	const ref = React.useRef<HTMLInputElement | null>(null);
	React.useEffect(() => {
		ref.current?.select();
	}, []);

	const trimmed = value.replaceAll(/[\n\r]/g, " ").trim();
	const runes = Array.from(trimmed).length;
	const tooLong = runes > MAX_TITLE_RUNES;

	const commit = () => {
		if (runes < 1 || tooLong || trimmed === initial) {
			onCancel();
			return;
		}
		void onSubmit(trimmed);
	};

	return (
		<span className="chat-sidebar__rename">
			<input
				ref={ref}
				type="text"
				className="chat-sidebar__rename-input"
				value={value}
				maxLength={MAX_TITLE_RUNES * 2}
				aria-label="對話名稱"
				aria-invalid={tooLong || undefined}
				aria-describedby={tooLong ? "chat-rename-hint" : undefined}
				onChange={(event) => setValue(event.target.value)}
				onBlur={commit}
				onKeyDown={(event) => {
					if (event.key === "Escape") {
						event.stopPropagation();
						onCancel();
						return;
					}
					if (event.key !== "Enter" || event.nativeEvent.isComposing) return;
					event.preventDefault();
					commit();
				}}
			/>
			{tooLong ? (
				<small className="chat-sidebar__rename-hint" id="chat-rename-hint">
					{`最多 ${MAX_TITLE_RUNES} 字，目前 ${runes} 字`}
				</small>
			) : null}
		</span>
	);
}

function ConversationListLoading() {
	return (
		<div className="chat-sidebar__loading" role="status" aria-live="polite">
			<span className="sr-only">載入對話中…</span>
			{[0, 1, 2].map((row) => (
				<span
					key={row}
					className="chat-sidebar__loading-row"
					aria-hidden="true"
				>
					<span className="chat-sidebar__loading-avatar" />
					<span className="chat-sidebar__loading-copy">
						<span />
						<span />
					</span>
				</span>
			))}
		</div>
	);
}

export default function ConversationSidebar({
	items,
	loading = false,
	error = null,
	activeTargetId,
	threadHrefBase,
	peerKind,
	title = "訊息中心",
	subtitle,
	onRefresh,
	collapsed = false,
	onToggleCollapsed,
	assistantEntry,
	onAssistantRoute = false,
	agentConversations = [],
	agentLoading = false,
	agentAvailable = true,
	agentHasMore = false,
	onNewAgentChat,
	onAgentRowRename,
	onAgentRowPrefetch,
	onAgentRowDelete,
}: ConversationSidebarProps) {
	const [query, setQuery] = React.useState("");
	const iconRailViewport = useIconRailViewport();

	const [renamingId, setRenamingId] = React.useState<string | null>(null);
	const [filter, setFilter] = React.useState<FilterKey>("all");

	const [sectionChoice, setSectionChoice] = React.useState<SectionKey | null>(
		null,
	);

	const agentRows = React.useMemo(
		() =>
			agentConversations.filter(
				(row) => row.active || Boolean(row.title) || Boolean(row.preview),
			),
		[agentConversations],
	);
	const hasAgentSection = Boolean(assistantEntry);
	const compactSectionTabs = hasAgentSection && collapsed && iconRailViewport;

	const ut = useUiText();
	const te = useTranslations("errors.chat");
	const visibleItems = React.useMemo(() => {
		const q = query.trim().toLowerCase();
		return items.filter((item) => {
			if (!hasAgentSection && filter === "unread" && item.unreadCount <= 0)
				return false;
			if (!q) return true;
			return (
				peerName(ut, item).toLowerCase().includes(q) ||
				item.targetUserId.includes(q) ||
				previewText(ut, item.preview).toLowerCase().includes(q)
			);
		});
	}, [items, query, filter, hasAgentSection, ut]);

	const visibleAgentRows = React.useMemo(() => {
		const q = query.trim().toLowerCase();
		if (!q) return agentRows;
		return agentRows.filter(
			(row) =>
				row.title.toLowerCase().includes(q) ||
				row.preview.toLowerCase().includes(q),
		);
	}, [agentRows, query]);

	const unreadCount = React.useMemo(
		() =>
			items.reduce((total, item) => total + Math.max(0, item.unreadCount), 0),
		[items],
	);

	const routeSection: SectionKey =
		onAssistantRoute ||
		assistantEntry?.active ||
		agentRows.some((r) => r.active)
			? "agent"
			: "human";
	const section = sectionChoice ?? routeSection;
	const setSection = setSectionChoice;

	const showAgentList = hasAgentSection && section === "agent";

	const query_ = query.trim();
	const otherTabMatches = showAgentList
		? visibleItems.length
		: visibleAgentRows.length;
	const crossTabHint =
		query_ && otherTabMatches > 0
			? {
					label: showAgentList
						? peerKind === "seller"
							? "賣家"
							: "買家"
						: "Hawkr Agent",
					count: otherTabMatches,
					go: () => setSection(showAgentList ? "human" : "agent"),
				}
			: null;

	const humanMaybeTruncated = items.length >= 50;
	const activeListMaybeTruncated = showAgentList
		? agentHasMore
		: humanMaybeTruncated;

	const rangeLabel = conversationRangeLabel({
		visible: showAgentList ? visibleAgentRows.length : visibleItems.length,
		loaded: showAgentList ? agentRows.length : items.length,
		maybeTruncated: activeListMaybeTruncated,
	});

	return (
		<aside
			className="chat-sidebar"
			aria-label="聊天列表"
			data-collapsed={collapsed ? "true" : undefined}
		>
			<header className="chat-sidebar__head">
				<div className="chat-sidebar__head-meta">
					{onAssistantRoute ? <h2>{title}</h2> : <h1>{title}</h1>}
					{subtitle ? <p>{subtitle}</p> : null}
				</div>
				<div className="chat-sidebar__head-actions">
					{onRefresh ? (
						<button
							type="button"
							className="chat-sidebar__refresh"
							onClick={onRefresh}
							disabled={loading || agentLoading}
							aria-label="重新整理訊息"
						>
							<AppIcon name="refresh" size={18} />
						</button>
					) : null}
					{onToggleCollapsed ? (
						<button
							type="button"
							className="chat-sidebar__collapse"
							onClick={onToggleCollapsed}
							aria-label={collapsed ? "展開側欄" : "收起側欄"}
							aria-expanded={!collapsed}
						>
							<CollapseIcon collapsed={collapsed} />
						</button>
					) : null}
				</div>
			</header>

			<div className="chat-sidebar__search">
				<AppIcon
					name="search"
					size={19}
					className="chat-sidebar__search-icon"
				/>
				<input
					type="search"
					value={query}
					onChange={(event) => setQuery(event.target.value)}
					placeholder="搜尋對話、商家或訊息"
					aria-label="搜尋對話"
				/>
			</div>

			<div
				className="chat-sidebar__filters"
				role="tablist"
				data-kind={hasAgentSection ? "sections" : "filters"}
				aria-label={hasAgentSection ? "訊息分類" : "訊息篩選"}
				aria-orientation={compactSectionTabs ? "vertical" : "horizontal"}
				onKeyDown={(event) => {
					const orientationKeys = compactSectionTabs
						? ["ArrowUp", "ArrowDown"]
						: ["ArrowLeft", "ArrowRight"];
					const keys = [...orientationKeys, "Home", "End"];
					if (!keys.includes(event.key)) return;
					event.preventDefault();
					const tabs = Array.from(
						event.currentTarget.querySelectorAll<HTMLButtonElement>(
							'[role="tab"]',
						),
					);
					if (tabs.length === 0) return;
					const current = tabs.indexOf(
						document.activeElement as HTMLButtonElement,
					);
					const next =
						event.key === "Home"
							? 0
							: event.key === "End"
								? tabs.length - 1
								: (Math.max(0, current) +
										(event.key ===
										(compactSectionTabs ? "ArrowDown" : "ArrowRight")
											? 1
											: tabs.length - 1)) %
									tabs.length;
					tabs[next]?.focus();
					tabs[next]?.click();
				}}
			>
				{hasAgentSection ? (
					<>
						<button
							type="button"
							role="tab"
							id="chat-tab-human"
							aria-controls="chat-panel-human"
							aria-selected={section === "human"}
							aria-label={peerKind === "seller" ? "賣家" : "買家"}
							tabIndex={section === "human" ? 0 : -1}
							data-active={section === "human"}
							title={
								compactSectionTabs
									? peerKind === "seller"
										? "賣家"
										: "買家"
									: undefined
							}
							onClick={() => setSection("human")}
						>
							<span className="chat-sidebar__filter-label">
								<span className="chat-sidebar__filter-label-text">
									{peerKind === "seller" ? "賣家" : "買家"}
								</span>
								<AppIcon
									name="work"
									size={18}
									className="chat-sidebar__filter-icon"
									aria-hidden="true"
								/>
							</span>

							{unreadCount > 0 ? (
								<span className="chat-sidebar__filter-count">
									{unreadCount > 99 ? "99+" : unreadCount}
									<span className="sr-only"> 則未讀</span>
								</span>
							) : null}
						</button>
						<button
							type="button"
							role="tab"
							id="chat-tab-agent"
							aria-controls="chat-panel-agent"
							aria-selected={section === "agent"}
							aria-label="Hawkr Agent"
							tabIndex={section === "agent" ? 0 : -1}
							data-active={section === "agent"}
							title={compactSectionTabs ? "Hawkr Agent" : undefined}
							onClick={() => setSection("agent")}
						>
							<span className="chat-sidebar__filter-label">
								<span className="chat-sidebar__filter-label-text">
									Hawkr Agent
								</span>
								<HawkrAgentMark
									className="chat-sidebar__filter-agent-mark"
									hideBadge
								/>
							</span>
						</button>
					</>
				) : (
					<>
						<button
							type="button"
							role="tab"
							id="chat-tab-all"
							aria-controls="chat-panel-human"
							aria-selected={filter === "all"}
							tabIndex={filter === "all" ? 0 : -1}
							data-active={filter === "all"}
							onClick={() => setFilter("all")}
						>
							全部
						</button>
						<button
							type="button"
							role="tab"
							id="chat-tab-unread"
							aria-controls="chat-panel-human"
							aria-selected={filter === "unread"}
							tabIndex={filter === "unread" ? 0 : -1}
							data-active={filter === "unread"}
							onClick={() => setFilter("unread")}
						>
							未讀
							{unreadCount > 0 ? (
								<span className="chat-sidebar__filter-count">
									{unreadCount > 99 ? "99+" : unreadCount}
								</span>
							) : null}
						</button>
					</>
				)}
			</div>

			{error ? (
				<div className="chat-sidebar__error" role="alert">
					<span>{error}</span>
					{onRefresh ? (
						<button type="button" onClick={onRefresh}>
							重試
						</button>
					) : null}
				</div>
			) : null}

			{hasAgentSection ? (
				<div
					id={showAgentList ? "chat-panel-human" : "chat-panel-agent"}
					role="tabpanel"
					aria-labelledby={showAgentList ? "chat-tab-human" : "chat-tab-agent"}
					hidden
				/>
			) : null}
			<div
				className="chat-sidebar__panel"
				id={showAgentList ? "chat-panel-agent" : "chat-panel-human"}
				role="tabpanel"
				aria-labelledby={
					showAgentList
						? "chat-tab-agent"
						: hasAgentSection
							? "chat-tab-human"
							: filter === "unread"
								? "chat-tab-unread"
								: "chat-tab-all"
				}
				aria-busy={showAgentList ? agentLoading : loading}
			>
				{showAgentList && onNewAgentChat ? (
					<button
						type="button"
						className="chat-sidebar__new-chat"
						onClick={onNewAgentChat}
						aria-label="開新對話"
						title={collapsed ? "開新對話" : undefined}
					>
						<span className="chat-sidebar__new-chat-icon" aria-hidden="true">
							<AppIcon name="edit" size={18} />
						</span>
						<span className="chat-sidebar__new-chat-label">開新對話</span>
					</button>
				) : null}

				{showAgentList && visibleAgentRows.length === 0 ? (
					agentLoading ? (
						<ConversationListLoading />
					) : !agentAvailable ? (
						<div className="chat-sidebar__empty">
							<span className="chat-sidebar__empty-icon" aria-hidden="true">
								<AppIcon name="danger" size={26} />
							</span>
							<strong>{te("assistantUnavailable")}</strong>
							<span>{te("assistantUnavailableHint")}</span>
							{onRefresh ? (
								<button
									type="button"
									className="chat-sidebar__empty-action"
									onClick={onRefresh}
								>
									重試
								</button>
							) : null}
						</div>
					) : (
						<div className="chat-sidebar__empty">
							<span className="chat-sidebar__empty-icon" aria-hidden="true">
								<AppIcon name="chat" size={26} />
							</span>
							<strong>{query ? "找不到對話" : "還沒有 Agent 對話"}</strong>
							<span>
								{query
									? agentHasMore
										? "目前只載入最近的對話，更早的還沒抓下來。"
										: "換個關鍵字再試一次。"
									: "說出你要找的商品與數量，Hawkr Agent 會整理成可報價的需求。"}
							</span>
							{crossTabHint ? (
								<button
									type="button"
									className="chat-sidebar__empty-action chat-sidebar__empty-action--quiet"
									onClick={crossTabHint.go}
								>
									{`${crossTabHint.label}有 ${crossTabHint.count} 筆符合`}
									<AppIcon name="arrow-right" size={16} />
								</button>
							) : null}
						</div>
					)
				) : null}

				{showAgentList && visibleAgentRows.length > 0 ? (
					<nav className="chat-sidebar__agent" aria-label="Hawkr Agent 對話">
						<ul className="chat-sidebar__list chat-sidebar__list--agent">
							{visibleAgentRows.map((row) => {
								const label = row.title || row.preview || "未命名對話";
								const showPreview = Boolean(row.title) && Boolean(row.preview);
								const body = (
									<>
										<span className="chat-sidebar__main">
											<span className="chat-sidebar__item-head">
												<strong>{label}</strong>
												<small>{formatTime(row.updatedAt)}</small>
											</span>
											{showPreview ? (
												<span className="chat-sidebar__preview">
													{row.preview}
												</span>
											) : null}
										</span>
									</>
								);
								return (
									<li key={row.id} className="chat-sidebar__agent-row">
										{renamingId === row.id && onAgentRowRename ? (
											<div className="chat-sidebar__item" data-kind="agent">
												<RenameField
													initial={row.title || ""}
													onCancel={() => setRenamingId(null)}
													onSubmit={async (next) => {
														setRenamingId(null);
														await onAgentRowRename(row.id, next);
													}}
												/>
											</div>
										) : (
											<Link
												href={row.href}
												className="chat-sidebar__item"
												data-kind="agent"
												aria-current={row.active ? "page" : undefined}
												title={collapsed ? label : undefined}
												onMouseEnter={() => onAgentRowPrefetch?.(row)}
												onFocus={() => onAgentRowPrefetch?.(row)}
											>
												{body}
											</Link>
										)}
										{renamingId !== row.id &&
										(onAgentRowRename || onAgentRowDelete) ? (
											<span className="chat-sidebar__agent-actions">
												{onAgentRowDelete ? (
													<button
														type="button"
														className="chat-sidebar__agent-action chat-sidebar__agent-action--delete"
														onClick={() => onAgentRowDelete(row)}
														aria-label={`刪除對話「${label}」`}
													>
														<AppIcon name="delete" size={16} />
													</button>
												) : null}
												{onAgentRowRename && onAgentRowDelete ? (
													<ConversationActionsMenu
														label={label}
														onRename={() => setRenamingId(row.id)}
														onDelete={() => onAgentRowDelete(row)}
													/>
												) : null}
											</span>
										) : null}
									</li>
								);
							})}
						</ul>
					</nav>
				) : null}

				{showAgentList ? null : loading && items.length === 0 ? (
					<ConversationListLoading />
				) : visibleItems.length === 0 ? (
					(() => {
						const hasItems = items.length > 0;
						const isUnreadFilter = filter === "unread" && !query;
						const isSearch = Boolean(query);
						let title: string;
						let copy: string;
						if (!hasItems) {
							title = "還沒有任何對話";
							copy = "從商品頁或商家頁聯絡賣家後，對話會出現在這裡。";
						} else if (isUnreadFilter) {
							title = "目前沒有未讀訊息";
							copy = "所有訊息都已讀完，先去逛逛新商品吧。";
						} else if (isSearch) {
							title = "找不到對話";
							copy = activeListMaybeTruncated
								? "目前只載入最近的對話，更早的還沒抓下來。"
								: "換個關鍵字再試一次。";
						} else {
							title = "找不到對話";
							copy = "換個關鍵字或篩選條件再試一次。";
						}
						return (
							<div className="chat-sidebar__empty">
								<span className="chat-sidebar__empty-icon" aria-hidden="true">
									<AppIcon name={isSearch ? "search" : "message"} size={26} />
								</span>
								<strong>{title}</strong>
								<span>{copy}</span>
								{crossTabHint ? (
									<button
										type="button"
										className="chat-sidebar__empty-action chat-sidebar__empty-action--quiet"
										onClick={crossTabHint.go}
									>
										{`${crossTabHint.label}有 ${crossTabHint.count} 筆符合`}
										<AppIcon name="arrow-right" size={16} />
									</button>
								) : null}
							</div>
						);
					})()
				) : (
					<ul className="chat-sidebar__list">
						{visibleItems.map((item) => {
							const id = item.targetUserId;
							const active = id === activeTargetId;
							return (
								<li key={id}>
									<Link
										href={`${threadHrefBase}/${id}`}
										className="chat-sidebar__item"
										aria-current={active ? "page" : undefined}
										title={collapsed ? peerName(ut, item) : undefined}
									>
										<Avatar
											src={
												peerKind === "seller"
													? item.logo_url
													: item.targetAvatar
											}
											alt={peerName(ut, item)}
											name={peerName(ut, item)}
											entity={peerKind}
											className="chat-sidebar__avatar"
											fallbackClassName="chat-sidebar__avatar--fallback"
											fallback={peerKind === "seller" ? "empty" : "initial"}
										/>
										<span className="chat-sidebar__main">
											<span className="chat-sidebar__item-head">
												<strong>{peerName(ut, item)}</strong>
												<small>{formatTime(item.lastMessageTimeMs)}</small>
											</span>
											<span className="chat-sidebar__preview">
												{previewText(ut, item.preview)}
											</span>
										</span>
										{item.unreadCount > 0 ? (
											<span
												className="chat-sidebar__badge"
												role="status"
												aria-label={`${item.unreadCount} 則未讀`}
											>
												{item.unreadCount > 99 ? "99+" : item.unreadCount}
											</span>
										) : null}
									</Link>
								</li>
							);
						})}
					</ul>
				)}
			</div>

			{rangeLabel ? <p className="chat-sidebar__range">{rangeLabel}</p> : null}
		</aside>
	);
}
