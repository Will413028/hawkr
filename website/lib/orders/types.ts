export type OrderStatus =
	| "pending_payment"
	| "paid"
	| "preparing"
	| "shipping"
	| "delivered"
	| "completed"
	| "cancelled"
	| "refunded"
	| "after_sale"
	| string;

export interface OrderItem {
	orderItemId: number | string;
	productId: number | string;
	skuId: string;
	name: string;
	specName?: string;
	image?: string;
	price: string;
	quantity: number | string;
	subtotal?: string;
	reviewed?: boolean;
}

export interface OrderShipping {
	receiverName?: string;
	receiverPhone?: string;
	address?: string;
	city?: string;
	district?: string;
	method?: string;
	deliveredAt?: number | null;

	shipmentStatus?: string;
}

export interface OrderPayment {
	tradeNo?: string;
	method?: string;
	status?: string;
	paidAt?: number | null;
	amount?: string;
}

export interface OrderReview {
	rating: number;

	content?: string;

	imageUrls?: string[];

	createdAt?: string;
}

export interface Order {
	orderNo: string;

	storeId: string;

	storeCode?: string;
	sellerName?: string;
	sellerLogo?: string;

	buyerName?: string;
	buyerAvatar?: string;

	buyerId?: string;
	status: OrderStatus;
	totalActualAmount: string;
	totalOriginalAmount?: string;
	shippingFee?: string;
	discount?: string;

	platformFee?: string;

	sellerNetAmount?: string;
	createdAt: number;
	paidAt?: number | null;

	paymentDeadline?: number | null;

	autoCancelAt?: number | null;

	autoCompleteAt?: number | null;

	countdownPausedAt?: number | null;

	cancelReason?: string;

	cancelByRole?: string;

	cancelRemark?: string;
	items: OrderItem[];
	shipping?: OrderShipping;
	payment?: OrderPayment;

	canCancel?: never;
	canConfirm?: boolean;
	canReview?: boolean;
	canRefund?: boolean;

	isReviewed?: boolean;

	review?: OrderReview | null;
}
