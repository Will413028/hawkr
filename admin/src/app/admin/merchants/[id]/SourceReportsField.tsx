"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useInfiniteQuery } from "@connectrpc/connect-query";
import { SellerGovernanceAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { useMemo } from "react";
import { Button } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import { policyCategoryText } from "@/lib/policy-category";
import { SOURCE_REPORTS_MAX } from "./violation-measure";

interface SourceReportsFieldProps {
	storeId: string;
	selected: readonly string[];
	disabled: boolean;
	onChange: (ids: string[]) => void;
}

const NOTE_ID = "source-reports-note";

export default function SourceReportsField({
	storeId,
	selected,
	disabled,
	onChange,
}: SourceReportsFieldProps) {
	const query = useInfiniteQuery(
		SellerGovernanceAdminService.method.listReports,
		{ storeId, pageSize: 100, pageToken: "" },
		{
			pageParamKey: "pageToken",
			getNextPageParam: (res) => res.nextPageToken || undefined,
		},
	);
	const reports = useMemo(
		() =>
			(query.data?.pages.flatMap((page) => page.reports) ?? []).filter(
				(report) => report.canCiteAsSource,
			),
		[query.data],
	);

	const toggle = (id: string, checked: boolean) => {
		onChange(
			checked
				? [...selected, id]
				: selected.filter((current) => current !== id),
		);
	};

	return (
		<fieldset
			style={{ marginTop: 16, border: 0, padding: 0 }}
			aria-describedby={NOTE_ID}
		>
			<legend className="form-label">來源通報</legend>
			{query.isLoading ? (
				<p className="adm-operation-field-note">載入通報中...</p>
			) : query.isError ? (
				<div>
					<p className="adm-operation-error" role="alert">
						{connectErrorText(query.error, "通報讀取失敗")}
					</p>
					<Button variant="outline" onClick={() => void query.refetch()}>
						重試
					</Button>
				</div>
			) : (
				<>
					{reports.length === 0 && !query.hasNextPage && (
						<p className="adm-operation-field-note">
							這家店沒有可以當來源的通報。
						</p>
					)}
					{reports.map((report) => (
						<label
							key={report.id}
							style={{
								display: "flex",
								gap: 8,
								alignItems: "center",
								minHeight: 44,
							}}
						>
							<input
								type="checkbox"
								checked={selected.includes(report.id)}
								disabled={disabled}
								onChange={(e) => toggle(report.id, e.target.checked)}
							/>
							<span>
								通報 {report.id}・{policyCategoryText(report.category)}
								{report.createTime
									? `・建立 ${formatDateTimeShort(timestampDate(report.createTime))}`
									: ""}
							</span>
						</label>
					))}
					{query.hasNextPage && (
						<Button
							variant="outline"
							onClick={() => void query.fetchNextPage()}
							disabled={query.isFetchingNextPage}
						>
							{query.isFetchingNextPage ? "載入中…" : "載入更多"}
						</Button>
					)}
				</>
			)}
			<p className="adm-operation-field-note" id={NOTE_ID}>
				{`選填；最多 ${SOURCE_REPORTS_MAX} 筆，只列這家店可以當來源的通報（結果不是未違規、內容不足或濫報）。`}
			</p>
		</fieldset>
	);
}
