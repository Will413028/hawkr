"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import type {
	CreateMeasureRequestSchema,
	Measure,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { MeasureState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { type ReactNode, useState } from "react";
import { Field, Section } from "@/app/admin/governance/DetailBits";
import {
	BUYER_MEASURE_CREATED_TEXT,
	buyerKindOptions,
} from "@/app/admin/measures/buyer-measure";
import CreateBuyerMeasureDialog from "@/app/admin/measures/CreateBuyerMeasureDialog";
import {
	type GovernanceNotice,
	GovernanceNoticeBanner,
} from "@/app/admin/merchants/[id]/GovernanceNotice";
import {
	measureKindLabel,
	measureStateBadge,
	violationSeverityText,
} from "@/app/admin/merchants/[id]/measure";
import {
	caseHref,
	categoriesText,
	targetText,
} from "@/app/admin/moderation/case-list";
import {
	caseStateText,
	caseStateVariant,
} from "@/app/admin/moderation/moderation-text";
import {
	AccountReference,
	BuyerReference,
} from "@/components/reference/Reference";
import { RevealAccountEmailDialog } from "@/components/reveal/RevealContactDialogs";
import { Button, StatusBadge } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import {
	currentPage,
	currentToken,
	EMPTY_PAGE_TEXT,
	firstPage,
	nextPage,
	type PageTokens,
	previousPage,
} from "@/lib/keyset-pages";
import { useRevealed } from "@/lib/use-revealed";
import { canBeUntilLifted } from "../../measures/measure-actions";
import { formatCreateDate, memberListReturnHref } from "../account-list";
import "@/styles/pages/MerchantCertificationDetail.css";
import "@/styles/pages/DelegatedOperations.css";

const PAGE_SIZE = 20;

function timeText(value: Parameters<typeof timestampDate>[0] | undefined) {
	return value ? formatDateTimeShort(timestampDate(value)) : "-";
}

function Pager({
	tokens,
	next,
	onChange,
}: {
	tokens: PageTokens;
	next: string;
	onChange: (tokens: PageTokens) => void;
}) {
	const page = currentPage(tokens);
	if (page <= 1 && !next) return null;
	return (
		<div className="header-actions">
			<Button
				variant="outline"
				onClick={() => onChange(previousPage(tokens))}
				disabled={page <= 1}
			>
				上一頁
			</Button>
			<span>第 {page} 頁</span>
			<Button
				variant="outline"
				onClick={() => onChange(nextPage(tokens, next))}
				disabled={!next}
			>
				下一頁
			</Button>
		</div>
	);
}

function ReadState({
	read,
	empty,
	fallback,
	count,
	children,
}: {
	read: { isLoading: boolean; error: unknown; refetch: () => unknown };
	empty: string;
	fallback: string;
	count: number;
	children: ReactNode;
}) {
	if (read.isLoading) return <p role="status">載入中...</p>;
	if (read.error) {
		return (
			<div className="adm-operation-error" role="alert">
				<MaterialSymbol name="error" />
				<div>{connectErrorText(read.error, fallback)}</div>
				<Button variant="outline" onClick={() => void read.refetch()}>
					重試
				</Button>
			</div>
		);
	}
	if (count === 0) return <p>{empty}</p>;
	return <div style={{ overflowX: "auto" }}>{children}</div>;
}

function MeasureTable({ measures }: { measures: readonly Measure[] }) {
	return (
		<table className="tab-table">
			<thead>
				<tr>
					<th>措施</th>
					<th>種類</th>
					<th>結束時間</th>
					<th>狀態</th>
					<th>建立時間</th>
				</tr>
			</thead>
			<tbody>
				{measures.map((measure) => {
					const state = measureStateBadge(measure.state, measure.kind);
					return (
						<tr key={measure.id}>
							<td>
								<Link href={`/admin/measures/${measure.id}`}>{measure.id}</Link>
							</td>
							<td>{measureKindLabel(measure.kind, measure.buyerId)}</td>
							<td>{endText(measure)}</td>
							<td>
								<StatusBadge variant={state.variant}>{state.label}</StatusBadge>
							</td>
							<td>{timeText(measure.createTime)}</td>
						</tr>
					);
				})}
			</tbody>
		</table>
	);
}

function endText(measure: Measure): string {
	if (measure.endTime) return timeText(measure.endTime);
	return canBeUntilLifted(measure) ? "直到解除" : "-";
}

export default function BuyerDetailPage() {
	const router = useRouter();
	const { id } = useParams<{ id: string }>();
	const listQuery = useSearchParams().get("list");
	const queryClient = useQueryClient();
	const [creating, setCreating] = useState(false);
	const [notice, setNotice] = useState<GovernanceNotice | null>(null);
	const [historyTokens, setHistoryTokens] = useState(firstPage);
	const [caseTokens, setCaseTokens] = useState(firstPage);
	const [revealing, setRevealing] = useState(false);
	const [revealed, setRevealed] = useRevealed<string>();

	const detail = useQuery(IdentityAdminService.method.getAccount, {
		accountId: id,
	});
	const account = detail.data?.account;
	const buyerId = detail.data?.account?.buyerId ?? "";
	const enabled = buyerId !== "";
	const M = ModerationAdminService.method;
	const activeMeasures = useQuery(
		M.listMeasures,
		{ buyerId, state: MeasureState.ACTIVE, pageSize: PAGE_SIZE },
		{ enabled },
	);
	const history = useQuery(
		M.listMeasures,
		{
			buyerId,
			pageSize: PAGE_SIZE,
			pageToken: currentToken(historyTokens),
		},
		{ enabled },
	);
	const cases = useQuery(
		M.listCases,
		{ buyerId, pageSize: PAGE_SIZE, pageToken: currentToken(caseTokens) },
		{ enabled },
	);
	const createMeasure = useMutation(M.createMeasure, {
		onSuccess: () => queryClient.invalidateQueries(),
	});

	const back = (
		<button
			type="button"
			className="btn-back"
			aria-label="返回列表"
			onClick={() => router.push(memberListReturnHref(listQuery))}
		>
			<MaterialSymbol name="keyboard_arrow_left" />
		</button>
	);

	if (detail.isLoading) {
		return (
			<div className="certification-detail-page">
				<p role="status">載入買家中...</p>
			</div>
		);
	}
	if (detail.error || !account) {
		return (
			<div className="certification-detail-page">
				<div className="detail-header">
					<div className="header-left">{back}</div>
				</div>
				<div className="adm-operation-error" role="alert">
					<MaterialSymbol name="error" />
					<div>{connectErrorText(detail.error, "買家讀取失敗")}</div>
				</div>
				<Button variant="outline" onClick={() => void detail.refetch()}>
					重試
				</Button>
			</div>
		);
	}

	const kinds = enabled
		? (detail.data?.creatableMeasureKinds ?? [])
		: ([] as const);
	const restricted = detail.data?.buyerRestricted === true;
	const create = async (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
	) => {
		await createMeasure.mutateAsync(request);
		setCreating(false);
		setNotice({ tone: "success", text: BUYER_MEASURE_CREATED_TEXT });
	};

	return (
		<div className="certification-detail-page">
			<div className="detail-header">
				<div className="header-left">
					{back}
					<div className="header-info">
						<div className="header-title-row">
							<h1 className="merchant-name">買家詳情</h1>
							{account.suspended && (
								<StatusBadge variant="danger">停權中</StatusBadge>
							)}
							{restricted && (
								<StatusBadge variant="warning">受限中</StatusBadge>
							)}
						</div>
						<div className="header-meta">
							帳號 <AccountReference id={account.id} />
						</div>
					</div>
				</div>
			</div>

			<GovernanceNoticeBanner notice={notice} />

			{buyerKindOptions(kinds).length > 0 && (
				<div className="header-actions">
					<Button variant="outline" onClick={() => setCreating(true)}>
						建立處分
					</Button>
				</div>
			)}

			<Section id="buyer-status" icon="person" title="目前狀態">
				<div className="info-grid">
					<Field label="狀態">
						{[account.suspended && "停權中", restricted && "受限中"]
							.filter(Boolean)
							.join("、") || "正常"}
					</Field>
					<Field label="買家">
						<BuyerReference id={buyerId} />
					</Field>
					<Field label="Email">
						{revealed ?? (account.email || "-")}
						{account.email && revealed === null && (
							<>
								{" "}
								<button
									type="button"
									className="btn-reset"
									onClick={() => setRevealing(true)}
								>
									查看完整信箱
								</button>
							</>
						)}
					</Field>
					<Field label="建立時間">{formatCreateDate(account.createTime)}</Field>
				</div>
			</Section>

			{!enabled ? (
				<p>這個帳號沒有買家身分。</p>
			) : (
				<>
					<Section
						id="buyer-active-measures"
						icon="gpp_bad"
						title="生效中的處分"
					>
						<ReadState
							read={activeMeasures}
							empty="沒有生效中的處分。"
							fallback="處分讀取失敗"
							count={activeMeasures.data?.measures.length ?? 0}
						>
							<MeasureTable measures={activeMeasures.data?.measures ?? []} />
						</ReadState>
					</Section>
					<Section id="buyer-measure-history" icon="history" title="處分歷史">
						<ReadState
							read={history}
							empty={
								currentPage(historyTokens) > 1
									? EMPTY_PAGE_TEXT
									: "沒有處分紀錄。"
							}
							fallback="處分讀取失敗"
							count={history.data?.measures.length ?? 0}
						>
							<MeasureTable measures={history.data?.measures ?? []} />
						</ReadState>
						<Pager
							tokens={historyTokens}
							next={history.data?.nextPageToken ?? ""}
							onChange={setHistoryTokens}
						/>
					</Section>
					<Section id="buyer-cases" icon="folder" title="相關案件">
						<ReadState
							read={cases}
							empty={
								currentPage(caseTokens) > 1 ? EMPTY_PAGE_TEXT : "沒有相關案件。"
							}
							fallback="案件讀取失敗"
							count={cases.data?.cases.length ?? 0}
						>
							<table className="tab-table">
								<thead>
									<tr>
										<th>對象</th>
										<th>類別</th>
										<th>嚴重度</th>
										<th>狀態</th>
										<th>開案時間</th>
									</tr>
								</thead>
								<tbody>
									{(cases.data?.cases ?? []).map((kase) => (
										<tr key={kase.id}>
											<td>
												<Link href={caseHref(kase.id, "")}>
													{targetText(kase.target?.kind ?? 0, kase)}
												</Link>
											</td>
											<td>{categoriesText(kase.categories)}</td>
											<td>{violationSeverityText(kase.severity)}</td>
											<td>
												<StatusBadge variant={caseStateVariant(kase.state)}>
													{caseStateText(kase.state)}
												</StatusBadge>
											</td>
											<td>{timeText(kase.createTime)}</td>
										</tr>
									))}
								</tbody>
							</table>
						</ReadState>
						<Pager
							tokens={caseTokens}
							next={cases.data?.nextPageToken ?? ""}
							onChange={setCaseTokens}
						/>
					</Section>
				</>
			)}

			{creating && (
				<CreateBuyerMeasureDialog
					buyerId={buyerId}
					creatableKinds={kinds}
					onClose={() => setCreating(false)}
					onConfirm={create}
				/>
			)}
			{revealing && (
				<RevealAccountEmailDialog
					accountId={account.id}
					onClose={() => setRevealing(false)}
					onRevealed={(email) => {
						setRevealed(email);
						setRevealing(false);
					}}
				/>
			)}
		</div>
	);
}
