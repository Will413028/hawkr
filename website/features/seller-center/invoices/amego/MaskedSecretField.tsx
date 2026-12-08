"use client";

import * as React from "react";
import Button from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";

export function MaskedSecretField({
	last4,
	updatedAtText,
	editing,
	onStartEdit,
	onCancelEdit,
	value,
	onChange,
	disabled,
	errorMessage,
	label,
	description,
	inputId,
}: {
	last4: string;
	updatedAtText: string;

	editing: boolean;
	onStartEdit: () => void;
	onCancelEdit: () => void;
	value: string;
	onChange: (v: string) => void;
	disabled?: boolean;
	errorMessage?: string;
	label: string;
	description: string;
	inputId: string;
}) {
	if (editing) {
		return (
			<div className="flex flex-col gap-2">
				<Input
					id={inputId}
					type="password"
					autoComplete="off"
					spellCheck={false}
					maxLength={128}
					label={label}
					description={description}
					value={value}
					isInvalid={Boolean(errorMessage)}
					errorMessage={errorMessage}
					disabled={disabled}
					onChange={(e) => onChange(e.target.value)}
				/>
				{last4 ? (
					<div>
						<Button variant="light" size="sm" onClick={onCancelEdit}>
							取消更新，沿用原本的 AppKey
						</Button>
					</div>
				) : null}
			</div>
		);
	}

	return (
		<div className="flex items-center gap-3">
			<div className="flex-1 min-w-0 flex flex-col gap-[2px]">
				<span className="text-[0.625rem] font-extrabold text-hk-accent tracking-[0.05em]">
					{label}
				</span>

				<span className="text-xs font-extrabold text-foreground font-mono">
					{last4 ? `已設定 ••••••••${last4}` : "尚未設定"}
				</span>
				{updatedAtText ? (
					<span className="text-[0.625rem] text-foreground/60">
						更新於 {updatedAtText}
					</span>
				) : null}
			</div>
			<Button
				variant="bordered"
				size="sm"
				onClick={onStartEdit}
				disabled={disabled}
			>
				更新 AppKey
			</Button>
		</div>
	);
}
