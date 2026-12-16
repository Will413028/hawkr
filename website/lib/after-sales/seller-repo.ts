import { apiClient } from "../api/client";
import { normalizeArbitration, normalizeDetail } from "./normalize";
import { fetchAfterSaleList } from "./shared";
import type {
	AfterSaleArbitration,
	AfterSaleDetail,
	AfterSaleListResult,
	ConfirmReceiptInput,
	ResolveAfterSaleInput,
} from "./types";

export function fetchSellerAfterSales(
	params: { page?: number; pageSize?: number; status?: string } = {},
): Promise<AfterSaleListResult> {
	return fetchAfterSaleList("/app/seller/after_sales", {
		pageSize: 100,
		...params,
	});
}

export async function fetchSellerAfterSaleDetail(
	caseNo: string,
): Promise<AfterSaleDetail> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`/app/seller/after_sales/${encodeURIComponent(caseNo)}`,
	);
	return normalizeDetail(env.data ?? {});
}

export interface ResolveResult {
	returnShipmentNo?: string;
	partnerId?: string;
	validationNo?: string;
}

export async function resolveAfterSale(
	input: ResolveAfterSaleInput,
): Promise<ResolveResult> {
	const { caseNo, ...body } = input;
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`/app/seller/after_sales/${encodeURIComponent(caseNo)}/resolve`,
		{ json: body },
	);
	const data = env.data ?? {};
	return {
		returnShipmentNo:
			(data.returnShipmentNo as string) ??
			(data.return_shipment_no as string) ??
			undefined,
		partnerId:
			(data.partnerId as string) ?? (data.partner_id as string) ?? undefined,
		validationNo:
			(data.validationNo as string) ??
			(data.validation_no as string) ??
			undefined,
	};
}

export async function confirmReceipt(
	input: ConfirmReceiptInput,
): Promise<boolean> {
	const { caseNo, ...body } = input;
	await apiClient.authed.post(
		`/app/seller/after_sales/${encodeURIComponent(caseNo)}/confirm_receipt`,
		{
			json: {
				...body,
				inspectionPhotoTokens: body.inspectionPhotoTokens ?? [],
			},
		},
	);
	return true;
}

export async function fetchSellerAfterSaleArbitration(
	caseNo: string,
): Promise<AfterSaleArbitration> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`/app/seller/after_sales/${encodeURIComponent(caseNo)}/arbitration`,
	);
	return normalizeArbitration(env.data ?? {});
}

export const fetchAfterSaleDetail = fetchSellerAfterSaleDetail;
