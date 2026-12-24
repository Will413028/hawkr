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
				`update_mask path ${path}: field ${segment} does not exist in ${root.typeName}`,
			);
		}
		if (i === segments.length - 1) return;
		if (field.fieldKind !== "message") {
			throw new Error(
				`update_mask path ${path}: ${segment} is not a message field`,
			);
		}
		if (!field.oneof) {
			throw new Error(
				`update_mask path ${path}: ${segment} is not a oneof submessage, the path must stop at it`,
			);
		}
		message = field.message;
	}
}
