import type { Thing, WithContext } from "schema-dts";

export default function JsonLd({
	data,
}: {
	data: WithContext<Thing> | WithContext<Thing>[];
}) {
	const json = JSON.stringify(data).replace(/</g, "\\u003c");
	return (
		<script
			type="application/ld+json"
			// biome-ignore lint/security/noDangerouslySetInnerHtml: serialized + <-escaped schema.org JSON
			dangerouslySetInnerHTML={{ __html: json }}
		/>
	);
}
