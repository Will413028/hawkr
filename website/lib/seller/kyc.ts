import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	BusinessKYCSchema,
	type BusinessRegistration,
	type CancelKYCResponse,
	type KYCApplication,
	KYCApplicationSchema,
	KYCField,
	KYCStatus,
	type SaveKYCDraftRequest,
	SaveKYCDraftRequestSchema,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { formatDate, parseDate } from "@hawkr/api/proto/date";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import { sellerKYCField } from "@hawkr/ui-text/keys";
import { addressLineOf, postalAddressOf } from "../addresses/postal";
import { sellerAppClient } from "../connect/seller";
import { optionalText, type UiText } from "../i18n/ui-text";
import type { AgreementAcceptanceInput } from "./agreements";
import { SELLER_COUNTRY_REGION_CODE } from "./seller-region";
import type { StatusBannerTone } from "./status-tone";

export type SellerType = "individual" | "business";

export type CertificationSectionId =
	| "company"
	| "other"
	| "documents"
	| "confirm";

export interface KycForm {
	sellerType: SellerType;
	productType: string;
	taxId: string;
	companyName: string;
	companyRegisterDate: string;
	companyCountyCode: string;
	companyLocality: string;
	companyAddressLine: string;
	companyPhone: string;
}

export const EMPTY_KYC_FORM: KycForm = {
	sellerType: "individual",
	productType: "",
	taxId: "",
	companyName: "",
	companyRegisterDate: "",
	companyCountyCode: "",
	companyLocality: "",
	companyAddressLine: "",
	companyPhone: "",
};

export interface KycDoc {
	assetId: string;
	stagedToken: string;
	preview: string;
}

export interface KycDocs {
	companyDocuments: KycDoc[];
}

export const EMPTY_KYC_DOCS: KycDocs = {
	companyDocuments: [],
};

export function kycTypeOf(app: KYCApplication | null): SellerType | null {
	switch (app?.subject.case) {
		case "individual":
			return "individual";
		case "business":
			return "business";
		default:
			return null;
	}
}

export function kycFormOf(app: KYCApplication | null): KycForm {
	if (!app) return { ...EMPTY_KYC_FORM };
	const business = app.subject.case === "business" ? app.subject.value : null;
	return {
		sellerType: kycTypeOf(app) ?? "individual",
		productType: app.productType,
		taxId: business?.taxId ?? "",
		companyName: business?.companyName ?? "",
		companyRegisterDate: formatDate(business?.companyRegisterDate),
		companyCountyCode: business?.companyAddress?.administrativeArea ?? "",
		companyLocality: business?.companyAddress?.locality ?? "",
		companyAddressLine: addressLineOf(business?.companyAddress),
		companyPhone: business?.companyPhone ?? "",
	};
}

function docOf(
	doc: { assetId: string; downloadUri: string } | undefined,
): KycDoc | null {
	if (!doc || !doc.assetId) return null;
	return { assetId: doc.assetId, stagedToken: "", preview: doc.downloadUri };
}

export function kycDocsOf(app: KYCApplication | null): KycDocs {
	if (!app) return { ...EMPTY_KYC_DOCS, companyDocuments: [] };
	const business = app.subject.case === "business" ? app.subject.value : null;
	return {
		companyDocuments: (business?.companyDocuments ?? [])
			.map(docOf)
			.filter((d): d is KycDoc => d !== null),
	};
}

export function adoptExistingApplication(app: KYCApplication): {
	form: KycForm;
	docs: KycDocs;
	baseline: KycForm;
	baselineDocs: KycDocs;
	etag: string;
} {
	const form = kycFormOf(app);
	const docs = kycDocsOf(app);
	return { form, docs, baseline: form, baselineDocs: docs, etag: app.etag };
}

const MASK_PATHS_OF_FORM_KEY: Partial<Record<keyof KycForm, string[]>> = {
	productType: ["product_type"],
	taxId: ["business.tax_id"],
	companyName: ["business.company_name"],
	companyRegisterDate: ["business.company_register_date"],
	companyLocality: ["business.company_address"],
	companyCountyCode: ["business.company_address"],
	companyAddressLine: ["business.company_address"],
	companyPhone: ["business.company_phone"],
};

export function baselineAfterSave(
	previous: KycForm,
	sent: KycForm,
	sentPaths: readonly string[],
): KycForm {
	const paths = new Set(sentPaths);
	const next = { ...previous, sellerType: sent.sellerType } as Record<
		string,
		unknown
	>;
	for (const key of Object.keys(MASK_PATHS_OF_FORM_KEY) as (keyof KycForm)[]) {
		if (MASK_PATHS_OF_FORM_KEY[key]?.some((path) => paths.has(path))) {
			next[key] = sent[key];
		}
	}
	return next as unknown as KycForm;
}

type ApplicationInit = MessageInitShape<typeof KYCApplicationSchema>;

function docInit(doc: KycDoc) {
	return doc.stagedToken
		? { stagedToken: doc.stagedToken }
		: { assetId: doc.assetId };
}

function docChanged(next: KycDoc | null, base: KycDoc | null): boolean {
	if (next === null || base === null) return next !== base;
	return next.stagedToken !== "" || next.assetId !== base.assetId;
}

function docListChanged(next: KycDoc[], base: KycDoc[]): boolean {
	if (next.length !== base.length) return true;
	return next.some((d, i) => docChanged(d, base[i] ?? null));
}

export interface KycDraftSource {
	form: KycForm;
	docs: KycDocs;
	baseline: KycForm;
	baselineDocs: KycDocs;

	etag?: string;
}

export function buildSaveKycDraftRequest(
	src: KycDraftSource,
): SaveKYCDraftRequest | null {
	const { form, docs, baseline, baselineDocs } = src;
	const creating = !src.etag;
	const business = form.sellerType === "business";
	const paths: string[] = [];
	const app: ApplicationInit = {};
	const biz: MessageInitShape<typeof BusinessKYCSchema> = {};
	let touchesBranch = false;

	const appPath = (key: keyof typeof KYCApplicationSchema.field) =>
		KYCApplicationSchema.field[key].name;
	const bizPath = (key: keyof typeof BusinessKYCSchema.field) =>
		`business.${BusinessKYCSchema.field[key].name}`;

	const text = (key: "productType") => {
		const value = form[key];
		if (value === baseline[key]) return;
		paths.push(appPath(key));
		app[key] = value;
	};

	text("productType");

	if (business) {
		const bizText = (key: "companyName" | "taxId" | "companyPhone") => {
			const value = form[key];
			if (value === baseline[key]) return;
			paths.push(bizPath(key));
			biz[key] = value;
			touchesBranch = true;
		};
		bizText("companyName");
		bizText("taxId");
		bizText("companyPhone");
		if (form.companyRegisterDate !== baseline.companyRegisterDate) {
			const date = parseDate(form.companyRegisterDate);
			if (form.companyRegisterDate === "" || date) {
				paths.push(bizPath("companyRegisterDate"));
				if (date) biz.companyRegisterDate = date;
				touchesBranch = true;
			}
		}
		const addressChanged =
			form.companyLocality !== baseline.companyLocality ||
			form.companyAddressLine !== baseline.companyAddressLine;
		if (addressChanged) {
			if (form.companyLocality) {
				paths.push(bizPath("companyAddress"));
				biz.companyAddress = postalAddressOf({
					regionCode: SELLER_COUNTRY_REGION_CODE,
					administrativeArea: form.companyCountyCode,
					locality: form.companyLocality,
					addressLine: form.companyAddressLine,
				});
				touchesBranch = true;
			} else if (form.companyAddressLine === "") {
				paths.push(bizPath("companyAddress"));
				touchesBranch = true;
			}
		}
	}

	if (
		business &&
		docListChanged(docs.companyDocuments, baselineDocs.companyDocuments)
	) {
		paths.push(bizPath("companyDocuments"));
		biz.companyDocuments = docs.companyDocuments.map(docInit);
		touchesBranch = true;
	}

	if (!creating && !business && baseline.sellerType === "business") {
		paths.push(appPath("individual"));
		touchesBranch = true;
	}

	if (!creating && paths.length === 0) return null;

	if (creating || touchesBranch) {
		app.subject = business
			? { case: "business", value: biz }
			: { case: "individual", value: {} };
	}
	app.etag = src.etag ?? "";
	return create(SaveKYCDraftRequestSchema, {
		application: app,
		updateMask: fieldMask(KYCApplicationSchema, paths),
	});
}

export const SECTION_LABELS: Record<CertificationSectionId, string> = {
	company: "公司資訊",
	other: "商家營運資訊",
	documents: "補充文件",
	confirm: "確認送出",
};

const SECTION_ORDER: readonly CertificationSectionId[] = [
	"company",
	"other",
	"documents",
	"confirm",
];

interface FieldMeta {
	section: CertificationSectionId;
}

export const KYC_FIELDS: Partial<Record<KYCField, FieldMeta>> = {
	[KYCField.KYC_FIELD_PRODUCT_TYPE]: { section: "company" },
	[KYCField.KYC_FIELD_WEBSITE_URL]: { section: "other" },
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_NAME]: { section: "company" },
	[KYCField.KYC_FIELD_BUSINESS_TAX_ID]: { section: "company" },
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE]: { section: "company" },
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_PHONE]: { section: "company" },
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS]: { section: "documents" },
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_ADDRESS]: { section: "company" },
};

export interface MissingItem {
	sectionId: CertificationSectionId;
	label: string;
}

function metaOf(field: KYCField): FieldMeta | undefined {
	return KYC_FIELDS[field];
}

export function kycFieldLabel(ut: UiText, field: KYCField): string | undefined {
	return optionalText(ut, sellerKYCField(field));
}

export function missingItemsOf(
	ut: UiText,
	missing: readonly KYCField[],
): MissingItem[] {
	return missing.flatMap((field) => {
		const section = metaOf(field)?.section;
		const label = kycFieldLabel(ut, field);
		return section === undefined || label === undefined
			? []
			: [{ sectionId: section, label }];
	});
}

export function resumeSectionOf(
	missing: readonly KYCField[],
): CertificationSectionId | null {
	const sections = new Set(
		missing.map((f) => metaOf(f)?.section).filter((s) => s !== undefined),
	);
	return SECTION_ORDER.find((s) => sections.has(s)) ?? null;
}

export function mergeLatestForm(
	current: KycForm,
	oldBaseline: KycForm,
	latest: KycForm,
): KycForm {
	const next = { ...latest } as Record<string, unknown>;
	for (const key of Object.keys(current) as (keyof KycForm)[]) {
		if (current[key] !== oldBaseline[key]) next[key] = current[key];
	}
	return next as unknown as KycForm;
}

export function mergeLatestDocs(
	current: KycDocs,
	oldBaseline: KycDocs,
	latest: KycDocs,
): KycDocs {
	return {
		companyDocuments: docListChanged(
			current.companyDocuments,
			oldBaseline.companyDocuments,
		)
			? current.companyDocuments
			: latest.companyDocuments,
	};
}

export function adoptSavedDocs(
	current: KycDocs,
	sent: KycDocs,
	saved: KycDocs,
): KycDocs {
	const adopt = (cur: KycDoc | null, now: KycDoc | null) =>
		cur && now ? { ...now, preview: cur.preview || now.preview } : now;
	return {
		companyDocuments:
			current.companyDocuments === sent.companyDocuments
				? sent.companyDocuments
						.map((doc, i) => adopt(doc, saved.companyDocuments[i] ?? null))
						.filter((d): d is KycDoc => d !== null)
				: current.companyDocuments,
	};
}

const FORM_KEY_OF_FIELD: Partial<Record<KYCField, keyof KycForm>> = {
	[KYCField.KYC_FIELD_PRODUCT_TYPE]: "productType",
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_NAME]: "companyName",
	[KYCField.KYC_FIELD_BUSINESS_TAX_ID]: "taxId",
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE]: "companyRegisterDate",
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_PHONE]: "companyPhone",
	[KYCField.KYC_FIELD_BUSINESS_COMPANY_ADDRESS]: "companyAddressLine",
};

export function kycFormKeyOfDraftPath(path: string): keyof KycForm | undefined {
	const field = kycFieldOfPath(path.replace(/^application\./, ""));
	return field === undefined ? undefined : FORM_KEY_OF_FIELD[field];
}

export interface KycIssueMessages {
	form: Partial<Record<keyof KycForm, string>>;

	companyDocumentByAsset: Record<string, string>;

	companyDocuments: string | null;
}

function joinMessages(current: string | undefined, next: string): string {
	return current ? `${current}；${next}` : next;
}

export function kycIssueMessages(
	app: KYCApplication | null | undefined,
): KycIssueMessages {
	const out: KycIssueMessages = {
		form: {},
		companyDocumentByAsset: {},
		companyDocuments: null,
	};
	for (const issue of app?.outstandingIssues ?? []) {
		if (issue.field === KYCField.KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS) {
			if (issue.documentAssetId) {
				out.companyDocumentByAsset[issue.documentAssetId] = joinMessages(
					out.companyDocumentByAsset[issue.documentAssetId],
					issue.message,
				);
			} else {
				out.companyDocuments = joinMessages(
					out.companyDocuments ?? undefined,
					issue.message,
				);
			}
		} else {
			const key = FORM_KEY_OF_FIELD[issue.field];
			if (key) out.form[key] = joinMessages(out.form[key], issue.message);
		}
	}
	return out;
}

export function kycEditable(app: KYCApplication | null): boolean {
	return (
		!app ||
		app.status === KYCStatus.KYC_STATUS_DRAFT ||
		app.status === KYCStatus.KYC_STATUS_REJECTED
	);
}

export function kycStatusTone(status: KYCStatus): StatusBannerTone | undefined {
	switch (status) {
		case KYCStatus.KYC_STATUS_DRAFT:
			return "neutral";
		case KYCStatus.KYC_STATUS_SUBMITTED:
			return "info";
		case KYCStatus.KYC_STATUS_APPROVED:
			return "success";
		case KYCStatus.KYC_STATUS_REJECTED:
			return "danger";
		default:
			return undefined;
	}
}

export function kycCancellable(status: KYCStatus | undefined): boolean {
	return status === KYCStatus.KYC_STATUS_SUBMITTED;
}

export function kycDraftDiscardable(app: KYCApplication): boolean {
	return app.status === KYCStatus.KYC_STATUS_DRAFT;
}

export function kycFieldOfPath(path: string): KYCField | undefined {
	const segments = path.replace(/\[\d+\]/g, "").split(".");
	for (let length = segments.length; length > 0; length--) {
		const key = `KYC_FIELD_${segments.slice(0, length).join("_").toUpperCase()}`;
		const value = (KYCField as unknown as Record<string, unknown>)[key];
		if (typeof value === "number") return value as KYCField;
	}
	return undefined;
}

export function isKycDocumentField(field: KYCField): boolean {
	return field === KYCField.KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS;
}

export function kycDocumentNotice(
	ut: UiText,
	path: string,
	field: KYCField,
	message: string,
): string | undefined {
	if (!isKycDocumentField(field)) return undefined;
	const label = kycFieldLabel(ut, field) ?? "補充文件";
	const index = /\[(\d+)\]/.exec(path)?.[1];
	const where =
		index === undefined ? label : `${label}（第 ${Number(index) + 1} 張）`;
	return `${where}：${message}`;
}

type SellerClient = ReturnType<typeof sellerAppClient>;

export async function fetchMyKyc(
	client: () => SellerClient = sellerAppClient,
): Promise<KYCApplication | null> {
	try {
		const res = await client().getMyKYC({});
		return res.application ?? null;
	} catch (e) {
		if (ConnectError.from(e).code === Code.NotFound) return null;
		throw e;
	}
}

export async function saveKycDraft(
	request: SaveKYCDraftRequest,
	client: () => SellerClient = sellerAppClient,
): Promise<KYCApplication> {
	const res = await client().saveKYCDraft(request);
	if (!res.application)
		throw new Error("SaveKYCDraft response has no application");
	return res.application;
}

export async function submitKyc(
	etag: string,
	acceptedAgreements: readonly AgreementAcceptanceInput[],
	client: () => SellerClient = sellerAppClient,
): Promise<KYCApplication> {
	if (!etag) throw new Error("SubmitKYC requires the application etag");
	const res = await client().submitKYC({
		etag,
		acceptedAgreements: acceptedAgreements.map((a) => ({
			kind: a.kind,
			version: a.version,
		})),
	});
	if (!res.application)
		throw new Error("SubmitKYC response has no application");
	return res.application;
}

export async function cancelKyc(
	etag: string,
	client: () => SellerClient = sellerAppClient,
): Promise<CancelKYCResponse> {
	if (!etag) throw new Error("CancelKYC requires the application etag");
	return client().cancelKYC({ etag });
}

export interface BusinessLookup {
	name: string;
	registerDate: string;
	administrativeArea: string;
	locality: string;
	addressLine: string;
}

export function businessLookupOf(
	reg: BusinessRegistration | undefined,
): BusinessLookup | null {
	if (!reg) return null;
	const postal = reg.postalAddress;
	return {
		name: reg.name,
		registerDate: formatDate(reg.setupDate),
		administrativeArea: postal?.administrativeArea ?? "",
		locality: postal?.locality ?? "",
		addressLine: postal?.locality ? addressLineOf(postal) : reg.address,
	};
}

export async function lookupBusinessRegistration(
	taxId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<BusinessLookup | null> {
	if (!/^\d{8}$/.test(taxId.trim())) return null;
	const res = await client().lookupBusinessRegistration({
		taxId: taxId.trim(),
	});
	return businessLookupOf(res.registration);
}
