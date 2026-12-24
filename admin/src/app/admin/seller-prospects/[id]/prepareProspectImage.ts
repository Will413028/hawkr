import { calculateCenterCrop } from "@/components/banner/crop";
import { AdminError, ShownError } from "@/lib/error-text";
import {
	type ProspectMediaKind,
	validateProspectImage,
} from "@/lib/seller-prospect-media";

export async function prepareProspectImage(
	file: File,
	kind: ProspectMediaKind,
): Promise<File> {
	const invalid = validateProspectImage(file);
	if (invalid) throw new ShownError(invalid);
	const bitmap = await createImageBitmap(file);
	try {
		if (
			!bitmap.width ||
			!bitmap.height ||
			bitmap.width * bitmap.height > 40_000_000
		) {
			throw new AdminError("image.sizeInvalid");
		}
		const crop =
			kind === "cover"
				? calculateCenterCrop(bitmap.width, bitmap.height, 4 / 1)
				: { sx: 0, sy: 0, sWidth: bitmap.width, sHeight: bitmap.height };
		const scale = Math.min(
			1,
			(kind === "cover" ? 1600 : 600) / Math.max(crop.sWidth, crop.sHeight),
		);
		const canvas = document.createElement("canvas");
		canvas.width = Math.max(1, Math.round(crop.sWidth * scale));
		canvas.height = Math.max(1, Math.round(crop.sHeight * scale));
		const context = canvas.getContext("2d");
		if (!context) throw new AdminError("image.browserUnsupported");
		context.drawImage(
			bitmap,
			crop.sx,
			crop.sy,
			crop.sWidth,
			crop.sHeight,
			0,
			0,
			canvas.width,
			canvas.height,
		);
		const blob = await new Promise<Blob>((resolve, reject) => {
			canvas.toBlob(
				(value) =>
					value
						? resolve(value)
						: reject(new AdminError("image.processFailed")),
				"image/png",
			);
		});
		const prepared = new File([blob], `${kind}.png`, { type: "image/png" });
		const preparedError = validateProspectImage(prepared);
		if (preparedError) throw new ShownError(preparedError);
		return prepared;
	} finally {
		bitmap.close();
	}
}
