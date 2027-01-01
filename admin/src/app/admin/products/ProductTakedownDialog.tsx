"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import type { CreateMeasureRequestSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import ContentTakedownFormDialog from "@/app/admin/posts/ContentTakedownFormDialog";
import { productTakedownKind } from "@/app/admin/posts/post-actions";
import { StoreReference } from "@/components/reference/Reference";

interface Product {
	id: string;
	name: string;
	storeId: string;
	storeName?: string;
}

interface Props {
	product: Product;
	onClose: () => void;
	onConfirm: (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
	) => Promise<void>;
}

export default function ProductTakedownDialog({
	product,
	onClose,
	onConfirm,
}: Props) {
	return (
		<ContentTakedownFormDialog
			target={product}
			kind={productTakedownKind()}
			title="下架商品"
			description={
				<>
					商品 {product.name}（店家{" "}
					<StoreReference
						id={product.storeId}
						name={product.storeName}
						href={null}
					/>
					）會以內容下架措施下架，買家看不到也不能購買；賣家可以申覆。
				</>
			}
			failureMessage="下架失敗，商品狀態沒有變動；請確認網路狀態後再試一次。"
			onClose={onClose}
			onConfirm={onConfirm}
		/>
	);
}
