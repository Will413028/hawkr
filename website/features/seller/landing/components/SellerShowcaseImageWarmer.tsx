"use client";

import { useEffect, useRef } from "react";

const IMAGE_SOURCES = [
	"/placeholders/web-screen.svg",
	"/placeholders/app-screen.svg",
] as const;

type SellerShowcaseWindow = Window & {
	__hkSellerShowcaseImageWarmers?: HTMLImageElement[];
};

export default function SellerShowcaseImageWarmer() {
	const imageWarmers = useRef<HTMLImageElement[]>([]);

	useEffect(() => {
		const target = window as SellerShowcaseWindow;
		const existing = target.__hkSellerShowcaseImageWarmers;
		if (existing?.length === IMAGE_SOURCES.length) {
			imageWarmers.current = existing;
		} else {
			imageWarmers.current = IMAGE_SOURCES.map((src) => {
				const image = new window.Image();
				image.decoding = "async";
				image.fetchPriority = "low";
				image.src = src;
				return image;
			});
			target.__hkSellerShowcaseImageWarmers = imageWarmers.current;
		}

		return () => {
			imageWarmers.current = [];
			delete target.__hkSellerShowcaseImageWarmers;
		};
	}, []);

	return null;
}
