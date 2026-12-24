import * as React from "react";

export function Dropdown({
	label,
	value,
	items,
	onChange,
	disabled,
}: {
	label: string;
	value?: string;
	items: readonly { value: string; label: string }[];
	onChange: (value: string) => void;
	disabled?: boolean;
}) {
	return React.createElement(
		"select",
		{
			"aria-label": label,
			value: value ?? "",
			disabled,
			onChange: (event: React.ChangeEvent<HTMLSelectElement>) =>
				onChange(event.target.value),
		},
		[
			React.createElement("option", { key: "", value: "" }),
			...items.map((item) =>
				React.createElement(
					"option",
					{ key: item.value, value: item.value },
					item.label,
				),
			),
		],
	);
}

export function Input({
	label,
	errorMessage,
	isRequired,
	floatingLabel: _floatingLabel,
	variant: _variant,
	size: _size,
	isInvalid: _isInvalid,
	...rest
}: React.InputHTMLAttributes<HTMLInputElement> & {
	label: string;
	errorMessage?: string;
	isRequired?: boolean;
	floatingLabel?: boolean;
	variant?: string;
	size?: unknown;
	isInvalid?: boolean;
}) {
	return React.createElement(
		React.Fragment,
		null,
		React.createElement("input", {
			...rest,
			"aria-label": label,
			required: isRequired ?? false,
		}),
		errorMessage ? React.createElement("p", null, errorMessage) : null,
	);
}
