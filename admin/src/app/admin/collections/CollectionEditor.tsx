"use client";

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import { submitError } from "@hawkr/api/connect/submit";
import {
	CatalogAdminService,
	type Collection,
	CollectionInputSchema,
	CollectionKind,
	type ProductSummary,
} from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import {
	CatalogPublicService,
	HashtagMatch,
	ProductSort,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { MoneyError, moneyToMinor } from "@hawkr/api/proto/money";
import {
	adminCatalogCollectionKind,
	catalogHashtagMatch,
	catalogProductSort,
} from "@hawkr/ui-text/keys";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useState } from "react";
import { CurrencyField } from "@/components/connect/CurrencyField";
import {
	FieldErrorText,
	VersionConflictNotice,
} from "@/components/connect/FormFeedback";
import SearchSelect from "@/components/search-select/SearchSelect";
import { currentStoreSource } from "@/components/search-select/store-source";
import type { Choice } from "@/components/search-select/types";
import {
	type SearchTexts,
	useSearchTexts,
} from "@/components/search-select/use-search-texts";
import { Button, Dialog, useToast } from "@/components/UI";
import { chosenCurrency } from "@/lib/currency-choice";
import { errorMessage } from "@/lib/error-text";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { useAvailableCurrencies } from "@/lib/use-available-currencies";
import {
	CollectionPriceFormatError,
	collectionDeleteRequest,
	collectionRuleFilter,
	collectionSubmitError,
	collectionUpdateRequest,
	fieldErrorAtPath,
	handleSubmitFailure,
	loadedCollectionCurrency,
	loadManualProductEntries,
	manualProductRows,
	moveProductId,
} from "./collection-layout";

type Category = { id: string; name: string; children: Category[] };
type ProductEntry = Pick<ProductSummary, "id" | "title">;
type Draft = {
	kind: CollectionKind;
	name: string;
	categoryIds: string[];
	priceMin: string;
	priceMax: string;
	hashtags: string;
	hashtagMatch: "any" | "all";
	stores: Choice[];
	onSale: boolean;
	sort: ProductSort;
	productIds: string[];
	currency: string | undefined;
	pickedCurrency: string | undefined;
};

const emptyDraft = (): Draft => ({
	kind: CollectionKind.RULE,
	name: "",
	categoryIds: [],
	priceMin: "",
	priceMax: "",
	hashtags: "",
	hashtagMatch: "any",
	stores: [],
	onSale: false,
	sort: ProductSort.LATEST,
	productIds: [],
	currency: undefined,
	pickedCurrency: undefined,
});

const sortOptions = [
	ProductSort.LATEST,
	ProductSort.PRICE_ASC,
	ProductSort.PRICE_DESC,
	ProductSort.SALES,
	ProductSort.RATING,
] as const;
const inputClass =
	"min-h-11 w-full rounded-[var(--admin-radius-control)] border border-[var(--hk-border)] bg-[var(--hk-paper)] px-3 text-sm text-[var(--hk-ink)] focus-visible:outline-2 focus-visible:outline-[var(--admin-primary-strong)]";
const labelClass = "grid gap-1.5 text-sm font-semibold text-[var(--hk-body)]";
const cardClass =
	"grid gap-4 rounded-[var(--admin-radius-card)] border border-[var(--hk-border)] bg-[var(--hk-paper)] p-5";

function draftFromCollection(collection: Collection): Draft {
	const filter = collection.ruleFilter;
	return {
		...emptyDraft(),
		kind: collection.kind,
		name: collection.name,
		categoryIds: filter?.categoryIds ?? [],
		priceMin: filter?.priceMin ? moneyToMinor(filter.priceMin).toString() : "",
		priceMax: filter?.priceMax ? moneyToMinor(filter.priceMax).toString() : "",
		hashtags: filter?.hashtags.join(", ") ?? "",
		hashtagMatch: filter?.hashtagMatch === HashtagMatch.ALL ? "all" : "any",
		stores: filter?.storeIds.map((id) => ({ id })) ?? [],
		onSale: filter?.onSale ?? false,
		sort: collection.ruleSort,
		productIds: collection.productIds,
		currency: loadedCollectionCurrency(filter),
	};
}

function CategoryTree({
	categories,
	selected,
	onToggle,
}: {
	categories: Category[];
	selected: string[];
	onToggle: (id: string) => void;
}) {
	return categories.map((category) => (
		<div
			key={category.id}
			className="grid gap-2 border-l border-[var(--hk-border)] pl-3"
		>
			<label className="flex min-h-11 items-center gap-2 text-sm text-[var(--hk-body)]">
				<input
					type="checkbox"
					checked={selected.includes(category.id)}
					onChange={() => onToggle(category.id)}
				/>
				{category.name}
			</label>
			{category.children.length > 0 && (
				<div className="grid gap-2 pl-3">
					<CategoryTree
						categories={category.children}
						selected={selected}
						onToggle={onToggle}
					/>
				</div>
			)}
		</div>
	));
}

function RuleFields({
	draft,
	fieldErrors,
	categories,
	currencies,
	update,
	toggleCategory,
	search,
}: {
	search: SearchTexts;
	draft: Draft;
	fieldErrors: Record<string, string>;
	categories: Category[];
	currencies: readonly string[];
	update: <K extends keyof Draft>(key: K, value: Draft[K]) => void;
	toggleCategory: (id: string) => void;
}) {
	return (
		<section className={cardClass}>
			<h2 className="text-lg font-bold">規則篩選</h2>
			<div className="grid gap-2">
				<span className="text-sm font-semibold">商品分類</span>
				<CategoryTree
					categories={categories}
					selected={draft.categoryIds}
					onToggle={toggleCategory}
				/>
				<FieldErrorText
					message={fieldErrorAtPath(
						fieldErrors,
						"collection.rule_filter.category_ids",
					)}
				/>
			</div>
			<CurrencyField
				label="價格幣別"
				available={currencies}
				picked={draft.pickedCurrency}
				fixed={draft.currency}
				onPick={(currency) => update("pickedCurrency", currency)}
				className="text-sm font-semibold text-[var(--hk-body)]"
				selectClassName={inputClass}
			/>
			<div className="grid gap-4 sm:grid-cols-2">
				<label className={labelClass}>
					最低價格
					<input
						className={inputClass}
						inputMode="numeric"
						value={draft.priceMin}
						onChange={(event) => update("priceMin", event.target.value)}
						aria-invalid={Boolean(
							fieldErrorAtPath(fieldErrors, "collection.rule_filter.price_min"),
						)}
					/>
					<FieldErrorText
						message={fieldErrorAtPath(
							fieldErrors,
							"collection.rule_filter.price_min",
						)}
					/>
				</label>
				<label className={labelClass}>
					最高價格
					<input
						className={inputClass}
						inputMode="numeric"
						value={draft.priceMax}
						onChange={(event) => update("priceMax", event.target.value)}
						aria-invalid={Boolean(
							fieldErrorAtPath(fieldErrors, "collection.rule_filter.price_max"),
						)}
					/>
					<FieldErrorText
						message={fieldErrorAtPath(
							fieldErrors,
							"collection.rule_filter.price_max",
						)}
					/>
				</label>
				<label className={labelClass}>
					商品標籤
					<input
						className={inputClass}
						value={draft.hashtags}
						onChange={(event) => update("hashtags", event.target.value)}
						aria-invalid={Boolean(
							fieldErrorAtPath(fieldErrors, "collection.rule_filter.hashtags"),
						)}
					/>
					<FieldErrorText
						message={fieldErrorAtPath(
							fieldErrors,
							"collection.rule_filter.hashtags",
						)}
					/>
				</label>
				<label className={labelClass}>
					標籤比對
					<select
						className={inputClass}
						value={draft.hashtagMatch}
						aria-invalid={Boolean(
							fieldErrorAtPath(
								fieldErrors,
								"collection.rule_filter.hashtag_match",
							),
						)}
						onChange={(event) =>
							update(
								"hashtagMatch",
								event.target.value as Draft["hashtagMatch"],
							)
						}
					>
						<option value="any">
							{staffTextOrUnknown(catalogHashtagMatch(HashtagMatch.ANY))}
						</option>
						<option value="all">
							{staffTextOrUnknown(catalogHashtagMatch(HashtagMatch.ALL))}
						</option>
					</select>
					<FieldErrorText
						message={fieldErrorAtPath(
							fieldErrors,
							"collection.rule_filter.hashtag_match",
						)}
					/>
				</label>
				<div className="grid gap-1.5">
					<SearchSelect
						{...search.bind("collection-stores")}
						label="店家"
						source={currentStoreSource}
						value={draft.stores}
						multiple
						onChange={(stores) => update("stores", stores)}
					/>
					<FieldErrorText
						message={fieldErrorAtPath(
							fieldErrors,
							"collection.rule_filter.store_ids",
						)}
					/>
				</div>
				<label className={labelClass}>
					商品排序
					<select
						className={inputClass}
						value={draft.sort}
						onChange={(event) =>
							update("sort", Number(event.target.value) as ProductSort)
						}
					>
						{sortOptions.map((value) => (
							<option key={value} value={value}>
								{staffTextOrUnknown(catalogProductSort(value))}
							</option>
						))}
					</select>
					<FieldErrorText
						message={fieldErrorAtPath(fieldErrors, "collection.rule_sort")}
					/>
				</label>
			</div>
			<label className="flex min-h-11 items-center gap-3 text-sm">
				<input
					type="checkbox"
					checked={draft.onSale}
					onChange={(event) => update("onSale", event.target.checked)}
				/>
				只顯示特價商品
				<FieldErrorText
					message={fieldErrorAtPath(
						fieldErrors,
						"collection.rule_filter.on_sale",
					)}
				/>
			</label>
		</section>
	);
}

function ManualFields({
	draft,
	fieldErrors,
	products,
	productResults,
	productQuery,
	searching,
	setProductQuery,
	searchProducts,
	addProduct,
	addProductById,
	moveProduct,
	removeProduct,
}: {
	draft: Draft;
	fieldErrors: Record<string, string>;
	products: ProductEntry[];
	productResults: ProductSummary[];
	productQuery: string;
	searching: boolean;
	setProductQuery: (value: string) => void;
	searchProducts: () => void;
	addProduct: (product: ProductSummary) => void;
	addProductById: () => void;
	moveProduct: (index: number, offset: number) => void;
	removeProduct: (id: string) => void;
}) {
	return (
		<section className={cardClass}>
			<div>
				<h2 className="text-lg font-bold">人工商品順序</h2>
				<p className="mt-1 text-sm text-[var(--hk-muted-text)]">
					最多 100 項；上下移動按鈕會決定前台顯示順序。
				</p>
			</div>
			<form
				className="flex flex-wrap gap-2"
				onSubmit={(event) => {
					event.preventDefault();
					searchProducts();
				}}
			>
				<input
					className={`${inputClass} min-w-60 flex-1`}
					value={productQuery}
					onChange={(event) => setProductQuery(event.target.value)}
					placeholder="搜尋商品名稱、分類或 ID"
					aria-label="搜尋商品"
				/>
				<Button type="submit" variant="outline" loading={searching}>
					搜尋商品
				</Button>
			</form>
			{productResults.length > 0 && (
				<ul className="grid gap-2">
					{productResults.map((product) => (
						<li
							key={product.id}
							className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--hk-border)] p-3"
						>
							<span>
								{product.title}{" "}
								<small className="text-[var(--hk-muted-text)]">
									{product.id}
								</small>
							</span>
							<Button
								variant="outline"
								disabled={
									draft.productIds.includes(product.id) ||
									draft.productIds.length >= 100
								}
								onClick={() => addProduct(product)}
							>
								加入
							</Button>
						</li>
					))}
				</ul>
			)}
			<div className="grid gap-2">
				<label className={labelClass}>
					以商品 ID 加入
					<input
						className={inputClass}
						value={productQuery}
						onChange={(event) => setProductQuery(event.target.value)}
					/>
					<span className="text-xs font-normal text-[var(--hk-muted-text)]">
						輸入完整商品 ID 後查詢商品並加入。
					</span>
				</label>
				<Button
					variant="outline"
					loading={searching}
					disabled={!productQuery.trim()}
					onClick={addProductById}
				>
					依 ID 查詢並加入
				</Button>
			</div>
			<FieldErrorText
				message={fieldErrorAtPath(fieldErrors, "collection.product_ids")}
			/>
			<ol className="grid gap-2">
				{products.map((product, index) => (
					<li
						key={product.id}
						className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--hk-border)] p-3"
					>
						<span>
							{index + 1}. {product.title}
						</span>
						<div className="flex flex-wrap gap-2">
							<Button
								variant="outline"
								disabled={index === 0}
								onClick={() => moveProduct(index, -1)}
							>
								上移
							</Button>
							<Button
								variant="outline"
								disabled={index === products.length - 1}
								onClick={() => moveProduct(index, 1)}
							>
								下移
							</Button>
							<Button
								variant="danger"
								onClick={() => removeProduct(product.id)}
							>
								移除
							</Button>
						</div>
					</li>
				))}
			</ol>
			{products.length === 0 && (
				<p className="text-sm text-[var(--hk-muted-text)]">尚未加入商品。</p>
			)}
		</section>
	);
}

export default function CollectionEditor({
	collectionId,
}: {
	collectionId?: string;
}) {
	const router = useRouter();
	const transport = useTransport();
	const client = useMemo(
		() => createClient(CatalogAdminService, transport),
		[transport],
	);
	const publicClient = useMemo(
		() => createClient(CatalogPublicService, transport),
		[transport],
	);
	const { showToast } = useToast();
	const { currencies, error: currenciesError } = useAvailableCurrencies();
	const editing = Boolean(collectionId);
	const [draft, setDraft] = useState<Draft>(emptyDraft);
	const [etag, setEtag] = useState("");
	const [categories, setCategories] = useState<Category[]>([]);
	const [productEntries, setProductEntries] = useState<
		Record<string, ProductEntry>
	>({});
	const [productQuery, setProductQuery] = useState("");
	const [productResults, setProductResults] = useState<ProductSummary[]>([]);
	const [loading, setLoading] = useState(true);
	const [searching, setSearching] = useState(false);
	const [saving, setSaving] = useState(false);
	const [deleting, setDeleting] = useState(false);
	const [confirmDelete, setConfirmDelete] = useState(false);
	const [error, setError] = useState("");
	const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
	const [latest, setLatest] = useState<Collection>();

	const loadProductEntries = useCallback(
		(ids: string[]) =>
			loadManualProductEntries(ids, async (productId) => {
				const response = await client.getProduct({ productId });
				return response.product
					? { id: response.product.id, title: response.product.title }
					: undefined;
			}),
		[client],
	);

	const loadCollection = useCallback(async () => {
		if (!collectionId) return;
		const response = await client.getCollection({ collectionId });
		if (!response.collection) return;
		setEtag(response.collection.etag);
		setDraft(draftFromCollection(response.collection));
		setProductEntries(await loadProductEntries(response.collection.productIds));
	}, [client, collectionId, loadProductEntries]);

	const load = useCallback(async () => {
		setLoading(true);
		setError("");
		try {
			const [categoryResponse] = await Promise.all([
				publicClient.listCategories({}),
				loadCollection(),
			]);
			setCategories(categoryResponse.categories);
		} catch (caught) {
			setError(errorMessage(caught));
		} finally {
			setLoading(false);
		}
	}, [loadCollection, publicClient]);

	useEffect(() => {
		void load();
	}, [load]);

	const update = <K extends keyof Draft>(key: K, value: Draft[K]) => {
		setDraft((current) => ({ ...current, [key]: value }));
		setFieldErrors({});
	};

	const searchProducts = async () => {
		setSearching(true);
		setError("");
		try {
			const response = await client.listProducts({
				query: productQuery.trim(),
				pageSize: 20,
			});
			setProductResults(response.products);
		} catch (caught) {
			setError(errorMessage(caught));
		} finally {
			setSearching(false);
		}
	};

	const addProduct = (product: ProductSummary) => {
		if (draft.productIds.includes(product.id) || draft.productIds.length >= 100)
			return;
		update("productIds", [...draft.productIds, product.id]);
		setProductEntries((current) => ({
			...current,
			[product.id]: { id: product.id, title: product.title },
		}));
	};

	const addProductById = async () => {
		const productId = productQuery.trim();
		if (
			!productId ||
			draft.productIds.includes(productId) ||
			draft.productIds.length >= 100
		)
			return;
		setSearching(true);
		setError("");
		try {
			const response = await client.getProduct({ productId });
			const product = response.product;
			if (!product)
				throw new ConnectError(
					defaultErrorTextZhTW(Code.NotFound),
					Code.NotFound,
				);
			update("productIds", [...draft.productIds, product.id]);
			setProductEntries((current) => ({
				...current,
				[product.id]: {
					id: product.id,
					title: product.title,
				},
			}));
		} catch (caught) {
			const failure = collectionSubmitError(
				caught,
				defaultErrorTextZhTW,
				CatalogAdminService.method.getProduct,
				true,
			);
			if (failure.kind === "fields") {
				setFieldErrors(failure.fields);
				setError("");
			} else {
				setError(
					failure.kind === "message" ? failure.message : errorMessage(caught),
				);
			}
		} finally {
			setSearching(false);
		}
	};

	const moveProduct = (index: number, offset: number) => {
		update("productIds", moveProductId(draft.productIds, index, offset));
	};

	const removeProduct = (id: string) => {
		update(
			"productIds",
			draft.productIds.filter((productId) => productId !== id),
		);
	};

	const toggleCategory = (id: string) => {
		update(
			"categoryIds",
			draft.categoryIds.includes(id)
				? draft.categoryIds.filter((categoryId) => categoryId !== id)
				: [...draft.categoryIds, id],
		);
	};

	const makeInput = () =>
		create(CollectionInputSchema, {
			kind: draft.kind,
			name: draft.name.trim(),
			ruleFilter:
				draft.kind === CollectionKind.RULE
					? collectionRuleFilter(
							draft,
							draft.currency ??
								chosenCurrency(currencies, draft.pickedCurrency),
						)
					: undefined,
			ruleSort:
				draft.kind === CollectionKind.RULE
					? draft.sort
					: ProductSort.UNSPECIFIED,
			productIds: draft.kind === CollectionKind.MANUAL ? draft.productIds : [],
		});

	const search = useSearchTexts();

	const save = async (overwrite = false) => {
		if (search.block("collection-stores")) return;
		setSaving(true);
		setError("");
		setFieldErrors({});
		const method = editing
			? CatalogAdminService.method.updateCollection
			: CatalogAdminService.method.createCollection;
		try {
			const collection = makeInput();
			if (editing && collectionId) {
				await client.updateCollection(
					collectionUpdateRequest(
						collectionId,
						overwrite && latest ? latest.etag : etag,
						collection,
					),
				);
			} else {
				await client.createCollection({ collection });
			}
			showToast(editing ? "集合已儲存" : "集合已建立");
			router.push("/admin/collections");
		} catch (caught) {
			if (caught instanceof CollectionPriceFormatError) {
				setFieldErrors({
					[caught.field]: defaultErrorTextZhTW(Code.InvalidArgument),
				});
				setError("");
				return;
			}
			if (caught instanceof MoneyError) {
				setError(
					currenciesError ? errorMessage(currenciesError) : "請選擇價格幣別",
				);
				return;
			}
			await handleSubmitFailure(
				collectionSubmitError(
					caught,
					defaultErrorTextZhTW,
					method,
					draft.kind === CollectionKind.MANUAL,
				),
				{
					onConflict: async () => {
						if (!collectionId) return;
						try {
							const response = await client.getCollection({ collectionId });
							setLatest(response.collection);
							showToast("集合已變更，已載入目前版本供比對", "warning");
						} catch (reloadError) {
							setError(errorMessage(reloadError));
						}
					},
					onFields: (fields) => {
						setFieldErrors(fields);
						setError("");
					},
					onMessage: setError,
				},
			);
		} finally {
			setSaving(false);
		}
	};

	const deleteCollection = async () => {
		if (!collectionId) return;
		setDeleting(true);
		try {
			await client.deleteCollection(
				collectionDeleteRequest(collectionId, etag),
			);
			showToast("集合已刪除");
			router.push("/admin/collections");
		} catch (caught) {
			const failure = submitError(
				caught,
				defaultErrorTextZhTW,
				CatalogAdminService.method.deleteCollection,
			);
			if (failure.kind === "conflict") {
				await load();
				showToast("集合已變更，已重新載入目前版本", "warning");
			} else {
				setError(
					failure.kind === "fields"
						? (failure.message ?? errorMessage(caught))
						: failure.message,
				);
			}
		} finally {
			setDeleting(false);
		}
	};

	const mode = draft.kind === CollectionKind.RULE ? "rule" : "manual";
	if (loading)
		return (
			<p role="status" className="p-6 text-[var(--hk-muted-text)]">
				載入中…
			</p>
		);
	const products = manualProductRows(draft.productIds, productEntries);
	if (error && editing && !etag)
		return (
			<div className="grid gap-4 p-6">
				<p role="alert">{error}</p>
				<Button variant="outline" onClick={() => void load()}>
					重新載入
				</Button>
			</div>
		);

	return (
		<div className="mx-auto grid max-w-5xl gap-5 p-5 text-[var(--hk-ink)]">
			<header className="flex flex-wrap items-center justify-between gap-3">
				<div>
					<h1 className="text-2xl font-bold">
						{editing ? "編輯商品集合" : "新增商品集合"}
					</h1>
					<p className="mt-1 text-sm text-[var(--hk-muted-text)]">
						設定商品集合名稱、篩選條件或人工排序。
					</p>
				</div>
				<Link
					className="min-h-11 rounded-[var(--admin-radius-control)] border border-[var(--hk-border)] px-4 py-3 text-sm"
					href="/admin/collections"
				>
					返回集合列表
				</Link>
			</header>
			{latest && (
				<VersionConflictNotice
					title="集合版本已更新"
					onOverwrite={() => void save(true)}
					onUseLatest={async () => {
						try {
							const entries = await loadProductEntries(latest.productIds);
							setDraft(draftFromCollection(latest));
							setProductEntries(entries);
							setEtag(latest.etag);
							setLatest(undefined);
						} catch (caught) {
							setError(errorMessage(caught));
						}
					}}
					busy={saving}
				>
					<dt>目前名稱</dt>
					<dd>{latest.name}</dd>
					<dt>目前種類</dt>
					<dd>{staffTextOrUnknown(adminCatalogCollectionKind(latest.kind))}</dd>
				</VersionConflictNotice>
			)}
			{error && (
				<p
					role="alert"
					className="rounded-lg border border-[var(--admin-danger)] bg-[var(--admin-danger-soft)] p-3 text-[var(--admin-danger)]"
				>
					{error}
				</p>
			)}
			<section className={cardClass}>
				<label className={labelClass}>
					集合名稱
					<input
						className={inputClass}
						maxLength={100}
						value={draft.name}
						onChange={(event) => update("name", event.target.value)}
						aria-invalid={Boolean(
							fieldErrorAtPath(fieldErrors, "collection.name"),
						)}
					/>
					<FieldErrorText
						message={fieldErrorAtPath(fieldErrors, "collection.name")}
					/>
				</label>
				<label className={labelClass}>
					集合種類
					<select
						className={inputClass}
						value={draft.kind}
						disabled={editing}
						onChange={(event) =>
							update("kind", Number(event.target.value) as CollectionKind)
						}
					>
						<option value={CollectionKind.RULE}>
							{staffTextOrUnknown(
								adminCatalogCollectionKind(CollectionKind.RULE),
							)}
						</option>
						<option value={CollectionKind.MANUAL}>
							{staffTextOrUnknown(
								adminCatalogCollectionKind(CollectionKind.MANUAL),
							)}
						</option>
					</select>
				</label>
			</section>
			{mode === "rule" ? (
				<RuleFields
					draft={draft}
					fieldErrors={fieldErrors}
					categories={categories}
					currencies={currencies}
					update={update}
					search={search}
					toggleCategory={toggleCategory}
				/>
			) : (
				<ManualFields
					draft={draft}
					fieldErrors={fieldErrors}
					products={products}
					productResults={productResults}
					productQuery={productQuery}
					searching={searching}
					setProductQuery={setProductQuery}
					searchProducts={() => void searchProducts()}
					addProduct={addProduct}
					addProductById={() => void addProductById()}
					moveProduct={moveProduct}
					removeProduct={removeProduct}
				/>
			)}
			<footer className="flex flex-wrap justify-end gap-3">
				{editing && (
					<Button
						variant="danger"
						loading={deleting}
						onClick={() => setConfirmDelete(true)}
					>
						刪除集合
					</Button>
				)}
				<Button
					loading={saving}
					disabled={
						loading ||
						!draft.name.trim() ||
						(mode === "manual" && draft.productIds.length > 100)
					}
					onClick={() => void save()}
				>
					{editing ? "儲存變更" : "建立集合"}
				</Button>
			</footer>
			{confirmDelete && (
				<Dialog
					title="刪除商品集合"
					tone="warning"
					onClose={() => setConfirmDelete(false)}
					busy={deleting}
					footer={
						<>
							<Button
								variant="outline"
								disabled={deleting}
								onClick={() => setConfirmDelete(false)}
							>
								取消
							</Button>
							<Button
								variant="danger"
								loading={deleting}
								onClick={() => void deleteCollection()}
							>
								確認刪除
							</Button>
						</>
					}
				>
					<p>
						確定刪除「{draft.name}」？首頁版面仍引用這個集合時，版面將無法儲存。
					</p>
				</Dialog>
			)}
		</div>
	);
}
