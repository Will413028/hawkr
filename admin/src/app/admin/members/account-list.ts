import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import { formatIsoDate } from "@/lib/format";

export function formatCreateDate(ts: Timestamp | undefined): string {
	return ts ? formatIsoDate(timestampDate(ts)) : "-";
}

export function accountSearch(keyword: string): {
	query: string;
	email: string;
} {
	const text = keyword.trim();
	return text.includes("@")
		? { query: "", email: text }
		: { query: text, email: "" };
}
