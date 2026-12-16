"use client";

export interface FieldProps {
	id: string;
	label: string;
	required?: boolean;
	value: string;
	onChange: (value: string) => void;
	disabled: boolean;
	type?: string;
	as?: "input" | "textarea" | "select";
	options?: ReadonlyArray<{
		value: string;
		label: string;
		disabled?: boolean;
	}>;
	hint?: string;
	invalid?: boolean;

	numeric?: boolean;
}

export type FieldSpec<F> = Omit<
	FieldProps,
	"value" | "onChange" | "disabled"
> & {
	field: keyof F;
};

export function fs<F>(
	id: string,
	field: keyof F,
	label: string,
	extra: Partial<FieldSpec<F>> = {},
): FieldSpec<F> {
	return { ...extra, id, field, label };
}

export function Field({
	id,
	label,
	required,
	value,
	onChange,
	disabled,
	type = "text",
	as = "input",
	options,
	hint,
	invalid,
	numeric,
}: FieldProps) {
	const hintId = hint ? `${id}-hint` : undefined;
	return (
		<div className="form-group">
			<label className="form-label" htmlFor={id}>
				{label}{" "}
				{required ? <span style={{ color: "var(--danger)" }}>*</span> : null}
			</label>
			{as === "textarea" ? (
				<textarea
					id={id}
					className="form-control"
					rows={3}
					value={value}
					onChange={(e) => onChange(e.target.value)}
					disabled={disabled}
				/>
			) : as === "select" ? (
				<select
					id={id}
					className="form-control"
					value={value}
					onChange={(e) => onChange(e.target.value)}
					disabled={disabled}
				>
					{options?.map((o) => (
						<option key={o.value} value={o.value} disabled={o.disabled}>
							{o.label}
						</option>
					))}
				</select>
			) : (
				<input
					id={id}
					type={type}
					className="form-control"
					required={required}
					value={value}
					inputMode={numeric ? "numeric" : undefined}
					onChange={(e) =>
						onChange(
							numeric ? e.target.value.replace(/\D/gu, "") : e.target.value,
						)
					}
					disabled={disabled}
					aria-invalid={invalid || undefined}
					aria-describedby={hintId}
				/>
			)}
			{hint ? (
				<p
					id={hintId}
					style={{
						fontSize: 12,
						marginTop: 4,
						color: invalid ? "var(--danger)" : "var(--gray-500)",
					}}
				>
					{hint}
				</p>
			) : null}
		</div>
	);
}
