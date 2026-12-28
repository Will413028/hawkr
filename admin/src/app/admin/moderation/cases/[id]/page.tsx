"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import type { CaseInquiry } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/case_inquiry_pb";
import {
	type CreateMeasureRequestSchema,
	type Measure,
	MeasureKind,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	CaseState,
	ModerationAdminService,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Field, Section } from "@/app/admin/governance/DetailBits";
import DecideMeasureRequestDialog from "@/app/admin/measures/[id]/DecideMeasureRequestDialog";
import {
	BUYER_MEASURE_CREATED_TEXT,
	buyerKindOptions,
} from "@/app/admin/measures/buyer-measure";
import CreateBuyerMeasureDialog from "@/app/admin/measures/CreateBuyerMeasureDialog";
import {
	buildDecideHideAppeal,
	type DecideForm,
} from "@/app/admin/measures/measure-actions";
import { requestStateText } from "@/app/admin/measures/measure-inbox";
import { buyerHref } from "@/app/admin/members/account-list";
import CreateMeasureDialog from "@/app/admin/merchants/[id]/CreateMeasureDialog";
import CreateRiskMeasureDialog from "@/app/admin/merchants/[id]/CreateRiskMeasureDialog";
import CreateTerminationDialog from "@/app/admin/merchants/[id]/CreateTerminationDialog";
import {
	type GovernanceNotice,
	GovernanceNoticeBanner,
} from "@/app/admin/merchants/[id]/GovernanceNotice";
import {
	measureKindLabel,
	measureStateBadge,
	terminationAvailability,
	terminationCreatedText,
	violationSeverityText,
} from "@/app/admin/merchants/[id]/measure";
import {
	MEASURE_CREATED_TEXT,
	VIOLATION_MEASURE_CREATED_TEXT,
} from "@/app/admin/merchants/[id]/store-detail";
import { useStoreDetail } from "@/app/admin/merchants/[id]/use-store-detail";
import {
	Button,
	DeadlineText,
	Dialog,
	StatusBadge,
	useToast,
} from "@/components/UI";
import { type ConflictText, runAction } from "@/lib/connect-action";
import { connectErrorText, ShownError } from "@/lib/error-text";
import {
	currentPage,
	currentToken,
	firstPage,
	nextPage,
	previousPage,
} from "@/lib/keyset-pages";
import { policyCategoryText } from "@/lib/policy-category";
import { LIST_REFRESH_MS, useNow } from "@/lib/use-now";
import { useScrollToHash } from "@/lib/use-scroll-to-hash";
import {
	CASE_CHANGED_TEXT,
	MARK_FAILED_TEXT,
	SEVERITY_FAILED_TEXT,
} from "../../case-actions";
import {
	CASE_CONFLICT_TEXT,
	canDecide,
	DECIDE_FAILED_TEXT,
	hasViolationRecord,
	REASON_MAX_LENGTH,
	REVERSE_FAILED_TEXT,
	takedownSubmissions,
	validateReverseReason,
} from "../../case-decide";
import { caseDueDisplay, caseListHref, reportAnchorId } from "../../case-list";
import { timeText } from "../../case-snapshot";
import {
	INQUIRY_ALREADY_REPLIED_TEXT,
	INQUIRY_ALREADY_WITHDRAWN_TEXT,
	INQUIRY_FAILED_TEXT,
} from "../../inquiry-actions";
import {
	caseDecisionText,
	caseMeasureRelationText,
	caseStateText,
	caseStateVariant,
	findingStatusText,
	targetKindText,
} from "../../moderation-text";
import { useCaseInquiries } from "../../use-case-inquiries";
import { CaseInquiriesSection } from "./CaseInquiries";
import { CaseNotesSection } from "./CaseNotes";
import { CaseReportsSection } from "./CaseReports";
import { CaseSnapshotsSection } from "./CaseSnapshots";
import ChangeCaseSeverityDialog from "./ChangeCaseSeverityDialog";
import CreateCaseInquiryDialog from "./CreateCaseInquiryDialog";
import DecideModerationCaseDialog from "./DecideModerationCaseDialog";
import MarkReportDialog from "./MarkReportDialog";
import RecordInquiryReplyDialog from "./RecordInquiryReplyDialog";
import WithdrawInquiryDialog from "./WithdrawInquiryDialog";
import "@/styles/pages/MerchantCertificationDetail.css";
import "@/styles/pages/DelegatedOperations.css";

const conflictText: ConflictText = CASE_CONFLICT_TEXT;
const REPORT_PAGE_SIZE = 100;

type DialogState =
	| { name: "decide" }
	| { name: "severity" }
	| { name: "mark"; reportId: string }
	| { name: "inquiry" }
	| { name: "inquiryReply"; inquiry: CaseInquiry }
	| { name: "inquiryWithdraw"; inquiry: CaseInquiry }
	| { name: "measure" }
	| { name: "risk" }
	| { name: "termination" }
	| { name: "buyerMeasure" }
	| { name: "hideAppeal"; requestId: string }
	| null;

export default function ModerationCaseDetailPage() {
	const router = useRouter();
	const params = useParams<{ id: string }>();
	const id = params.id;
	const queryClient = useQueryClient();
	const { showToast } = useToast();
	const [dialog, setDialog] = useState<DialogState>(null);
	const [notice, setNotice] = useState<GovernanceNotice | null>(null);
	const now = useNow(LIST_REFRESH_MS);
	const [reverseFindingId, setReverseFindingId] = useState<string | null>(null);
	const [reverseReason, setReverseReason] = useState("");
	const [reverseError, setReverseError] = useState<string | null>(null);
	const [reversing, setReversing] = useState(false);
	const detail = useQuery(ModerationAdminService.method.getCase, { id });
	const M = ModerationAdminService.method;
	const invalidate = { onSuccess: () => queryClient.invalidateQueries() };
	const decide = useMutation(M.decideCase, invalidate);
	const reverse = useMutation(M.revokeHide, invalidate);
	const changeSeverity = useMutation(M.changeCaseSeverity, invalidate);
	const mark = useMutation(M.markReport, invalidate);
	const createInquiry = useMutation(M.createCaseInquiry, invalidate);
	const inquiryReply = useMutation(M.recordCaseInquiryReply, invalidate);
	const withdrawInquiry = useMutation(M.withdrawCaseInquiry, invalidate);
	const createMeasure = useMutation(M.createMeasure, invalidate);
	const decideAppeal = useMutation(M.decideAppeal, invalidate);
	const [reportPages, setReportPages] = useState(firstPage);
	const reportList = useQuery(ModerationAdminService.method.listCaseReports, {
		caseId: id,
		pageSize: REPORT_PAGE_SIZE,
		pageToken: currentToken(reportPages),
	});
	const soughtReport = useRef(false);
	const [reportLocated, setReportLocated] = useState(false);
	useEffect(() => {
		const data = reportList.data;
		if (soughtReport.current || !data) return;
		const anchor = window.location.hash.slice(1);
		if (
			!anchor.startsWith(reportAnchorId("")) ||
			data.reports.some((r) => reportAnchorId(r.id) === anchor) ||
			!data.nextPageToken
		) {
			soughtReport.current = true;
			setReportLocated(true);
			return;
		}
		setReportPages((pages) =>
			currentToken(pages) === data.nextPageToken
				? pages
				: nextPage(pages, data.nextPageToken),
		);
	}, [reportList.data]);
	const listQuery = useSearchParams().get("list");
	const inquiries = useCaseInquiries(id);
	const kase = detail.data?.case;
	const creatable = detail.data?.canCreateMeasure
		? detail.data.creatableMeasureKinds
		: [];
	const storeTermination = creatable.includes(MeasureKind.TERMINATION);
	const store = useStoreDetail(storeTermination ? (kase?.storeId ?? "") : "");
	const termination = terminationAvailability(store.data);
	useScrollToHash(
		!detail.isLoading &&
			!!kase &&
			!inquiries.loading &&
			(reportLocated || reportList.isError),
	);
	const findings = detail.data?.findings ?? [];
	const measures = detail.data?.measures ?? [];
	const revocable = findings.find(
		(f) => f.id === reverseFindingId && f.canRevokeHide,
	);
	const snapshots = detail.data?.snapshots ?? [];
	const reports = reportList.data?.reports ?? [];

	const back = (
		<button
			type="button"
			className="btn-back"
			aria-label="返回列表"
			onClick={() => router.push(caseListHref(listQuery))}
		>
			<MaterialSymbol name="keyboard_arrow_left" />
		</button>
	);

	if (detail.isLoading) {
		return (
			<div className="certification-detail-page">
				<p role="status">載入案件中...</p>
			</div>
		);
	}
	if (detail.error || !kase) {
		return (
			<div className="certification-detail-page">
				<div className="detail-header">
					<div className="header-left">{back}</div>
				</div>
				<div className="adm-operation-error" role="alert">
					<MaterialSymbol name="error" />
					<div>{connectErrorText(detail.error, "案件讀取失敗")}</div>
				</div>
				<Button variant="outline" onClick={() => void detail.refetch()}>
					重試
				</Button>
			</div>
		);
	}

	const runCase = async (
		call: () => Promise<unknown>,
		fallback: string,
		stillAllowed: (
			data: NonNullable<typeof detail.data>,
			reportPage: NonNullable<typeof reportList.data>["reports"],
		) => boolean | undefined,
		text: ConflictText = CASE_CHANGED_TEXT,
	) => {
		let allowed = true;
		const result = await runAction(call, {
			reload: async () => {
				const [reloaded, listed] = await Promise.all([
					detail.refetch(),
					reportList.refetch(),
				]);
				allowed =
					!reloaded.data ||
					!listed.data ||
					stillAllowed(reloaded.data, listed.data.reports) !== false;
			},
			fallback,
			conflictText: text,
		});
		if (!result.ok) {
			if (result.kind === "conflict" && !allowed) {
				setDialog(null);
				showToast(result.text, "warning");
				return;
			}
			throw new ShownError(result.text);
		}
		setDialog(null);
		setNotice(null);
	};

	const handleDecide = (request: Parameters<typeof decide.mutateAsync>[0]) =>
		runCase(
			() => decide.mutateAsync(request),
			DECIDE_FAILED_TEXT,
			(data) => data.case && canDecide(data.case),
			conflictText,
		);
	const handleSeverity = (
		request: Parameters<typeof changeSeverity.mutateAsync>[0],
	) =>
		runCase(
			() => changeSeverity.mutateAsync(request),
			SEVERITY_FAILED_TEXT,
			(data) => data.case?.canChangeSeverity,
		);
	const handleMark = (request: Parameters<typeof mark.mutateAsync>[0]) =>
		runCase(
			() => mark.mutateAsync(request),
			MARK_FAILED_TEXT,
			(_, reportPage) =>
				reportPage.some((r) => r.id === request.reportId && r.canMark),
		);
	const handleCreateInquiry = (
		request: Parameters<typeof createInquiry.mutateAsync>[0],
	) =>
		runCase(
			() => createInquiry.mutateAsync(request),
			INQUIRY_FAILED_TEXT,
			(data) => data.case?.canCreateInquiry,
		);
	const handleInquiryReply = async (
		request: Parameters<typeof inquiryReply.mutateAsync>[0],
	) => {
		let alreadyRecorded = false;
		await runCase(
			async () => {
				const res = await inquiryReply.mutateAsync(request);
				alreadyRecorded = res.alreadyRecorded;
			},
			INQUIRY_FAILED_TEXT,
			() => true,
		);
		if (alreadyRecorded) {
			setNotice({ tone: "success", text: INQUIRY_ALREADY_REPLIED_TEXT });
		}
	};
	const handleWithdrawInquiry = async (inquiryId: string) => {
		let alreadyWithdrawn = false;
		await runCase(
			async () => {
				const res = await withdrawInquiry.mutateAsync({ id: inquiryId });
				alreadyWithdrawn = res.alreadyWithdrawn;
			},
			INQUIRY_FAILED_TEXT,
			() => true,
		);
		if (alreadyWithdrawn) {
			setNotice({ tone: "success", text: INQUIRY_ALREADY_WITHDRAWN_TEXT });
		}
	};
	const created = async (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
		text: (measure: Measure | undefined) => string,
	) => {
		const res = await createMeasure.mutateAsync(request);
		setDialog(null);
		setNotice({ tone: "success", text: text(res.measure) });
	};

	const handleHideAppeal = (requestId: string, form: DecideForm) =>
		runCase(
			() => decideAppeal.mutateAsync(buildDecideHideAppeal(requestId, form)),
			"裁定失敗，案件沒有變動；請確認網路狀態後再試一次。",
			(data) =>
				data.findings.some(
					(f) => f.appeal?.id === requestId && f.canDecideAppeal,
				),
		);

	const openReverse = (findingId: string) => {
		setReverseReason("");
		setReverseError(null);
		setReverseFindingId(findingId);
	};
	const closeReverse = () => {
		setReverseFindingId(null);
		setReverseReason("");
		setReverseError(null);
	};

	const submitReverse = async () => {
		if (reversing || !revocable) return;
		const invalid = validateReverseReason(reverseReason);
		if (invalid) {
			setReverseError(invalid);
			return;
		}
		setReverseError(null);
		setReversing(true);
		const violationId = revocable.id;
		const result = await runAction(
			() => reverse.mutateAsync({ violationId, reason: reverseReason }),
			{
				reload: async () => {
					await detail.refetch();
				},
				fallback: REVERSE_FAILED_TEXT,
				conflictText,
			},
		);
		setReversing(false);
		if (!result.ok) {
			if (result.code === Code.FailedPrecondition) {
				const reloaded = await detail.refetch();
				if (
					!reloaded.data?.findings.some(
						(f) => f.id === violationId && f.canRevokeHide,
					)
				) {
					closeReverse();
					showToast(result.text, "warning");
					return;
				}
			}
			setReverseError(result.text);
			return;
		}
		closeReverse();
	};
	const storeSubject = !!kase.storeId;
	const canWarnOrSuspend =
		storeSubject &&
		(creatable.includes(MeasureKind.WARNING) ||
			creatable.includes(MeasureKind.SUSPENSION));
	const canSuspendStore =
		storeSubject && creatable.includes(MeasureKind.SUSPENSION);
	const canTerminate = storeSubject && storeTermination;
	const buyerKinds = kase.buyerId ? buyerKindOptions(creatable) : [];
	const due = caseDueDisplay(kase, now);
	const markReport =
		dialog?.name === "mark"
			? reports.find((report) => report.id === dialog.reportId)
			: undefined;

	return (
		<div className="certification-detail-page">
			<div className="detail-header">
				<div className="header-left">
					{back}
					<div className="header-info">
						<div className="header-title-row">
							<h1 className="merchant-name">檢舉案件</h1>
							<StatusBadge variant={caseStateVariant(kase.state)}>
								{caseStateText(kase.state)}
							</StatusBadge>
							{kase.awaitingSeller && (
								<StatusBadge variant="warning">等賣家</StatusBadge>
							)}
						</div>
						<div className="header-meta">
							案件 {kase.id}・開案於 {timeText(kase.createTime)}
						</div>
					</div>
				</div>
			</div>

			<GovernanceNoticeBanner notice={notice} />

			<div
				className="header-actions"
				style={{ display: "flex", flexWrap: "wrap", gap: 16 }}
			>
				{canDecide(kase) && (
					<Button
						variant="primary"
						onClick={() => setDialog({ name: "decide" })}
					>
						決定
					</Button>
				)}
				{canWarnOrSuspend && (
					<Button
						variant="outline"
						onClick={() => setDialog({ name: "measure" })}
					>
						建立措施
					</Button>
				)}
				{canSuspendStore && (
					<Button variant="outline" onClick={() => setDialog({ name: "risk" })}>
						建立風險措施
					</Button>
				)}
				{buyerKinds.length > 0 && (
					<Button
						variant="outline"
						onClick={() => setDialog({ name: "buyerMeasure" })}
					>
						建立處分
					</Button>
				)}
				{canTerminate && termination.canCreate && (
					<Button
						variant="outline"
						onClick={() => setDialog({ name: "termination" })}
					>
						終止合作
					</Button>
				)}
				{canTerminate && store.isError && (
					<div className="adm-operation-error" role="alert">
						<MaterialSymbol name="error" />
						<div>{connectErrorText(store.error, "店家資料讀取失敗")}</div>
						<Button variant="outline" onClick={() => void store.refetch()}>
							重試
						</Button>
					</div>
				)}
				{kase.canCreateInquiry && (
					<Button
						variant="outline"
						onClick={() => setDialog({ name: "inquiry" })}
					>
						詢問賣家
					</Button>
				)}
				{kase.canChangeSeverity && (
					<Button
						variant="outline"
						onClick={() => setDialog({ name: "severity" })}
					>
						改嚴重度
					</Button>
				)}
			</div>

			<Section id="moderation-case-summary" icon="folder" title="案件">
				<div className="info-grid">
					<Field label="對象種類">
						{targetKindText(kase.target?.kind ?? 0)}
					</Field>
					<Field label="對象">{kase.target?.id ?? "-"}</Field>
					<Field label="檢舉數">{kase.reportCount.toString()}</Field>
					{kase.storeId && (
						<Field label="店家">
							<Link href={`/admin/merchants/${kase.storeId}`}>
								{kase.storeId}
							</Link>
						</Field>
					)}
					{kase.buyerId && (
						<Field label="買家">
							{kase.accountId ? (
								<Link href={buyerHref(kase.accountId)}>{kase.buyerId}</Link>
							) : (
								kase.buyerId
							)}
						</Field>
					)}
					<Field label="嚴重度">{violationSeverityText(kase.severity)}</Field>
					<Field label="處理期限">
						<DeadlineText display={due} title={timeText(kase.dueTime)} />
						{kase.state !== CaseState.CLOSED && `（${timeText(kase.dueTime)}）`}
						{kase.pausedTime && `・自 ${timeText(kase.pausedTime)} 起暫停`}
					</Field>
					{kase.state === CaseState.CLOSED && (
						<>
							<Field label="決定">{caseDecisionText(kase.decision)}</Field>
							<Field label="結案的管理員">{kase.decidedBy || "-"}</Field>
							<Field label="結案時間">{timeText(kase.resolveTime)}</Field>
							{kase.decisionNote && (
								<Field label="給檢舉人的說明">{kase.decisionNote}</Field>
							)}
						</>
					)}
				</div>
			</Section>

			<CaseSnapshotsSection snapshots={snapshots} />

			<Section
				id="moderation-case-findings"
				icon="description"
				title={`認定（${findings.length}）`}
			>
				{findings.length === 0 ? (
					<p>沒有認定。</p>
				) : (
					<ul className="adm-operation-list">
						{findings.map((finding) => (
							<li key={finding.id}>
								<div>
									{timeText(finding.createTime)}・
									{policyCategoryText(finding.category)}・
									{violationSeverityText(finding.severity)}・
									{findingStatusText(finding.status)}
									{finding.hiddenContent && "・隱藏內容"}
									{finding.revokeNote && `・撤銷說明：${finding.revokeNote}`}
									{finding.appeal && (
										<div style={{ whiteSpace: "pre-wrap" }}>
											{`${requestStateText(finding.appeal)}・${timeText(finding.appeal.submitTime)}・${finding.appeal.reason}`}
											{finding.appeal.decisionReason &&
												`・裁定理由：${finding.appeal.decisionReason}`}
										</div>
									)}
								</div>
								{finding.canDecideAppeal && finding.appeal && (
									<Button
										variant="primary"
										onClick={() =>
											setDialog({
												name: "hideAppeal",
												requestId: finding.appeal?.id ?? "",
											})
										}
									>
										裁定申覆
									</Button>
								)}
								{finding.canRevokeHide && (
									<Button
										variant="outline"
										onClick={() => openReverse(finding.id)}
									>
										撤銷隱藏
									</Button>
								)}
							</li>
						))}
					</ul>
				)}
			</Section>

			<Section
				id="moderation-case-measures"
				icon="policy"
				title={`處分（${measures.length}）`}
			>
				{measures.length === 0 ? (
					<p>沒有處分。</p>
				) : (
					<ul className="adm-operation-list">
						{measures.map((measure) => {
							const state = measureStateBadge(measure.state, measure.kind);
							return (
								<li key={measure.measureId}>
									<div>
										{caseMeasureRelationText(measure.relation)}・
										{measureKindLabel(measure.kind)}・
										<Link href={`/admin/measures/${measure.measureId}`}>
											{measure.measureId}
										</Link>
										{measure.endTime && `・到期 ${timeText(measure.endTime)}`}
									</div>
									<StatusBadge variant={state.variant}>
										{state.label}
									</StatusBadge>
								</li>
							);
						})}
					</ul>
				)}
			</Section>

			<CaseReportsSection
				count={Number(kase.reportCount)}
				loading={reportList.isLoading}
				error={reportList.error}
				onRetry={() => void reportList.refetch()}
				page={currentPage(reportPages)}
				nextPageToken={reportList.data?.nextPageToken ?? ""}
				onPrevious={() => setReportPages(previousPage(reportPages))}
				onNext={() =>
					setReportPages(
						nextPage(reportPages, reportList.data?.nextPageToken ?? ""),
					)
				}
				reports={reports}
				snapshots={snapshots}
				onMark={(reportId) => setDialog({ name: "mark", reportId })}
			/>
			<CaseInquiriesSection
				read={inquiries}
				onReply={(inquiry) => setDialog({ name: "inquiryReply", inquiry })}
				onWithdraw={(inquiry) =>
					setDialog({ name: "inquiryWithdraw", inquiry })
				}
			/>
			<CaseNotesSection caseId={kase.id} />

			{revocable && (
				<Dialog
					title="撤銷隱藏"
					closeLabel="關閉"
					onClose={closeReverse}
					busy={reversing}
					footer={
						<>
							<Button
								variant="outline"
								onClick={closeReverse}
								disabled={reversing}
							>
								取消
							</Button>
							<Button
								variant="primary"
								onClick={submitReverse}
								disabled={reversing}
							>
								{reversing ? "送出中…" : "確認撤銷"}
							</Button>
						</>
					}
				>
					<p className="adm-operation-field-note">
						內容會恢復顯示、這筆認定撤銷；案件的決定不變，撤銷只能做一次。
					</p>
					<label className="form-label" htmlFor="moderation-reverse-reason">
						撤銷原因 <span className="required">*</span>
					</label>
					<textarea
						id="moderation-reverse-reason"
						className="form-textarea"
						rows={3}
						value={reverseReason}
						disabled={reversing}
						onChange={(e) => {
							setReverseReason(e.target.value);
							setReverseError(null);
						}}
					/>
					<p className="adm-operation-field-note">
						最多 {REASON_MAX_LENGTH} 字。
					</p>
					<GovernanceNoticeBanner
						notice={reverseError ? { tone: "error", text: reverseError } : null}
					/>
				</Dialog>
			)}

			{dialog?.name === "decide" && canDecide(kase) && (
				<DecideModerationCaseDialog
					kase={kase}
					recorded={hasViolationRecord(findings, measures)}
					submissions={takedownSubmissions(snapshots)}
					creatableMeasureKinds={creatable}
					onClose={() => setDialog(null)}
					onConfirm={handleDecide}
				/>
			)}
			{dialog?.name === "severity" && (
				<ChangeCaseSeverityDialog
					kase={kase}
					onClose={() => setDialog(null)}
					onConfirm={handleSeverity}
				/>
			)}
			{markReport && (
				<MarkReportDialog
					report={markReport}
					etag={kase.etag}
					onClose={() => setDialog(null)}
					onConfirm={handleMark}
				/>
			)}
			{dialog?.name === "inquiry" && (
				<CreateCaseInquiryDialog
					caseId={kase.id}
					warning={kase.inquiryWarning}
					onClose={() => setDialog(null)}
					onConfirm={handleCreateInquiry}
				/>
			)}
			{dialog?.name === "inquiryReply" && (
				<RecordInquiryReplyDialog
					inquiry={dialog.inquiry}
					onClose={() => setDialog(null)}
					onConfirm={handleInquiryReply}
				/>
			)}
			{dialog?.name === "inquiryWithdraw" && (
				<WithdrawInquiryDialog
					inquiry={dialog.inquiry}
					onClose={() => setDialog(null)}
					onConfirm={handleWithdrawInquiry}
				/>
			)}
			{dialog?.name === "hideAppeal" && (
				<DecideMeasureRequestDialog
					kind="appeal"
					onClose={() => setDialog(null)}
					onConfirm={(form) => handleHideAppeal(dialog.requestId, form)}
				/>
			)}
			{dialog?.name === "buyerMeasure" && kase.buyerId && (
				<CreateBuyerMeasureDialog
					buyerId={kase.buyerId}
					caseId={kase.id}
					creatableKinds={creatable}
					onClose={() => setDialog(null)}
					onConfirm={(request) =>
						created(request, () => BUYER_MEASURE_CREATED_TEXT)
					}
				/>
			)}
			{dialog?.name === "measure" && kase.storeId && (
				<CreateMeasureDialog
					kinds={creatable}
					storeId={kase.storeId}
					caseId={kase.id}
					onClose={() => setDialog(null)}
					onConfirm={(request) =>
						created(request, () => VIOLATION_MEASURE_CREATED_TEXT)
					}
				/>
			)}
			{dialog?.name === "risk" && kase.storeId && (
				<CreateRiskMeasureDialog
					storeId={kase.storeId}
					onClose={() => setDialog(null)}
					onConfirm={(request) => created(request, () => MEASURE_CREATED_TEXT)}
				/>
			)}
			{dialog?.name === "termination" && kase.storeId && (
				<CreateTerminationDialog
					storeId={kase.storeId}
					accountId={store.data?.store?.accountId ?? ""}
					caseId={kase.id}
					options={termination.options}
					onClose={() => setDialog(null)}
					onConfirm={(request) => created(request, terminationCreatedText)}
				/>
			)}
		</div>
	);
}
