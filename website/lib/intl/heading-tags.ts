import { createElement, type ReactNode } from "react";

export const headingTags = {
	em: (chunks: ReactNode) => createElement("em", null, chunks),
	br: () => createElement("br"),
};
