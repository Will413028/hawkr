import type { MessageInitShape } from "@bufbuild/protobuf";
import {
	ContactKind,
	type ListProspectsRequestSchema,
	OutreachStatus,
	type PreviewProspectRequestSchema,
	type Prospect,
	ProspectMatchReason,
	ProspectMatchTier,
	type ProspectSchema,
	ProspectStatus,
	VendorType,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/prospect_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { ShownError } from "@/lib/error-text";
import { unknownText } from "./ui-text";

function textOf<E extends number>(
	table: Partial<Record<E, string>>,
	value: E,
): string {
	return table[value] ?? unknownText();
}

const PROSPECT_STATUS_TEXT: Record<
	Exclude<ProspectStatus, ProspectStatus.UNSPECIFIED>,
	string
> = {
	[ProspectStatus.ACTIVE]: "進行中",
	[ProspectStatus.ARCHIVED]: "已封存",
	[ProspectStatus.CONVERTED]: "已入駐",
};

const VENDOR_TYPE_TEXT: Record<
	Exclude<VendorType, VendorType.UNSPECIFIED>,
	string
> = {
	[VendorType.INDIVIDUAL]: "個人",
	[VendorType.BUSINESS]: "公司行號",
};

const OUTREACH_STATUS_TEXT: Record<
	Exclude<OutreachStatus, OutreachStatus.UNSPECIFIED>,
	string
> = {
	[OutreachStatus.NOT_CONTACTED]: "未聯絡",
	[OutreachStatus.INVITED]: "已寄邀請",
	[OutreachStatus.REPLIED]: "已回覆",
	[OutreachStatus.DECLINED]: "已婉拒",
	[OutreachStatus.DO_NOT_CONTACT]: "勿再聯絡",
	[OutreachStatus.CONVERTED]: "已入駐",
};

const CONTACT_KIND_TEXT: Record<
	Exclude<ContactKind, ContactKind.UNSPECIFIED>,
	string
> = {
	[ContactKind.EMAIL]: "電子郵件",
	[ContactKind.PHONE]: "電話",
	[ContactKind.WEBSITE]: "網站",
	[ContactKind.SOCIAL]: "社群帳號",
};

const MATCH_TIER_TEXT: Record<
	Exclude<ProspectMatchTier, ProspectMatchTier.UNSPECIFIED>,
	string
> = {
	[ProspectMatchTier.T1_TAX_ID]: "T1・統編唯一鍵",
	[ProspectMatchTier.T2_CONTACT]: "T2・聯絡方式相符",
	[ProspectMatchTier.T3_NAME]: "T3・名稱相同",
};

const MATCH_REASON_TEXT: Record<
	Exclude<ProspectMatchReason, ProspectMatchReason.UNSPECIFIED>,
	string
> = {
	[ProspectMatchReason.TAX_ID]: "統一編號相同",
	[ProspectMatchReason.NAME]: "名稱相同",
	[ProspectMatchReason.EMAIL]: "電子郵件相同",
	[ProspectMatchReason.PHONE]: "電話相同",
	[ProspectMatchReason.DOMAIN]: "網站網域相同",
	[ProspectMatchReason.SOCIAL]: "社群帳號相同",
};

export const prospectStatusText = (value: ProspectStatus) =>
	textOf(PROSPECT_STATUS_TEXT, value);
export const vendorTypeText = (value: VendorType) =>
	textOf(VENDOR_TYPE_TEXT, value);
export const outreachStatusText = (value: OutreachStatus) =>
	textOf(OUTREACH_STATUS_TEXT, value);
export const contactKindText = (value: ContactKind) =>
	textOf(CONTACT_KIND_TEXT, value);
export const matchTierText = (value: ProspectMatchTier) =>
	textOf(MATCH_TIER_TEXT, value);
export const matchReasonText = (value: ProspectMatchReason) =>
	textOf(MATCH_REASON_TEXT, value);

export function matchReasonsText(
	reasons: readonly ProspectMatchReason[],
): string {
	return reasons.map(matchReasonText).join("、");
}

export const VENDOR_TYPE_OPTIONS: readonly VendorType[] = [
	VendorType.INDIVIDUAL,
	VendorType.BUSINESS,
];

export const EDITABLE_OUTREACH_STATUSES: readonly OutreachStatus[] = [
	OutreachStatus.NOT_CONTACTED,
	OutreachStatus.INVITED,
	OutreachStatus.REPLIED,
	OutreachStatus.DECLINED,
	OutreachStatus.DO_NOT_CONTACT,
];

export const CONTACT_KIND_OPTIONS: readonly ContactKind[] = [
	ContactKind.EMAIL,
	ContactKind.PHONE,
	ContactKind.WEBSITE,
	ContactKind.SOCIAL,
];

export const STATUS_FILTER_OPTIONS: readonly ProspectStatus[] = [
	ProspectStatus.ACTIVE,
	ProspectStatus.ARCHIVED,
	ProspectStatus.CONVERTED,
];
export const DEFAULT_STATUS_FILTER = ProspectStatus.ACTIVE;

export function filterParam(
	enumObject: Record<number, string>,
	value: number,
): string {
	return (enumObject[value] ?? "").toLowerCase();
}

function parseFilter<E extends number>(
	raw: string | null | undefined,
	allowed: readonly E[],
	enumObject: Record<number, string>,
): E | undefined {
	if (!raw) return undefined;
	return allowed.find((value) => filterParam(enumObject, value) === raw);
}

export interface ProspectFilters {
	status: ProspectStatus;
	outreachStatus?: EditableOutreachStatus;
	vendorType?: VendorType;
	category: string;
	region: string;
	keyword: string;
}

type EditableOutreachStatus = (typeof EDITABLE_OUTREACH_STATUSES)[number];

interface SearchParamsLike {
	get(name: string): string | null;
}

export function readProspectFilters(
	searchParams: SearchParamsLike,
): ProspectFilters {
	return {
		status:
			parseFilter(
				searchParams.get("status"),
				STATUS_FILTER_OPTIONS,
				ProspectStatus,
			) ?? DEFAULT_STATUS_FILTER,
		outreachStatus: parseFilter(
			searchParams.get("outreachStatus"),
			EDITABLE_OUTREACH_STATUSES,
			OutreachStatus,
		),
		vendorType: parseFilter(
			searchParams.get("vendorType"),
			VENDOR_TYPE_OPTIONS,
			VendorType,
		),
		category: searchParams.get("category") ?? "",
		region: searchParams.get("region") ?? "",
		keyword: searchParams.get("keyword") ?? "",
	};
}

export function hasActiveFilter(filters: ProspectFilters): boolean {
	return (
		filters.status !== DEFAULT_STATUS_FILTER ||
		filters.outreachStatus !== undefined ||
		filters.vendorType !== undefined ||
		filters.category !== "" ||
		filters.region !== "" ||
		filters.keyword !== ""
	);
}

type ListProspectsInit = MessageInitShape<typeof ListProspectsRequestSchema>;

export function listProspectsFields(
	filters: ProspectFilters,
): Pick<
	ListProspectsInit,
	"status" | "outreachStatus" | "vendorType" | "category" | "region" | "keyword"
> {
	return {
		status: filters.status,
		...(filters.outreachStatus !== undefined && {
			outreachStatus: filters.outreachStatus,
		}),
		...(filters.vendorType !== undefined && { vendorType: filters.vendorType }),
		category: filters.category,
		region: filters.region,
		keyword: filters.keyword,
	};
}

export const MAX_CONTACTS = 50;
const CONTACT_VALUE_MAX: Record<
	Exclude<ContactKind, ContactKind.UNSPECIFIED>,
	number
> = {
	[ContactKind.EMAIL]: 255,
	[ContactKind.PHONE]: 50,
	[ContactKind.WEBSITE]: 500,
	[ContactKind.SOCIAL]: 500,
};

export interface ContactRow {
	key: string;
	kind: ContactKind;
	value: string;
	primary: boolean;
}

let contactKeySeq = 0;
export function newContactKey(): string {
	contactKeySeq += 1;
	return `contact-${contactKeySeq}`;
}

export function normalizePrimaries(rows: readonly ContactRow[]): ContactRow[] {
	const chosen = new Map<ContactKind, string>();
	for (const row of rows) {
		if (row.primary && !chosen.has(row.kind)) chosen.set(row.kind, row.key);
	}
	for (const row of rows) {
		if (!chosen.has(row.kind)) chosen.set(row.kind, row.key);
	}
	return rows.map((row) => ({
		...row,
		primary: chosen.get(row.kind) === row.key,
	}));
}

export function addContact(
	rows: readonly ContactRow[],
	key: string,
): ContactRow[] {
	return normalizePrimaries([
		...rows,
		{ key, kind: ContactKind.EMAIL, value: "", primary: false },
	]);
}

export function removeContact(
	rows: readonly ContactRow[],
	key: string,
): ContactRow[] {
	return normalizePrimaries(rows.filter((row) => row.key !== key));
}

export function changeContactKind(
	rows: readonly ContactRow[],
	key: string,
	kind: ContactKind,
): ContactRow[] {
	return normalizePrimaries(
		rows.map((row) =>
			row.key === key ? { ...row, kind, primary: false } : row,
		),
	);
}

export function setPrimaryContact(
	rows: readonly ContactRow[],
	key: string,
): ContactRow[] {
	const target = rows.find((row) => row.key === key);
	if (!target) return [...rows];
	return rows.map((row) =>
		row.kind === target.kind ? { ...row, primary: row.key === key } : row,
	);
}

export function editContactValue(
	rows: readonly ContactRow[],
	key: string,
	value: string,
): ContactRow[] {
	return rows.map((row) => (row.key === key ? { ...row, value } : row));
}

export function contactRowsFromProspect(prospect: Prospect): ContactRow[] {
	return prospect.contacts.map((contact) => ({
		key: newContactKey(),
		kind: contact.kind,
		value: contact.value,
		primary: contact.primary,
	}));
}

export type ContactsResult =
	| {
			ok: true;
			contacts: { kind: ContactKind; value: string; primary: boolean }[];
	  }
	| { ok: false; error: string };

export function buildContacts(rows: readonly ContactRow[]): ContactsResult {
	if (rows.length > MAX_CONTACTS) {
		return { ok: false, error: `聯絡方式最多 ${MAX_CONTACTS} 個` };
	}
	const contacts = [];
	for (const row of rows) {
		const max = CONTACT_VALUE_MAX[row.kind as keyof typeof CONTACT_VALUE_MAX];
		const length = goTrimmedRuneCount(row.value);
		if (max === undefined || length === 0 || length > max) {
			return {
				ok: false,
				error: `聯絡方式的值必須是 1 到 ${max ?? 500} 字`,
			};
		}
		contacts.push({
			kind: row.kind,
			value: trimGoSpace(row.value),
			primary: row.primary,
		});
	}
	return { ok: true, contacts };
}

export function primaryContactValue(
	contacts: readonly { kind: ContactKind; value: string; primary: boolean }[],
	kind: ContactKind,
): string {
	return contacts.find((c) => c.kind === kind && c.primary)?.value ?? "";
}

export interface ProspectForm {
	displayName: string;
	vendorType: VendorType;
	outreachStatus: OutreachStatus;
	taxId: string;
	contacts: ContactRow[];
	category: string;
	region: string;
	productSummary: string;
	positioning: string;
	researchSummary: string;
	priorityLetter: string;

	priorityStars: string;

	categoryIds: readonly string[];
}

export function emptyProspectForm(): ProspectForm {
	return {
		displayName: "",
		vendorType: VendorType.INDIVIDUAL,
		outreachStatus: OutreachStatus.NOT_CONTACTED,
		taxId: "",
		contacts: [],
		category: "",
		region: "",
		productSummary: "",
		positioning: "",
		researchSummary: "",
		priorityLetter: "",
		priorityStars: "",
		categoryIds: [],
	};
}

export function prospectToForm(prospect: Prospect): ProspectForm {
	return {
		displayName: prospect.displayName,
		vendorType: prospect.vendorType,
		outreachStatus: prospect.outreachStatus,
		taxId: prospect.taxId,
		contacts: contactRowsFromProspect(prospect),
		category: prospect.category,
		region: prospect.region,
		productSummary: prospect.productSummary,
		positioning: prospect.positioning,
		researchSummary: prospect.researchSummary,
		priorityLetter: prospect.priorityLetter,
		priorityStars: prospect.priorityStars ? String(prospect.priorityStars) : "",
		categoryIds: prospect.categoryIds,
	};
}

export function parsePriorityStars(text: string): number | null {
	const trimmed = trimGoSpace(text);
	if (trimmed === "") return 0;
	if (!/^\d{1,9}$/u.test(trimmed)) return null;
	return Number(trimmed);
}

type TextFieldName =
	| "displayName"
	| "taxId"
	| "category"
	| "region"
	| "productSummary"
	| "positioning"
	| "researchSummary"
	| "priorityLetter";

const TEXT_FIELD_PATHS: readonly [TextFieldName, string][] = [
	["displayName", "display_name"],
	["taxId", "tax_id"],
	["category", "category"],
	["region", "region"],
	["productSummary", "product_summary"],
	["positioning", "positioning"],
	["researchSummary", "research_summary"],
	["priorityLetter", "priority_letter"],
];

function contactsKey(rows: readonly ContactRow[]): string {
	return JSON.stringify(
		rows
			.map((r) => [r.kind, trimGoSpace(r.value), r.primary] as const)
			.sort((a, b) => a[0] - b[0] || a[1].localeCompare(b[1])),
	);
}

type WritableFieldPath =
	| "display_name"
	| "vendor_type"
	| "outreach_status"
	| "tax_id"
	| "contacts"
	| "category"
	| "region"
	| "product_summary"
	| "positioning"
	| "research_summary"
	| "priority_letter"
	| "priority_stars";

export function updateMaskPaths(
	base: ProspectForm,
	draft: ProspectForm,
): WritableFieldPath[] {
	const paths: WritableFieldPath[] = [];
	for (const [field, path] of TEXT_FIELD_PATHS) {
		if (trimGoSpace(base[field]) !== trimGoSpace(draft[field])) {
			paths.push(path as WritableFieldPath);
		}
	}
	if (base.vendorType !== draft.vendorType) paths.push("vendor_type");
	if (base.outreachStatus !== draft.outreachStatus) {
		paths.push("outreach_status");
	}
	if (contactsKey(base.contacts) !== contactsKey(draft.contacts)) {
		paths.push("contacts");
	}
	if (
		(parsePriorityStars(base.priorityStars) ?? base.priorityStars) !==
		(parsePriorityStars(draft.priorityStars) ?? draft.priorityStars)
	) {
		paths.push("priority_stars");
	}
	return paths;
}

export function canReuseEtag(
	base: ProspectForm,
	incoming: ProspectForm,
): boolean {
	return (
		updateMaskPaths(base, incoming).length === 0 &&
		JSON.stringify(base.categoryIds) === JSON.stringify(incoming.categoryIds)
	);
}

export function mergeDraftOntoIncoming(
	base: ProspectForm,
	draft: ProspectForm,
	incoming: ProspectForm,
): ProspectForm {
	const edited = new Set<string>(updateMaskPaths(base, draft));
	const pick = <K extends keyof ProspectForm>(
		path: WritableFieldPath,
		field: K,
	): ProspectForm[K] => (edited.has(path) ? draft[field] : incoming[field]);
	return {
		...incoming,
		displayName: pick("display_name", "displayName"),
		vendorType: pick("vendor_type", "vendorType"),
		outreachStatus: pick("outreach_status", "outreachStatus"),
		taxId: pick("tax_id", "taxId"),
		contacts: pick("contacts", "contacts"),
		category: pick("category", "category"),
		region: pick("region", "region"),
		productSummary: pick("product_summary", "productSummary"),
		positioning: pick("positioning", "positioning"),
		researchSummary: pick("research_summary", "researchSummary"),
		priorityLetter: pick("priority_letter", "priorityLetter"),
		priorityStars: pick("priority_stars", "priorityStars"),
	};
}

export function taxIdFormatError(taxId: string): string | null {
	const trimmed = trimGoSpace(taxId);
	if (trimmed === "" || /^\d{8}$/.test(trimmed)) return null;
	return "統一編號須為 8 碼數字";
}

export function prospectFormError(form: ProspectForm): string | null {
	if (trimGoSpace(form.displayName) === "") return "請填寫業者名稱。";
	const taxError = taxIdFormatError(form.taxId);
	if (taxError) return taxError;
	const contacts = buildContacts(form.contacts);
	return contacts.ok ? null : contacts.error;
}

export function prospectInit(
	form: ProspectForm,
	options: { includeOutreach: boolean },
): MessageInitShape<typeof ProspectSchema> {
	const contacts = buildContacts(form.contacts);
	if (!contacts.ok) throw new ShownError(contacts.error);
	const stars = parsePriorityStars(form.priorityStars);
	if (stars === null) throw new Error("priority_stars is not a valid integer");
	return {
		displayName: trimGoSpace(form.displayName),
		vendorType: form.vendorType,
		...(options.includeOutreach && { outreachStatus: form.outreachStatus }),
		taxId: trimGoSpace(form.taxId),
		contacts: contacts.contacts,
		category: trimGoSpace(form.category),
		region: trimGoSpace(form.region),
		productSummary: trimGoSpace(form.productSummary),
		positioning: trimGoSpace(form.positioning),
		researchSummary: trimGoSpace(form.researchSummary),
		priorityLetter: trimGoSpace(form.priorityLetter),
		priorityStars: stars,
	};
}

export function previewRequest(
	form: ProspectForm,
): MessageInitShape<typeof PreviewProspectRequestSchema> | null {
	const displayName = trimGoSpace(form.displayName);
	if (displayName === "") return null;
	const filled = form.contacts.filter((row) => trimGoSpace(row.value) !== "");
	const contacts = buildContacts(filled);
	return {
		displayName,
		taxId: taxIdFormatError(form.taxId) ? "" : trimGoSpace(form.taxId),
		contacts: contacts.ok ? contacts.contacts : [],
	};
}

export function compareByCreation(a: Prospect, b: Prospect): number {
	const seconds = Number(
		(a.createTime?.seconds ?? BigInt(0)) - (b.createTime?.seconds ?? BigInt(0)),
	);
	const nanos = (a.createTime?.nanos ?? 0) - (b.createTime?.nanos ?? 0);
	const byTime = Math.sign(seconds || nanos);
	if (byTime !== 0) return byTime;
	return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
}

export function idsByCreation(a: Prospect, b: Prospect): [string, string] {
	return compareByCreation(a, b) <= 0 ? [a.id, b.id] : [b.id, a.id];
}

export function profileCompleteness(prospect: Prospect): number {
	const contactKinds = new Set(prospect.contacts.map((c) => c.kind));
	const filled = [
		prospect.taxId,
		prospect.category,
		prospect.region,
		prospect.productSummary,
		prospect.positioning,
		prospect.researchSummary,
		prospect.priorityLetter,
		prospect.priorityStars,
	].filter(Boolean).length;
	return filled + contactKinds.size;
}

export function defaultWinnerId(
	left: Prospect,
	right: Prospect,
	preferredId?: string,
): string {
	if (preferredId === left.id || preferredId === right.id) return preferredId;
	const diff = profileCompleteness(right) - profileCompleteness(left);
	if (diff !== 0) return diff > 0 ? right.id : left.id;
	return compareByCreation(left, right) <= 0 ? left.id : right.id;
}
