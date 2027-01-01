"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	createConnectQueryKey,
	useMutation,
	useQuery,
} from "@connectrpc/connect-query";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { ReviewQueueAdminService } from "@hawkr/api/gen/hawkr/admin/reviewqueue/v1alpha1/review_queue_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { commonSubjectKind } from "@hawkr/ui-text/keys";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { type ReactNode, useState } from "react";
import {
	isSamplesChanged,
	SAMPLES_CHANGED_TEXT,
} from "@/app/admin/governance/lift-correction";
import {
	CONTENT_CHANGED_TEXT,
	isContentChanged,
} from "@/app/admin/governance/violating-images";
import { MeasureActorName } from "@/components/reference/MeasureActor";
import { Button, StatusBadge, useToast } from "@/components/UI";
import { runAction } from "@/lib/connect-action";
import { connectErrorText, ShownError } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { Field, Section } from "../../governance/DetailBits";
import { EvidenceImages } from "../../governance/EvidenceImages";
import SampleCorrectionsSection from "../../governance/SampleCorrectionsSection";
import {
	buildConfirm,
	buildRelease,
	canResolve,
	contentHref,
	MATCH_REVIEW_CONFLICT_TEXT,
	matchReviewStatusBadge,
} from "../match-review";
import ResolveMatchReviewDialog from "./ResolveMatchReviewDialog";
import "@/styles/pages/MerchantCertificationDetail.css";
import "@/styles/pages/DelegatedOperations.css";

export default function MatchReviewDetailPage() {
	const router = useRouter();
	const params = useParams<{ id: string }>();
	const queryClient = useQueryClient();
	const [dialog, setDialog] = useState<"release" | "confirm" | null>(null);
	const { showToast } = useToast();

	const detail = useQuery(ModerationAdminService.method.getMatchReview, {
		id: params.id,
	});
	const review = detail.data?.review;
	const resolve = useMutation(
		ModerationAdminService.method.resolveMatchReview,
		{
			onSuccess: () => {
				const keys = [
					createConnectQueryKey({
						schema: ModerationAdminService.method.getMatchReview,
						cardinality: undefined,
					}),
					createConnectQueryKey({
						schema: ModerationAdminService.method.getMeasure,
						cardinality: undefined,
					}),
					createConnectQueryKey({
						schema: ModerationAdminService.method.listMeasures,
						cardinality: undefined,
					}),
					createConnectQueryKey({
						schema: SellerAdminService.method.getStore,
						cardinality: undefined,
					}),
					createConnectQueryKey({
						schema: ReviewQueueAdminService.method.listReviewQueue,
						cardinality: undefined,
					}),
				];
				for (const queryKey of keys)
					queryClient.invalidateQueries({ queryKey });
				queryClient.invalidateQueries({ queryKey: ["products", "detail"] });
			},
		},
	);

	const reactivateSamples = useMutation(
		ModerationAdminService.method.reactivateSamples,
		{ onSuccess: () => queryClient.invalidateQueries() },
	);

	const back = (
		<button
			type="button"
			className="btn-back"
			aria-label="返回待辦"
			onClick={() => router.push("/admin/queue")}
		>
			<MaterialSymbol name="keyboard_arrow_left" />
		</button>
	);

	if (detail.isLoading) {
		return (
			<div className="certification-detail-page">
				<p role="status">載入待審中...</p>
			</div>
		);
	}
	if (detail.error || !review) {
		return (
			<div className="certification-detail-page">
				<div className="detail-header">
					<div className="header-left">{back}</div>
				</div>
				<div className="adm-operation-error" role="alert">
					<MaterialSymbol name="error" />
					<div>{connectErrorText(detail.error, "待審讀取失敗")}</div>
				</div>
				<Button variant="outline" onClick={() => void detail.refetch()}>
					重試
				</Button>
			</div>
		);
	}

	const run = async (call: () => Promise<unknown>, fallback: string) => {
		let stillResolvable = true;
		let contentChanged = false;
		let samplesChanged = false;
		const attempt = () =>
			call().catch((caught) => {
				contentChanged = isContentChanged(caught);
				samplesChanged = isSamplesChanged(caught);
				throw caught;
			});
		const result = await runAction(attempt, {
			reload: async () => {
				const reloaded = await detail.refetch({ throwOnError: true });
				const latest = reloaded.data?.review;
				stillResolvable = latest !== undefined && canResolve(latest);
			},
			fallback,
			conflictText: () => {
				if (samplesChanged) return SAMPLES_CHANGED_TEXT;
				return contentChanged
					? CONTENT_CHANGED_TEXT
					: MATCH_REVIEW_CONFLICT_TEXT;
			},
		});
		if (!result.ok) {
			if (result.kind === "conflict" && !stillResolvable) {
				setDialog(null);
				showToast(result.text, "warning");
				return;
			}
			if (contentChanged && result.kind !== "conflict") {
				await detail.refetch();
				throw new ShownError(CONTENT_CHANGED_TEXT);
			}
			throw new ShownError(result.text);
		}
		setDialog(null);
		showToast("已送出判定", "success");
	};

	const status = matchReviewStatusBadge(review.status);
	const href = contentHref(review);
	const time = (value: typeof review.openTime) =>
		value ? formatDateTimeShort(timestampDate(value)) : "-";
	const measureLink = (id: string) =>
		id ? <Link href={`/admin/measures/${id}`}>{id}</Link> : "-";
	const rows: [string, ReactNode][] = [
		["內容種類", staffTextOrUnknown(commonSubjectKind(review.contentKind))],
		[
			"內容",
			href ? <Link href={href}>{review.contentId}</Link> : review.contentId,
		],
		["原措施", measureLink(review.sourceMeasureId)],
		["比對到的措施", measureLink(review.entryMeasureId)],
		["本內容的下架措施", measureLink(review.measureId)],
		["圖片差異（PDQ 距離）", String(review.pdqDistance)],
		["標題相似度", review.titleJaccard.toFixed(2)],
		["開啟時間", time(review.openTime)],
		["審查期限", time(review.dueTime)],
		["結案時間", time(review.closeTime)],
		[
			"結案者",
			<MeasureActorName key="by" actor={review.closedBy} context="table" />,
		],
	];

	return (
		<div className="certification-detail-page">
			<div className="detail-header">
				<div className="header-left">
					{back}
					<div className="header-info">
						<div className="header-title-row">
							<h1 className="merchant-name">疑似重刊待審</h1>
							<StatusBadge variant={status.variant}>{status.label}</StatusBadge>
						</div>
						<div className="header-meta">
							<span>{review.storeName || "-"}</span>
							<span className="meta-separator">·</span>
							<Link href={`/admin/merchants/${review.storeId}`}>查看店家</Link>
						</div>
					</div>
				</div>
			</div>

			{canResolve(review) && (
				<div
					className="header-actions"
					style={{ display: "flex", flexWrap: "wrap", gap: 16 }}
				>
					<Button variant="primary" onClick={() => setDialog("release")}>
						放行
					</Button>
					<Button variant="danger" onClick={() => setDialog("confirm")}>
						確認重刊
					</Button>
				</div>
			)}

			<Section id="match-review-title" icon="content_copy" title="比對結果">
				<div className="info-grid">
					{rows.map(([label, value]) => (
						<Field key={label} label={label}>
							{value}
						</Field>
					))}
				</div>
			</Section>

			<Section id="match-review-snapshots" icon="description" title="快照圖片">
				<div className="info-grid">
					{(
						[
							["這件內容", review.contentSnapshot],
							["命中樣本所在的內容", review.entrySnapshot],
						] as const
					).map(([label, snapshot]) => (
						<Field key={label} label={label}>
							{snapshot ? (
								<EvidenceImages images={snapshot.images} />
							) : (
								"快照已清除"
							)}
						</Field>
					))}
				</div>
			</Section>

			<SampleCorrectionsSection
				corrections={detail.data?.sampleCorrections ?? []}
				onReactivate={(correctionId) =>
					reactivateSamples.mutateAsync({ correctionId })
				}
			/>

			{dialog && (
				<ResolveMatchReviewDialog
					mode={dialog}
					review={review}
					onClose={() => setDialog(null)}
					onRelease={(note, correction) =>
						run(
							() => resolve.mutateAsync(buildRelease(review, note, correction)),
							"放行失敗，待審沒有變動；請確認網路狀態後再試一次。",
						)
					}
					onConfirm={(form) =>
						run(
							() => resolve.mutateAsync(buildConfirm(review, form)),
							"確認失敗，待審沒有變動；請確認網路狀態後再試一次。",
						)
					}
				/>
			)}
		</div>
	);
}
