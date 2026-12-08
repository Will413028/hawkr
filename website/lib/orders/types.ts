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

export function canWriteOrderReview(order: Order): boolean {
	if (!order.canReview) return false;
	if (order.isReviewed || order.review) return false;
	return !order.items.some((item) => item.reviewed === true);
}

export interface OrderListResult {
	records: Order[];
	page: number;
	pageSize: number;
	total: number;
}

export interface CreateOrderItemInput {
	skuId: string;
	quantity: number;
	priceValue?: number;
}

export type PaymentClientType = "WEB_BROWSER" | "MOBILE_APP";

export interface CreateOrderInput {
	checkoutId: string;

	storeId: string;
	items: CreateOrderItemInput[];
	totalActualAmount: number;
	totalOriginalAmount: number;
	addressId: number;
	shippingMethod?: string;
	paymentType?: string;
	couponCode?: string;
	usePoints?: number;
	note?: string;
	clientType?: PaymentClientType;
}

export interface CreateOrderResult {
	orderNo: string;
	tradeNo?: string;
	redirectUrl?: string;
	uppFormData?: Record<string, string>;
}

export const STATUS_LABEL: Record<string, string> = {
	pending_payment: "待付款",
	paid: "已付款",
	preparing: "待出貨",
	shipping: "運送中",
	waiting_pickup: "待取貨",
	shipping_abnormal: "配送異常",
	delivered: "已送達",
	completed: "已完成",
	partially_refunded: "部分退款",
	refunded: "已退款",
	cancelled: "已取消",
	after_sale: "退換貨中",
};
