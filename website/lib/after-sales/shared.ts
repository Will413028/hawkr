import { apiClient } from "../api/client";
import { normalizeCase } from "./normalize";
import type { AfterSaleListResult } from "./types";

interface ListWire {
	records?: Record<string, unknown>[];
	list?: Record<string, unknown>[];
	total?: number | string;
}

export async function fetchAfterSaleList(
	endpoint: string,
	params: { page?: number; pageSize?: number; status?: string } = {},
): Promise<AfterSaleListResult> {
	const { page = 1, pageSize = 50, status } = params;
	try {
		const env = await apiClient.authed.get<ListWire>(endpoint, {
			query: { page, page_size: pageSize, status: status ?? undefined },
		});
		const list = env.data?.records ?? env.data?.list ?? [];
		return {
			records: list.map(normalizeCase),
			total: Number(env.data?.total ?? list.length),
		};
	} catch (e) {
		if (e instanceof Error && /\b404\b/.test(e.message)) {
			return { records: [], total: 0 };
		}
		throw e;
	}
}
