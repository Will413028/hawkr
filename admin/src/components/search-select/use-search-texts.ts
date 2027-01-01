"use client";

import { useState } from "react";

const PENDING_TEXT = "請先從搜尋結果選擇，或清空搜尋文字";

type Field = string | { key: string; id: string };

export function useSearchTexts() {
	const [texts, setTexts] = useState<Record<string, string>>({});
	const [blocked, setBlocked] = useState("");
	return {
		bind: (key: string, id = key) => ({
			id,
			text: texts[key] ?? "",
			error: blocked === key && texts[key]?.trim() ? PENDING_TEXT : "",
			onTextChange: (text: string) => {
				setTexts((current) => ({ ...current, [key]: text }));
				setBlocked("");
			},
		}),
		block: (...fields: Field[]) => {
			for (const field of fields) {
				const { key, id } =
					typeof field === "string" ? { key: field, id: field } : field;
				if (!texts[key]?.trim()) continue;
				const input = document.getElementById(id);
				if (!input) continue;
				setBlocked(key);
				input.focus();
				return true;
			}
			return false;
		},
		reset: () => {
			setTexts({});
			setBlocked("");
		},
	};
}

export type SearchTexts = ReturnType<typeof useSearchTexts>;
