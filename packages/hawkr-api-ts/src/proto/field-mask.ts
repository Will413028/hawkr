import type { DescMessage } from "@bufbuild/protobuf";
import type { FieldMask } from "@bufbuild/protobuf/wkt";

export function fieldMask(
	resource: DescMessage,
	paths: Iterable<string>,
): Pick<FieldMask, "paths"> {
	const checked: string[] = [];
	for (const path of paths) {
		check(resource, path);
		checked.push(path);
	}
	return { paths: checked };
}

function check(root: DescMessage, path: string): void {
	let message = root;
	const segments = path.split(".");
	for (const [i, segment] of segments.entries()) {
		const field = message.fields.find((f) => f.name === segment);
		if (!field) {
			throw new Error(
				`update_mask 路徑 ${path}：欄位 ${segment} 不存在於 ${root.typeName}`,
			);
		}
		if (i === segments.length - 1) return;
		if (field.fieldKind !== "message") {
			throw new Error(`update_mask 路徑 ${path}：${segment} 不是訊息欄位`);
		}
		if (!field.oneof) {
			throw new Error(
				`update_mask 路徑 ${path}：${segment} 不是 oneof 的子訊息，路徑只能停在它`,
			);
		}
		message = field.message;
	}
}
