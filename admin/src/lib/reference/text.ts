import type { ReferenceKind, ReferenceRecord } from "./loaders";

export type ReferenceState =
	| { status: "loading" }
	| { status: "error"; retry: () => void }
	| { status: "missing" }
	| { status: "deleted"; record: ReferenceRecord }
	| { status: "found"; record: ReferenceRecord };

export const REFERENCE_KIND_TEXT: Record<ReferenceKind, string> = {
	store: "店家",
	admin: "管理員",
	account: "帳號",
	buyer: "買家",
};

const UNNAMED_TEXT: Record<ReferenceKind, string> = {
	store: "未命名店家",
	admin: "沒有 Email 的管理員",
	account: "沒有名稱的帳號",
	buyer: "沒有名稱的買家",
};

export function referenceText(
	kind: ReferenceKind,
	state: ReferenceState,
): string {
	switch (state.status) {
		case "loading":
			return `${REFERENCE_KIND_TEXT[kind]}名稱載入中…`;
		case "error":
			return `${REFERENCE_KIND_TEXT[kind]}名稱讀取失敗`;
		case "missing":
			return `查不到${REFERENCE_KIND_TEXT[kind]}`;
		case "deleted":
			return `已刪除的${REFERENCE_KIND_TEXT[kind]}`;
		default:
			return state.record.name || UNNAMED_TEXT[kind];
	}
}
