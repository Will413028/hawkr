export type PageTokens = readonly string[];

export function firstPage(): PageTokens {
	return [""];
}

export function currentPage(tokens: PageTokens): number {
	return tokens.length;
}

export function currentToken(tokens: PageTokens): string {
	return tokens[tokens.length - 1] ?? "";
}

export function nextPage(
	tokens: PageTokens,
	nextPageToken: string,
): PageTokens {
	return nextPageToken ? [...tokens, nextPageToken] : tokens;
}

export function previousPage(tokens: PageTokens): PageTokens {
	return tokens.length > 1 ? tokens.slice(0, -1) : tokens;
}

export function pageCount(totalSize: number, pageSize: number): number {
	return Math.ceil(totalSize / pageSize);
}

export const EMPTY_PAGE_TEXT = "這一頁沒有資料，請回上一頁。";
