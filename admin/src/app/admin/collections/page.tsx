"use client";

import { useQuery } from "@connectrpc/connect-query";
import { CatalogAdminService } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import { adminCatalogCollectionKind } from "@hawkr/ui-text/keys";
import Link from "next/link";
import { useState } from "react";
import { Button } from "@/components/UI";
import { errorMessage } from "@/lib/error-text";
import { staffTextOrUnknown } from "@/lib/ui-text";

const PAGE_SIZE = 20;

export default function CollectionsPage() {
	const [pageToken, setPageToken] = useState("");
	const [previousTokens, setPreviousTokens] = useState<string[]>([]);
	const list = useQuery(CatalogAdminService.method.listCollections, {
		pageSize: PAGE_SIZE,
		pageToken,
	});
	const collections = list.data?.collections ?? [];

	return (
		<div className="mx-auto grid max-w-6xl gap-5 p-5 text-[var(--hk-ink)]">
			<header className="flex flex-wrap items-center justify-between gap-3">
				<div>
					<h1 className="text-2xl font-bold">商品集合</h1>
					<p className="mt-1 text-sm text-[var(--hk-muted-text)]">
						管理依規則篩選或人工排序的商品清單。
					</p>
				</div>
				<Link
					href="/admin/collections/new"
					className="inline-flex min-h-11 items-center rounded-[var(--admin-radius-control)] bg-[var(--admin-primary-strong)] px-4 text-sm font-bold text-[var(--admin-paper)]"
				>
					新增集合
				</Link>
			</header>
			{list.isLoading && (
				<p
					role="status"
					className="rounded-lg border border-[var(--hk-border)] bg-[var(--hk-paper)] p-5 text-sm text-[var(--hk-muted-text)]"
				>
					載入商品集合中…
				</p>
			)}
			{list.error && (
				<section
					role="alert"
					className="grid gap-3 rounded-lg border border-[var(--admin-danger)] bg-[var(--admin-danger-soft)] p-5 text-[var(--admin-danger)]"
				>
					<p>{errorMessage(list.error)}</p>
					<Button variant="outline" onClick={() => void list.refetch()}>
						重新載入
					</Button>
				</section>
			)}
			{!list.isLoading && !list.error && collections.length === 0 && (
				<p className="rounded-lg border border-[var(--hk-border)] bg-[var(--hk-paper)] p-5 text-sm text-[var(--hk-muted-text)]">
					目前沒有商品集合。
				</p>
			)}
			{collections.length > 0 && (
				<div className="overflow-x-auto rounded-[var(--admin-radius-card)] border border-[var(--hk-border)] bg-[var(--hk-paper)]">
					<table className="w-full min-w-[620px] border-collapse text-left text-sm">
						<thead className="bg-[var(--admin-control)] text-[var(--hk-muted-text)]">
							<tr>
								<th className="px-4 py-3">名稱</th>
								<th className="px-4 py-3">種類</th>
								<th className="px-4 py-3">內容</th>
								<th className="px-4 py-3">
									<span className="sr-only">操作</span>
								</th>
							</tr>
						</thead>
						<tbody>
							{collections.map((collection) => (
								<tr
									key={collection.id}
									className="border-t border-[var(--hk-border)]"
								>
									<td className="px-4 py-3 font-semibold">{collection.name}</td>
									<td className="px-4 py-3">
										{staffTextOrUnknown(
											adminCatalogCollectionKind(collection.kind),
										)}
									</td>
									<td className="px-4 py-3 text-[var(--hk-muted-text)]">
										{collection.productIds.length} 項人工商品；
										{collection.ruleFilter?.categoryIds.length ?? 0} 個分類條件
									</td>
									<td className="px-4 py-3 text-right">
										<Link
											href={`/admin/collections/${collection.id}`}
											className="inline-flex min-h-11 items-center rounded-md border border-[var(--hk-border)] px-3 font-semibold focus-visible:outline-2 focus-visible:outline-[var(--admin-primary-strong)]"
										>
											編輯
										</Link>
									</td>
								</tr>
							))}
						</tbody>
					</table>
				</div>
			)}
			<footer className="flex justify-end gap-2">
				<Button
					variant="outline"
					disabled={previousTokens.length === 0 || list.isLoading}
					onClick={() => {
						const previous = previousTokens.at(-1) ?? "";
						setPreviousTokens((tokens) => tokens.slice(0, -1));
						setPageToken(previous);
					}}
				>
					上一頁
				</Button>
				<Button
					variant="outline"
					disabled={!list.data?.nextPageToken || list.isLoading}
					onClick={() => {
						setPreviousTokens((tokens) => [...tokens, pageToken]);
						setPageToken(list.data?.nextPageToken ?? "");
					}}
				>
					下一頁
				</Button>
			</footer>
		</div>
	);
}
