import type { Image } from "@hawkr/api/gen/hawkr/common/v1alpha1/image_pb";
import type { ImagePreset } from "./image-presets.generated";

export { IMAGE_PRESETS, type ImagePreset } from "./image-presets.generated";

export function imageUri(
	image: Image | undefined,
	preset: ImagePreset,
): string | undefined {
	return image?.uriTemplate.replaceAll("{preset}", preset);
}
