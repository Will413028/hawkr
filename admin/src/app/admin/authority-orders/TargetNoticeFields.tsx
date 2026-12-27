"use client";

import { AuthorityTargetNoticeKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/authority_order_pb";
import type { NoticeForm } from "./authority-actions";
import {
	authorityNoticeKindText,
	MEASURE_NOTICE_CONDITION_TEXT,
} from "./authority-text";

interface TargetNoticeFieldsProps {
	idPrefix: string;

	kinds: readonly AuthorityTargetNoticeKind[];
	value: NoticeForm;
	disabled: boolean;
	onChange: (patch: Partial<NoticeForm>) => void;
}

export default function TargetNoticeFields({
	idPrefix,
	kinds,
	value,
	disabled,
	onChange,
}: TargetNoticeFieldsProps) {
	return (
		<>
			<label className="form-label" htmlFor={`${idPrefix}-kind`}>
				告知被指名者 <span className="required">*</span>
			</label>
			<select
				id={`${idPrefix}-kind`}
				className="form-select"
				value={value.kind}
				disabled={disabled}
				onChange={(e) =>
					onChange({
						kind: Number(e.target.value) as AuthorityTargetNoticeKind,
					})
				}
			>
				<option value={AuthorityTargetNoticeKind.UNSPECIFIED}>請選擇</option>
				{kinds.map((kind) => (
					<option key={kind} value={kind}>
						{authorityNoticeKindText(kind)}
					</option>
				))}
			</select>
			{value.kind === AuthorityTargetNoticeKind.NOTIFIED && (
				<>
					<label
						className="form-label"
						htmlFor={`${idPrefix}-time`}
						style={{ marginTop: 12 }}
					>
						時間
					</label>
					<input
						id={`${idPrefix}-time`}
						type="datetime-local"
						className="form-control"
						value={value.notifyTime}
						disabled={disabled}
						onChange={(e) => onChange({ notifyTime: e.target.value })}
					/>
					<label
						className="form-label"
						htmlFor={`${idPrefix}-note`}
						style={{ marginTop: 12 }}
					>
						方式
					</label>
					<input
						id={`${idPrefix}-note`}
						type="text"
						className="form-control"
						value={value.note}
						disabled={disabled}
						onChange={(e) => onChange({ note: e.target.value })}
					/>
				</>
			)}
			{value.kind === AuthorityTargetNoticeKind.WITHHELD && (
				<>
					<label
						className="form-label"
						htmlFor={`${idPrefix}-recheck`}
						style={{ marginTop: 12 }}
					>
						向機關確認的日期
					</label>
					<input
						id={`${idPrefix}-recheck`}
						type="date"
						className="form-control"
						value={value.recheckDate}
						disabled={disabled}
						onChange={(e) => onChange({ recheckDate: e.target.value })}
					/>
				</>
			)}
			{value.kind === AuthorityTargetNoticeKind.MEASURE_IS_NOTICE && (
				<p className="adm-operation-field-note">
					{MEASURE_NOTICE_CONDITION_TEXT}
				</p>
			)}
		</>
	);
}
