"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import EmptyStatePanel from "@/components/shared/EmptyStatePanel";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import { Chip } from "@/components/ui/Chip";
import { SellerCardGridSkeleton } from "@/features/seller-center/components/SellerSkeletons";
import { accountQueryFn } from "@/lib/auth/account-query";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { queryKeys } from "@/lib/query/keys";
import {
	actionLabel,
	actionResourceText,
	actionResultText,
	actionTimeText,
	countsText,
	periodText,
	reasonText,
	stateChipColor,
	stateText,
} from "./display";
import {
	type DelegationActionsPage,
	type DelegationSessionsPage,
	type DelegationSessionView,
	isFailedAction,
	listDelegationActions,
	listDelegationSessions,
} from "./repo";

const ERROR_CLASS = "m-0 text-sm text-[var(--hkui-danger,#d4380d)]";

function SessionActions({
	sessionId,
	startedAt,
}: {
	sessionId: string;
	startedAt: number;
}) {
	const t = useTranslations("seller.delegationActivity");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useInfiniteQuery({
		queryKey: queryKeys.seller.delegationActions(identity, sessionId),
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			listDelegationActions(sessionId, { pageToken: pageParam }),
		),
		initialPageParam: "",
		getNextPageParam: (last: DelegationActionsPage) =>
			last.nextPageToken || undefined,
	});
	const actions = query.data?.pages.flatMap((page) => page.actions) ?? [];

	if (query.isPending) {
		return <SellerCardGridSkeleton variant="panel" count={1} />;
	}
	if (query.isError && actions.length === 0) {
		return (
			<div className="flex flex-col items-start gap-2">
				<p className={ERROR_CLASS} role="alert">
					{errorText(query.error, defaults)}
				</p>
				<Button
					variant="bordered"
					color="default"
					size="sm"
					onClick={() => void query.refetch()}
				>
					{t("retry")}
				</Button>
			</div>
		);
	}
	if (actions.length === 0) {
		return (
			<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
				{t("noActions")}
			</p>
		);
	}
	return (
		<div className="flex flex-col gap-2">
			<ul
				className="m-0 flex list-none flex-col gap-2 p-0"
				aria-label={t("actionsLabel")}
			>
				{actions.map((action) => (
					<li
						key={action.id}
						className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-sm text-[var(--hkui-foreground)]"
					>
						<span className="text-xs text-[var(--hkui-foreground-muted)]">
							{actionTimeText(action, startedAt)}
						</span>
						<span>{actionLabel(ut, action)}</span>
						<span className="min-w-0 flex-1 truncate text-[var(--hkui-foreground-soft)]">
							{actionResourceText(ut, action)}
						</span>
						<span
							className={
								isFailedAction(action)
									? "text-[var(--hkui-danger,#d4380d)]"
									: "text-[var(--hkui-foreground-soft)]"
							}
						>
							{actionResultText(ut, action)}
						</span>
					</li>
				))}
			</ul>
			{query.isError ? (
				<p className={ERROR_CLASS} role="alert">
					{errorText(query.error, defaults)}
				</p>
			) : null}
			{query.hasNextPage ? (
				<div className="flex justify-center">
					<Button
						variant="bordered"
						color="default"
						size="sm"
						disabled={query.isFetchingNextPage}
						onClick={() => void query.fetchNextPage()}
					>
						{t("loadMoreActions")}
					</Button>
				</div>
			) : null}
		</div>
	);
}

function SessionRow({
	session,
	retentionDays,
}: {
	session: DelegationSessionView;
	retentionDays: number;
}) {
	const t = useTranslations("seller.delegationActivity");
	const ut = useUiText();
	const [open, setOpen] = React.useState(false);
	const panelId = `delegation-actions-${session.id}`;
	const reason = reasonText(ut, session);
	const state = stateText(ut, session);
	return (
		<li className="seller-card flex flex-col gap-3">
			<div className="flex flex-wrap items-start justify-between gap-3">
				<div className="flex min-w-0 flex-col gap-1">
					<div className="flex flex-wrap items-center gap-2">
						{state ? (
							<Chip variant="flat" color={stateChipColor(session)} size="sm">
								{state}
							</Chip>
						) : null}
						<strong className="text-base font-medium text-hk-heading">
							{session.displayCode}
						</strong>
					</div>
					<small className="text-xs text-foreground-soft">
						{[
							reason ? t("reason", { reason }) : "",
							session.caseReference
								? t("caseReference", { code: session.caseReference })
								: "",
						]
							.filter(Boolean)
							.join(" · ")}
					</small>
					<small className="text-xs text-foreground-soft">
						{periodText(t, session)}
					</small>
				</div>
				<div className="flex flex-col items-end gap-1">
					<span className="text-sm text-[var(--hkui-foreground)]">
						{t("staffName", { name: session.adminDisplayName })}
					</span>
					<span className="text-xs text-foreground-soft">
						{session.recordsExpired
							? t("recordsExpired", { days: retentionDays })
							: countsText(t, session)}
					</span>
				</div>
			</div>
			{session.recordsExpired ? null : (
				<>
					<div className="flex justify-end">
						<Button
							variant="bordered"
							color="default"
							size="sm"
							aria-expanded={open}
							aria-controls={panelId}
							endContent={
								<AppIcon
									name={open ? "chevron-up" : "chevron-down"}
									size={16}
								/>
							}
							onClick={() => setOpen((current) => !current)}
						>
							{open ? t("collapse") : t("expand")}
						</Button>
					</div>
					{open ? (
						<div id={panelId}>
							<SessionActions
								sessionId={session.id}
								startedAt={session.startedAt}
							/>
						</div>
					) : null}
				</>
			)}
		</li>
	);
}

export default function DelegationActivityPage() {
	const t = useTranslations("seller.delegationActivity");
	const defaults = useDefaultErrorText();
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const query = useInfiniteQuery({
		queryKey: queryKeys.seller.delegationSessions(identity),
		queryFn: accountQueryFn(status, ({ pageParam }: { pageParam: string }) =>
			listDelegationSessions({ pageToken: pageParam }),
		),
		initialPageParam: "",
		getNextPageParam: (last: DelegationSessionsPage) =>
			last.nextPageToken || undefined,
	});
	const sessions = query.data?.pages.flatMap((page) => page.sessions) ?? [];

	return (
		<SellerPageShell title={t("title")} subtitle={t("subtitle")}>
			{query.isPending ? (
				<SellerCardGridSkeleton variant="panel" count={3} />
			) : query.isError && sessions.length === 0 ? (
				<Card className="flex flex-col items-center gap-3 p-6 text-center text-sm text-[var(--hkui-foreground-soft)]">
					<p className="m-0">{errorText(query.error, defaults)}</p>
					<Button
						variant="bordered"
						color="default"
						size="sm"
						onClick={() => void query.refetch()}
					>
						{t("retry")}
					</Button>
				</Card>
			) : sessions.length === 0 && !query.hasNextPage ? (
				<EmptyStatePanel
					icon="shield"
					title={t("emptyTitle")}
					description={t("emptyDescription")}
				/>
			) : (
				<div className="flex flex-col gap-[var(--hkui-space-4)]">
					<ul className="m-0 flex list-none flex-col gap-3 p-0">
						{sessions.map((session) => (
							<SessionRow
								key={session.id}
								session={session}
								retentionDays={query.data?.pages[0]?.auditRetentionDays ?? 0}
							/>
						))}
					</ul>
					{query.isError ? (
						<p className={`${ERROR_CLASS} text-center`} role="alert">
							{errorText(query.error, defaults)}
						</p>
					) : null}
					{query.hasNextPage ? (
						<div className="flex justify-center">
							<Button
								variant="bordered"
								color="default"
								size="sm"
								disabled={query.isFetchingNextPage}
								onClick={() => void query.fetchNextPage()}
							>
								{t("loadMoreSessions")}
							</Button>
						</div>
					) : null}
				</div>
			)}
		</SellerPageShell>
	);
}
