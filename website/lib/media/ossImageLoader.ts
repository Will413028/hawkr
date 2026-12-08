import { buildImageUrl } from "./cdn";

export default function ossImageLoader({
	src,
}: {
	src: string;
	width?: number;
	quality?: number;
}): string {
	return buildImageUrl(src, "original") || src;
}
