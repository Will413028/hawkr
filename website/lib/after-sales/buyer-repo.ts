import { apiClient } from "../api/client";
import { normalizeArbitration, normalizeDetail } from "./normalize";
import { fetchAfterSaleList } from "./shared";
import type {
	AfterSaleArbitration,
	AfterSaleDetail,
	AfterSaleListResult,
	CreateAfterSaleInput,
} from "./types";

export function fetchMyAfterSales(
	params: { page?: number; pageSize?: number; status?: string } = {},
): Promise<AfterSaleListResult> {
	return fetchAfterSaleList("/app/after_sales", params);
}

export async function fetchMyAfterSaleDetail(
	caseNo: string,
): Promise<AfterSaleDetail> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`/app/after_sales/${encodeURIComponent(caseNo)}`,
	);
	return normalizeDetail(env.data ?? {});
}

export async function createAfterSale(
	input: CreateAfterSaleInput,
): Promise<{ caseNo: string }> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		"/app/after_sales",
		{
			json: {
				orderNo: input.orderNo,
				reason: input.reason,
				description: input.description,
				photoTokens: input.photoTokens ?? [],
			},
		},
	);
	const data = env.data ?? {};
	return { caseNo: String(data.caseNo ?? data.case_no ?? "") };
}

async function caseAction(
	caseNo: string,
	action: "cancel" | "supplement" | "appeal",
	json?: Record<string, unknown>,
): Promise<boolean> {
	await apiClient.authed.post(
		`/app/after_sales/${encodeURIComponent(caseNo)}/${action}`,
		json ? { json } : {},
	);
	return true;
}

export function cancelAfterSale(caseNo: string): Promise<boolean> {
	return caseAction(caseNo, "cancel");
}

export function supplementAfterSale(
	caseNo: string,
	body: { additionalDescription?: string; photoTokens?: string[] },
): Promise<boolean> {
	return caseAction(caseNo, "supplement", {
		additionalDescription: body.additionalDescription ?? "",
		photoTokens: body.photoTokens ?? [],
	});
}

export function appealAfterSale(
	caseNo: string,
	body: {
		reason: string;
		description?: string;
		evidencePhotoTokens?: string[];
	},
): Promise<boolean> {
	return caseAction(caseNo, "appeal", {
		reason: body.reason,
		description: body.description ?? "",
		evidencePhotoTokens: body.evidencePhotoTokens ?? [],
	});
}

export async function fetchAfterSaleArbitration(
	caseNo: string,
): Promise<AfterSaleArbitration> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`/app/after_sales/${encodeURIComponent(caseNo)}/arbitration`,
	);
	return normalizeArbitration(env.data ?? {});
}
