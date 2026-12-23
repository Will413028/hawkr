"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { Button } from "@/components/ui";
import CandidateBrowser from "./CandidateBrowser";
import QuoteBatchSummary from "./QuoteBatchSummary";
import QuoteComparePanel from "./QuoteComparePanel";
import RfqDraftFlow from "./RfqDraftFlow";
import type {
	RfqCommandResult,
	RfqPricePreview,
	RfqPricePreviewCommand,
} from "./rfq-price-contract";
import type {
	RfqPublicationApproval,
	RfqPublicationExecuteCommand,
	RfqPublicationPreviewCommand,
	RfqPublicationResult,
} from "./rfq-publication-contract";
import { quotesViewRequested, writeQuotesView } from "./routes";
import type {
	ProcurementCandidate,
	ProcurementSlots,
	PublishedRfqPublication,
} from "./types";
import { useRfqRuntimeSnapshot } from "./useRfqRuntimeSnapshot";

type WorkspaceView =
	| "candidates"
	| "rfq-draft"
	| "quote-invites"
	| "quote-compare";

const CANVAS_LABEL: Record<Exclude<WorkspaceView, "quote-compare">, string> = {
	candidates: "候選資料工作台",
	"rfq-draft": "價格確認工作台",
	"quote-invites": "詢價狀態工作台",
};

interface CandidateCanvasProps {
	candidateSet:
		| React.ComponentProps<typeof CandidateBrowser>["candidateSet"]
		| null;
	publishedPublication: PublishedRfqPublication | null;
	buyerCurrencyCode: string;
	candidatesStale: boolean;
	pendingSelectionCandidateIds: React.ComponentProps<
		typeof CandidateBrowser
	>["pendingSelectionCandidateIds"];
	onToggleSelection: (candidate: ProcurementCandidate) => void;
	onOpenCandidate: (candidate: ProcurementCandidate) => void;
	onRetrySearch: () => void;
	requestId: string | null;
	revisionId: string | null;
	conversationId: string | null;
	slots: ProcurementSlots;
	onReturnToConversation: () => void;
	onInteractionLockChange?: (locked: boolean) => void;
	hidden?: boolean;
	headingRef?: React.Ref<HTMLHeadingElement>;
	onPreviewRfqPrice: (
		command: RfqPricePreviewCommand,
	) => Promise<RfqCommandResult<RfqPricePreview>>;
	onPreviewRfqPublication: (
		command: RfqPublicationPreviewCommand,
	) => Promise<RfqCommandResult<RfqPublicationApproval>>;
	onExecuteRfqPublication: (
		command: RfqPublicationExecuteCommand,
	) => Promise<RfqCommandResult<RfqPublicationResult>>;
	onRefreshSnapshot: () => Promise<boolean>;
	rfqPriceRangeEnabled: boolean;
	rfqApprovalEnabled: boolean;
	addressChange: React.ComponentProps<typeof RfqDraftFlow>["addressChange"];
	referenceImagesChange?: React.ComponentProps<
		typeof RfqDraftFlow
	>["referenceImagesChange"];
}

export default function CandidateCanvas({
	candidateSet,
	publishedPublication,
	buyerCurrencyCode,
	candidatesStale,
	pendingSelectionCandidateIds,
	onToggleSelection,
	onOpenCandidate,
	onRetrySearch,
	requestId,
	revisionId,
	conversationId,
	slots,
	onReturnToConversation,
	onInteractionLockChange,
	hidden = false,
	headingRef,
	onPreviewRfqPrice,
	onPreviewRfqPublication,
	onExecuteRfqPublication,
	onRefreshSnapshot,
	rfqPriceRangeEnabled,
	rfqApprovalEnabled,
	addressChange,
	referenceImagesChange,
}: CandidateCanvasProps) {
	const t = useTranslations("procurementAssistant");
	const [workspaceView, setWorkspaceView] = React.useState<WorkspaceView>(
		candidateSet ? "candidates" : "quote-invites",
	);
	const [rfqInteractionLocked, setRfqInteractionLocked] = React.useState(false);
	React.useEffect(() => {
		onInteractionLockChange?.(rfqInteractionLocked);
	}, [onInteractionLockChange, rfqInteractionLocked]);
	React.useEffect(
		() => () => onInteractionLockChange?.(false),
		[onInteractionLockChange],
	);
	const selectedCandidates = candidateSet
		? candidateSet.candidates.filter((candidate) => candidate.selected)
		: [];
	const candidateSelectionIdentity = JSON.stringify([
		candidateSet?.candidateSetId ?? null,
		selectedCandidates.map((candidate) => candidate.candidateId).sort(),
	]);
	const rfqDraftIdentity = JSON.stringify([
		requestId ?? null,
		revisionId ?? null,
	]);
	const previousCandidateSelectionIdentityRef = React.useRef(
		candidateSelectionIdentity,
	);

	React.useEffect(() => {
		if (!candidateSet) return;
		if (rfqPriceRangeEnabled || workspaceView === "candidates") return;
		if (workspaceView === "quote-compare") return;
		setWorkspaceView("candidates");
	}, [candidateSet, rfqPriceRangeEnabled, workspaceView]);

	React.useEffect(() => {
		if (rfqInteractionLocked) return;
		if (
			previousCandidateSelectionIdentityRef.current ===
			candidateSelectionIdentity
		)
			return;
		previousCandidateSelectionIdentityRef.current = candidateSelectionIdentity;
		setWorkspaceView("candidates");
	}, [candidateSelectionIdentity, rfqInteractionLocked]);

	const [publicationExecuted, setPublicationExecuted] = React.useState(false);
	const published = publicationExecuted || publishedPublication !== null;

	React.useEffect(() => {
		if (!candidateSet) return;
		if (workspaceView !== "quote-invites" || published) return;
		setWorkspaceView("candidates");
	}, [candidateSet, published, workspaceView]);

	React.useEffect(() => {
		if (!publicationExecuted) return;
		setWorkspaceView("quote-invites");
	}, [publicationExecuted]);

	React.useEffect(() => {
		if (quotesViewRequested(window.location.search)) {
			setWorkspaceView("quote-compare");
		}
	}, []);

	const comparing = workspaceView === "quote-compare";
	const showingQuotes = workspaceView === "quote-invites" || comparing;
	const runtime = useRfqRuntimeSnapshot(
		showingQuotes ? conversationId : null,
		showingQuotes ? requestId : null,
	);
	const openCompare = () => {
		writeQuotesView(true);
		setWorkspaceView("quote-compare");
	};
	const closeCompare = () => {
		writeQuotesView(false);
		setWorkspaceView("quote-invites");
	};

	return (
		<aside
			id="hawkr-agent-candidate-canvas"
			className="hawkr-agent-canvas"
			hidden={hidden}
			aria-label={
				workspaceView === "quote-compare"
					? t("quoteCompareWorkbench")
					: CANVAS_LABEL[workspaceView]
			}
		>
			{comparing ? (
				<header className="hawkr-agent-canvas__head">
					<button
						type="button"
						className="hawkr-agent-canvas__back"
						onClick={closeCompare}
						aria-label={t("quoteCompareBack")}
					>
						<AppIcon name="arrow-left" size={17} aria-hidden="true" />
					</button>
					<h2 className="hawkr-agent-canvas__title">
						{t("quoteCompareTitle")}
					</h2>
					<span className="hawkr-agent-canvas__draft-state">
						{t("quoteCompareState")}
					</span>
				</header>
			) : workspaceView !== "candidates" && candidateSet ? (
				<header className="hawkr-agent-canvas__head">
					<button
						type="button"
						className="hawkr-agent-canvas__back"
						disabled={rfqInteractionLocked}
						onClick={() => setWorkspaceView("candidates")}
						aria-label="返回候選資料"
					>
						<AppIcon name="arrow-left" size={17} aria-hidden="true" />
					</button>
					<h2 className="hawkr-agent-canvas__title">
						{workspaceView === "rfq-draft" ? "確認價格範圍" : "詢價已建立"}
					</h2>
					<span className="hawkr-agent-canvas__draft-state">
						{workspaceView === "rfq-draft" ? "價格流程" : "已建立"}
					</span>
				</header>
			) : null}

			<div className="hawkr-agent-canvas__body">
				<div hidden={workspaceView !== "candidates"}>
					{published ? (
						<div className="hawkr-agent-canvas__resume">
							<AppIcon name="document" size={20} aria-hidden="true" />
							<div>
								<strong>這份需求已建立詢價</strong>
								<p>收件人分布與目前的回價進度都在詢價狀態裡。</p>
							</div>
							<Button
								variant="bordered"
								color="default"
								onClick={() => setWorkspaceView("quote-invites")}
								endContent={
									<AppIcon name="arrow-right" size={18} aria-hidden="true" />
								}
							>
								查看詢價狀態
							</Button>
						</div>
					) : null}
					{candidateSet ? (
						<CandidateBrowser
							candidateSet={candidateSet}
							candidatesStale={candidatesStale}
							pendingSelectionCandidateIds={pendingSelectionCandidateIds}
							onToggleSelection={onToggleSelection}
							onOpenCandidate={onOpenCandidate}
							onRetrySearch={onRetrySearch}
							onStartRfqDraft={() => setWorkspaceView("rfq-draft")}
							rfqDraftEnabled={rfqPriceRangeEnabled}
							headingRef={headingRef}
						/>
					) : null}
				</div>
				{rfqPriceRangeEnabled && candidateSet ? (
					<div hidden={workspaceView !== "rfq-draft"}>
						<RfqDraftFlow
							key={rfqDraftIdentity}
							requestId={requestId}
							revisionId={revisionId}
							candidateSetId={candidateSet.candidateSetId}
							slots={slots}
							buyerCurrencyCode={buyerCurrencyCode}
							candidates={selectedCandidates}
							onBackToCandidates={() => setWorkspaceView("candidates")}
							onReturnToConversation={onReturnToConversation}
							onPreviewRfqPrice={onPreviewRfqPrice}
							onPreviewRfqPublication={onPreviewRfqPublication}
							onExecuteRfqPublication={onExecuteRfqPublication}
							onRefreshSnapshot={onRefreshSnapshot}
							onInteractionLockChange={setRfqInteractionLocked}
							onPublicationExecuted={() => setPublicationExecuted(true)}
							approvalEnabled={rfqApprovalEnabled}
							addressChange={addressChange}
							referenceImagesChange={referenceImagesChange}
							published={published}
						/>
					</div>
				) : null}
				<div hidden={workspaceView !== "quote-invites"}>
					<QuoteBatchSummary
						slots={slots}
						publication={runtime.publication}
						counts={runtime.counts}
						onCompareQuotes={openCompare}
						onViewSnapshot={
							rfqPriceRangeEnabled && candidateSet
								? () => setWorkspaceView("rfq-draft")
								: undefined
						}
					/>
				</div>
				{comparing && requestId ? (
					<QuoteComparePanel
						conversationId={conversationId}
						requestId={requestId}
						runtime={runtime}
					/>
				) : null}
			</div>
		</aside>
	);
}
