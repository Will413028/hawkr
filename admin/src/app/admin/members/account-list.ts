import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import { formatIsoDate } from "@/lib/format";

export function formatCreateDate(ts: Timestamp | undefined): string {
	return ts ? formatIsoDate(timestampDate(ts)) : "-";
}
