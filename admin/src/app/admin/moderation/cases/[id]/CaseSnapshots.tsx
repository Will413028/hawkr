"use client";

import type { ReportedContentSnapshot } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { Field, Section } from "@/app/admin/governance/DetailBits";
import { EvidenceImages } from "@/app/admin/governance/EvidenceImages";
import { snapshotView } from "../../case-snapshot";

function Snapshot({
	snapshot,
	index,
}: {
	snapshot: ReportedContentSnapshot;
	index: number;
}) {
	const view = snapshotView(snapshot);
	if (!view) return <p>內容種類無法辨識。</p>;
	return (
		<>
			<p className="adm-operation-field-note">
				快照 {index + 1}・{view.title}・檢舉當下的版本
			</p>
			<div className="info-grid">
				{view.fields.map((field) => (
					<Field key={field.label} label={field.label}>
						{field.parts ? (
							field.parts.map((part, at) =>
								typeof part === "string" ? (
									<div key={at} style={{ whiteSpace: "pre-wrap" }}>
										{part}
									</div>
								) : (
									<EvidenceImages key={at} images={part} />
								),
							)
						) : (
							<span style={{ whiteSpace: "pre-wrap" }}>{field.value}</span>
						)}
					</Field>
				))}
			</div>
			{view.context.length > 0 && (
				<>
					<p className="adm-operation-field-note">前後文</p>
					<ul className="adm-operation-list">
						{view.context.map((line) => (
							<li
								key={line.seq}
								data-tombstone={line.tombstone}
								data-reported={line.reported}
							>
								#{line.seq}・{line.time}・{line.reported && "被檢舉・"}
								{line.text}
								{line.images.length > 0 && (
									<EvidenceImages images={line.images} />
								)}
							</li>
						))}
					</ul>
				</>
			)}
		</>
	);
}

export function CaseSnapshotsSection({
	snapshots,
}: {
	snapshots: readonly ReportedContentSnapshot[];
}) {
	return (
		<Section
			id="moderation-case-snapshot"
			icon="description"
			title="被檢舉內容"
		>
			{snapshots.length === 0 ? (
				<p>沒有內容快照（結案滿保留期後已清除）。</p>
			) : (
				snapshots.map((snapshot, index) => (
					<Snapshot key={snapshot.id} snapshot={snapshot} index={index} />
				))
			)}
		</Section>
	);
}
