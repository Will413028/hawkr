import { Suspense } from "react";
import RouteLoadingSkeleton from "@/components/shared/RouteLoadingSkeleton";
import { ProductDetailPage } from "@/features/product";
import ProductModal from "@/features/product/components/ProductModal";

interface Props {
	params: Promise<{ id: string }>;
}

export default function InterceptedProductModalPage({ params }: Props) {
	return (
		<Suspense fallback={null}>
			<ProductModal>
				<Suspense
					fallback={<RouteLoadingSkeleton page variant="product-detail" />}
				>
					<InterceptedProductModalContent params={params} />
				</Suspense>
			</ProductModal>
		</Suspense>
	);
}

async function InterceptedProductModalContent({ params }: Props) {
	const { id } = await params;
	return <ProductDetailPage productId={id} />;
}
