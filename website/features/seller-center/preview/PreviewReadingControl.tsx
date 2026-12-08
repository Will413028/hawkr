import type * as React from "react";

export default function PreviewReadingControl({
	children,
}: {
	children: React.ReactNode;
}) {
	return <div data-storefront-preview-reading-control="true">{children}</div>;
}
