"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { Prospect } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/prospect_pb";
import { type CSSProperties, type ReactNode, useState } from "react";
import { formatDateTimeShort } from "@/lib/format";
import {
	contactKindText,
	outreachStatusText,
	prospectStatusText,
	vendorTypeText,
} from "@/lib/seller-prospects";

const UNFILLED = "未填寫";

function timeText(time: Prospect["createTime"]): string {
	return time ? formatDateTimeShort(timestampDate(time)) : "-";
}

function contactsCell(prospect: Prospect): ReactNode {
	if (prospect.contacts.length === 0) return UNFILLED;
	return prospect.contacts.map((c) => (
		<div key={`${c.kind}:${c.value}`}>
			{`${contactKindText(c.kind)}：${c.value}${c.primary ? "（主要）" : ""}`}
		</div>
	));
}

function imagesText(prospect: Prospect): string {
	return `logo ${prospect.logoImage ? "有" : "沒有"}、封面${prospect.coverImage ? "有" : "沒有"}`;
}

interface FieldRow {
	key: string;
	label: string;
	render: (p: Prospect) => ReactNode;

	truncatable?: boolean;
}

const FIELD_ROWS: FieldRow[] = [
	{
		key: "displayName",
		label: "業者名稱",
		render: (p) => p.displayName || "（未命名）",
	},
	{ key: "taxId", label: "統一編號", render: (p) => p.taxId || UNFILLED },
	{ key: "contacts", label: "聯絡方式", render: contactsCell },
	{ key: "category", label: "分類", render: (p) => p.category || UNFILLED },
	{ key: "region", label: "地區", render: (p) => p.region || UNFILLED },
	{
		key: "productSummary",
		label: "商品摘要",
		render: (p) => p.productSummary || UNFILLED,
		truncatable: true,
	},
	{
		key: "positioning",
		label: "市場定位",
		render: (p) => p.positioning || UNFILLED,
		truncatable: true,
	},
	{
		key: "researchSummary",
		label: "調研備註",
		render: (p) => p.researchSummary || UNFILLED,
		truncatable: true,
	},
	{
		key: "priorityLetter",
		label: "業務優先順位（字母）",
		render: (p) => p.priorityLetter || UNFILLED,
	},
	{
		key: "priorityStars",
		label: "業務優先星等",
		render: (p) => (p.priorityStars ? String(p.priorityStars) : UNFILLED),
	},
	{
		key: "vendorType",
		label: "業者型態",
		render: (p) => vendorTypeText(p.vendorType),
	},
	{ key: "images", label: "logo／封面", render: imagesText },
	{
		key: "status",
		label: "狀態",
		render: (p) => prospectStatusText(p.status),
	},
	{
		key: "outreachStatus",
		label: "招商狀態",
		render: (p) => outreachStatusText(p.outreachStatus),
	},
	{
		key: "createdAt",
		label: "建立時間",
		render: (p) => timeText(p.createTime),
	},
	{
		key: "updatedAt",
		label: "更新時間",
		render: (p) => timeText(p.updateTime),
	},
];

const CLAMP_STYLE: CSSProperties = {
	display: "-webkit-box",
	WebkitLineClamp: 3,
	WebkitBoxOrient: "vertical",
	overflow: "hidden",
	textOverflow: "ellipsis",
};

export function ProspectCompareTable({
	left,
	right,
}: {
	left: Prospect;
	right: Prospect;
}) {
	const [expandedRows, setExpandedRows] = useState<ReadonlySet<string>>(
		new Set(),
	);

	const toggleExpand = (key: string) => {
		setExpandedRows((prev) => {
			const next = new Set(prev);
			if (next.has(key)) next.delete(key);
			else next.add(key);
			return next;
		});
	};

	return (
		<div className="table-container" style={{ overflowX: "auto" }}>
			<table className="data-table">
				<thead>
					<tr>
						<th>欄位</th>
						<th>{left.displayName || "（未命名）"}</th>
						<th>{right.displayName || "（未命名）"}</th>
					</tr>
				</thead>
				<tbody>
					{FIELD_ROWS.map((row) => {
						const expanded = expandedRows.has(row.key);
						const clipped = row.truncatable && !expanded;
						return (
							<tr key={row.key}>
								<td>
									{row.label}
									{row.truncatable ? (
										<button
											type="button"
											className="btn-reset"
											onClick={() => toggleExpand(row.key)}
											style={{
												display: "block",
												marginTop: 4,
												fontSize: 12,
												color: "var(--hk-primary-strong)",
												textDecoration: "underline",
											}}
										>
											{expanded ? "收合" : "展開全文"}
										</button>
									) : null}
								</td>
								<td>
									<div style={clipped ? CLAMP_STYLE : undefined}>
										{row.render(left)}
									</div>
								</td>
								<td>
									<div style={clipped ? CLAMP_STYLE : undefined}>
										{row.render(right)}
									</div>
								</td>
							</tr>
						);
					})}
				</tbody>
			</table>
		</div>
	);
}
