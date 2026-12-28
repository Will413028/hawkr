"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useInfiniteQuery } from "@connectrpc/connect-query";
import { ViolationStatus } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { skipToken } from "@tanstack/react-query";
import { useMemo } from "react";
import { Button } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";

export type CitedFindingsAccount =
	| { status: "ready"; accountId: string }
	| { status: "loading" }
	| { status: "failed"; error: unknown; retry: () => void };

interface CitedFindingsFieldProps {
	account: CitedFindingsAccount;
	selected: readonly string[];
	disabled: boolean;

	required: boolean;

	emptyText: string;

	noteText: string;
	onChange: (ids: string[]) => void;
}

const NOTE_ID = "cited-findings-note";
const READ_FAILED_TEXT = "認定讀取失敗";

export default function CitedFindingsField({
	account,
	selected,
	disabled,
	required,
	emptyText,
	noteText,
	onChange,
}: CitedFindingsFieldProps) {
	const accountId = account.status === "ready" ? account.accountId : undefined;
	const query = useInfiniteQuery(
		ModerationAdminService.method.listViolations,
		accountId === undefined
			? skipToken
			: {
					accountId,
					status: ViolationStatus.ENFORCED,
					pageSize: 100,
					pageToken: "",
				},
		{
			pageParamKey: "pageToken",
			getNextPageParam: (res) => res.nextPageToken || undefined,
		},
	);
	const findings = useMemo(
		() => query.data?.pages.flatMap((page) => page.violations) ?? [],
		[query.data],
	);

	const loading =
		account.status === "loading" ||
		(accountId !== undefined && query.isLoading);
	const failure =
		account.status === "failed"
			? { error: account.error, retry: account.retry }
			: accountId !== undefined && query.isError
				? { error: query.error, retry: () => void query.refetch() }
				: undefined;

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
			<legend className="form-label">
				依據的認定 {required && <span className="required">*</span>}
			</legend>
			{loading ? (
				<p className="adm-operation-field-note">載入認定中...</p>
			) : failure ? (
				<div>
					<p className="adm-operation-error" role="alert">
						{failure.error === undefined
							? READ_FAILED_TEXT
							: connectErrorText(failure.error, READ_FAILED_TEXT)}
					</p>
					<Button variant="outline" onClick={failure.retry}>
						重試
					</Button>
				</div>
			) : findings.length === 0 ? (
				<p className="adm-operation-field-note">{emptyText}</p>
			) : (
				<>
					{findings.map((finding) => (
						<label
							key={finding.id}
							style={{
								display: "flex",
								gap: 8,
								alignItems: "center",
								minHeight: 44,
							}}
						>
							<input
								type="checkbox"
								checked={selected.includes(finding.id)}
								disabled={disabled}
								onChange={(e) => toggle(finding.id, e.target.checked)}
							/>
							<span>
								認定 {finding.id}
								{finding.createTime
									? `・建立 ${formatDateTimeShort(timestampDate(finding.createTime))}`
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
				{noteText}
			</p>
		</fieldset>
	);
}
