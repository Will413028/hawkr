"use client";

import { useInfiniteQuery } from "@connectrpc/connect-query";
import {
	SellerAdminService,
	type StoreListItem,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { skipToken } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { authorityAccountSource } from "@/components/search-select/account-source";
import SearchSelect from "@/components/search-select/SearchSelect";
import { anyStoreSource } from "@/components/search-select/store-source";
import type { Choice } from "@/components/search-select/types";
import type { SearchTexts } from "@/components/search-select/use-search-texts";
import { Button } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { REMOVE_TARGET_TEXT, type TargetRowForm } from "../authority-actions";

const STORE_PAGE_SIZE = 100;

function useAllStores(accountId: string, status?: StoreStatus) {
	const query = useInfiniteQuery(
		SellerAdminService.method.listStores,
		accountId
			? {
					accountId,
					...(status === undefined ? {} : { status }),
					pageSize: STORE_PAGE_SIZE,
					pageToken: "",
				}
			: skipToken,
		{
			pageParamKey: "pageToken",
			getNextPageParam: (res) => res.nextPageToken || undefined,
		},
	);
	const { hasNextPage, isFetchingNextPage, isError, fetchNextPage } = query;
	useEffect(() => {
		if (hasNextPage && !isFetchingNextPage && !isError) void fetchNextPage();
	}, [hasNextPage, isFetchingNextPage, isError, fetchNextPage]);
	return query;
}

function useAccountStores(accountId: string) {
	const current = useAllStores(accountId);
	const closed = useAllStores(accountId, StoreStatus.CLOSED);
	const currentPages = current.data?.pages;
	const closedPages = closed.data?.pages;
	const stores = useMemo(() => {
		const seen = new Set<string>();
		const out: StoreListItem[] = [];
		for (const item of [
			...(currentPages ?? []).flatMap((page) => page.stores),
			...(closedPages ?? []).flatMap((page) => page.stores),
		]) {
			const id = item.store?.id ?? "";
			if (id !== "" && !seen.has(id)) {
				seen.add(id);
				out.push(item);
			}
		}
		return out;
	}, [currentPages, closedPages]);
	return {
		stores,
		loading: current.isLoading || closed.isLoading,
		error: current.error ?? closed.error,
		retry: () => {
			void current.refetch();
			void closed.refetch();
		},
	};
}

interface TargetRowProps {
	index: number;
	row: TargetRowForm;
	search: SearchTexts;
	disabled: boolean;

	removable: boolean;
	onChange: (patch: Partial<TargetRowForm>) => void;
	onRemove: () => void;
}

export default function TargetRow({
	index,
	row,
	search,
	disabled,
	removable,
	onChange,
	onRemove,
}: TargetRowProps) {
	const [store, setStore] = useState<Choice[]>([]);
	const [account, setAccount] = useState<Choice[]>([]);
	const stores = useAccountStores(row.accountId);
	const id = `authority-target-${index}`;
	return (
		<div
			style={{
				border: "1px solid var(--admin-border)",
				borderRadius: 8,
				padding: 12,
				marginBottom: 12,
			}}
		>
			<SearchSelect
				{...search.bind(`${row.key}-store-search`, `${id}-store-search`)}
				label="以店家指定（含已關閉的店，會帶出帳號）"
				source={anyStoreSource}
				value={store}
				disabled={disabled}
				onChange={([picked]) => {
					setStore(picked ? [picked] : []);
					setAccount([]);
					onChange({
						accountId: picked?.accountId ?? "",
						storeId: picked?.id ?? "",
					});
				}}
			/>
			<SearchSelect
				{...search.bind(`${row.key}-account`, `${id}-account`)}
				label="賣家帳號（必填，沒有店的對象也可以直接搜尋）"
				source={authorityAccountSource}
				value={
					row.accountId
						? [
								account.find((item) => item.id === row.accountId) ?? {
									id: row.accountId,
								},
							]
						: []
				}
				disabled={disabled}
				onChange={(next) => {
					setAccount(next);
					setStore([]);
					onChange({ accountId: next[0]?.id ?? "", storeId: "" });
				}}
			/>
			<label
				className="form-label"
				htmlFor={`${id}-store`}
				style={{ marginTop: 12 }}
			>
				店家（選填，不選＝這個帳號的全部店家）
			</label>
			<select
				id={`${id}-store`}
				className="form-select"
				value={row.storeId}
				disabled={disabled || row.accountId === ""}
				onChange={(e) => {
					setStore([]);
					onChange({ storeId: e.target.value });
				}}
			>
				<option value="">請選擇</option>
				{stores.stores.map((item) => (
					<option key={item.store?.id} value={item.store?.id}>
						{item.store?.storeName || `未命名店家（${item.store?.storeCode}）`}
					</option>
				))}
			</select>
			{stores.error != null && (
				<div role="alert" style={{ marginTop: 8 }}>
					{connectErrorText(stores.error, "店家資料讀取失敗")}{" "}
					<Button variant="outline" onClick={stores.retry}>
						重試
					</Button>
				</div>
			)}
			<label
				className="form-label"
				htmlFor={`${id}-products`}
				style={{ marginTop: 12 }}
			>
				商品 ID（選填，以逗號分隔）
			</label>
			<input
				id={`${id}-products`}
				type="text"
				className="form-control"
				value={row.productIds}
				disabled={disabled}
				onChange={(e) => onChange({ productIds: e.target.value })}
			/>
			{removable && (
				<div style={{ marginTop: 12 }}>
					<Button
						variant="outline"
						onClick={onRemove}
						disabled={disabled}
						aria-describedby={`${id}-account`}
					>
						{REMOVE_TARGET_TEXT}
					</Button>
				</div>
			)}
		</div>
	);
}
