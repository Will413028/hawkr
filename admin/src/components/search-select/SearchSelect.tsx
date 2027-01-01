"use client";

import { type KeyboardEvent, useRef, useState } from "react";
import { Button, CopyIconButton } from "@/components/UI";
import type { Choice, SearchSource } from "./types";
import "./SearchSelect.css";

export interface SearchSelectProps {
	id: string;
	label: string;
	source: SearchSource;
	value: readonly Choice[];
	onChange: (value: Choice[]) => void;
	text: string;
	onTextChange: (text: string) => void;
	error?: string;
	multiple?: boolean;
	disabled?: boolean;
}

export default function SearchSelect({
	id,
	label,
	source,
	value,
	onChange,
	text,
	onTextChange,
	error = "",
	multiple = false,
	disabled = false,
}: SearchSelectProps) {
	const inputRef = useRef<HTMLInputElement>(null);
	const listRef = useRef<HTMLUListElement>(null);
	const [keyword, setKeyword] = useState<string | null>(null);
	const open = keyword !== null && keyword === text.trim();
	const results = source.useResults(keyword);
	const details = source.useDetails(
		value.filter((item) => item.name === undefined).map((item) => item.id),
	);

	const search = () => {
		const next = text.trim();
		if (next === "" && !source.searchOnEmpty) return;
		if (next === keyword && results.error) results.retry();
		setKeyword(next);
	};
	const close = () => setKeyword(null);
	const choose = (choice: Choice) => {
		if (!multiple) onChange([choice]);
		else if (!value.some((item) => item.id === choice.id))
			onChange([...value, choice]);
		onTextChange("");
		close();
		inputRef.current?.focus();
	};
	const options = () => [
		...(listRef.current?.querySelectorAll<HTMLButtonElement>(
			".search-select__option:not(:disabled)",
		) ?? []),
	];
	const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
		if (event.nativeEvent.isComposing) return;
		if (event.key === "Escape" && open) {
			event.preventDefault();
			event.stopPropagation();
			close();
			inputRef.current?.focus();
			return;
		}
		if (event.key === "Enter" && event.target === inputRef.current) {
			event.preventDefault();
			search();
			return;
		}
		if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
		const buttons = options();
		if (buttons.length === 0) return;
		event.preventDefault();
		const at = buttons.indexOf(event.target as HTMLButtonElement);
		const step = event.key === "ArrowDown" ? 1 : -1;
		const next = at === -1 ? 0 : at + step;
		if (next < 0) inputRef.current?.focus();
		else buttons[Math.min(next, buttons.length - 1)].focus();
	};

	return (
		// biome-ignore lint/a11y/noStaticElementInteractions: keyboard handling for the input and option buttons inside
		<div className="search-select" onKeyDown={onKeyDown}>
			<label className="search-select__label" htmlFor={id}>
				{label}
			</label>
			<div className="search-select__bar">
				<input
					id={id}
					ref={inputRef}
					type="search"
					className="search-select__input"
					value={text}
					placeholder={source.placeholder}
					autoComplete="off"
					disabled={disabled}
					aria-invalid={error ? true : undefined}
					aria-describedby={error ? `${id}-error` : undefined}
					onChange={(event) => {
						onTextChange(event.target.value);
						close();
					}}
				/>
				<Button
					variant="outline"
					size="sm"
					disabled={disabled || (!source.searchOnEmpty && !text.trim())}
					onClick={search}
				>
					搜尋
				</Button>
			</div>
			{error && (
				<p className="search-select__error" id={`${id}-error`} role="alert">
					{error}
				</p>
			)}
			{value.length > 0 && (
				<ul className="search-select__selected" id={`${id}-selected`}>
					{value.map((item) => {
						const shown = { ...details.get(item.id), ...item };
						return (
							<li key={item.id}>
								<div className="search-select__text">
									{shown.name && <strong>{shown.name}</strong>}
									{shown.detail && <span>{shown.detail}</span>}
									<CopyIconButton
										value={item.id}
										label={shown.name ? `「${shown.name}」的 ID` : " ID"}
									/>
								</div>
								{shown.retry && (
									<Button variant="outline" size="sm" onClick={shown.retry}>
										重試
									</Button>
								)}
								<Button
									variant="ghost"
									size="sm"
									disabled={disabled}
									onClick={() =>
										onChange(value.filter((other) => other.id !== item.id))
									}
								>
									清除
								</Button>
							</li>
						);
					})}
				</ul>
			)}
			{open && (
				<div className="search-select__results" id={`${id}-results`}>
					{results.loading ? (
						<p role="status">搜尋中…</p>
					) : results.error ? (
						<div role="alert">
							{results.error}
							<Button variant="outline" size="sm" onClick={results.retry}>
								重試
							</Button>
						</div>
					) : results.choices.length === 0 ? (
						<p role="status">查無結果</p>
					) : (
						<>
							<ul ref={listRef} aria-label={`${label}的搜尋結果`}>
								{results.choices.map((choice) => (
									<li
										key={`${choice.unavailable ? "unavailable" : "choice"}:${choice.id}`}
									>
										<button
											type="button"
											className="search-select__option"
											data-choice-id={choice.id}
											disabled={disabled || Boolean(choice.unavailable)}
											onClick={() => choose(choice)}
										>
											<strong>{choice.name}</strong>
											<span>{choice.detail}</span>
											{choice.match && <span>{choice.match}</span>}
											{choice.unavailable && <span>{choice.unavailable}</span>}
										</button>
										<CopyIconButton
											value={choice.id}
											label={`「${choice.name}」的 ID`}
										/>
									</li>
								))}
							</ul>
							{results.moreHint && (
								<p role="status">
									只列出前 {results.choices.length} 筆，{results.moreHint}。
								</p>
							)}
						</>
					)}
				</div>
			)}
		</div>
	);
}
