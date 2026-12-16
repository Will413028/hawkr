export type LegalListItem =
	| string
	| { readonly text: string; readonly sub: readonly string[] };

export type LegalBlock =
	| { readonly type: "h2" | "h3"; readonly text: string }
	| { readonly type: "p"; readonly lines: readonly string[] }
	| { readonly type: "ol"; readonly items: readonly LegalListItem[] }
	| { readonly type: "ul" | "checklist"; readonly items: readonly string[] }
	| {
			readonly type: "table";
			readonly header: readonly string[];
			readonly rows: readonly (readonly string[])[];
	  };

export interface LegalDocument {
	readonly title: string;

	readonly version: string;

	readonly versionLine: string;
	readonly blocks: readonly LegalBlock[];
}
