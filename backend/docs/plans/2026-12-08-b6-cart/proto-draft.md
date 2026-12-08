# B6 cart 契約草稿

B6-1 寫成、B6-3 與 handler 同一次放進 `api/hawkr/cart/v1alpha1/cart.proto`（`TestEveryServiceInTheContractIsMounted` 要求 `api/` 的每個 service 都已掛載）。錯誤原因、`ProductSummary.single_sku_id` 已在 B6-1 進契約。

```proto
syntax = "proto3";

// cart 模組給登入買家的購物車：記錄買家要買哪些規格（SKU）、各幾件。價格、名稱、圖片、庫存與能不能買每次讀取時即時向商品目錄查，
// 購物車不存快照，也不鎖定；結帳時扣庫存、建立訂單與移除已購買的列由訂單在同一個 transaction 完成。
//
// 每位買家的購物車最多 100 列，每列數量 1–99。ID 是不透明的字串，client 不解析、不轉數字（ADR 2026-09-25-row-identity-by-data-kind D5）。
// 金額是新台幣元的整數。設計決定見 ADR 2026-12-08-cart-b6-design。
package hawkr.cart.v1alpha1;

import "google/api/field_behavior.proto";
import "google/rpc/error_details.proto";
import "hawkr/common/v1alpha1/image.proto";
import "hawkr/common/v1alpha1/store_card.proto";

// CartAppService 是呼叫者（買家）的購物車。
service CartAppService {
  // GetCart 讀呼叫者的購物車，依店家分組，每列帶即時的商品資料與能不能買。selected_sku_ids 是 client 勾選要結帳的列，
  // 用來算每家店的勾選小計與運費預覽；不在購物車裡的 SKU 忽略。勾選清單可能超過網址長度，所以以 POST 呼叫（IDEMPOTENT）。
  rpc GetCart(GetCartRequest) returns (GetCartResponse) {
    option idempotency_level = IDEMPOTENT;
  }

  // AddCartItem 把規格加入購物車；已經在購物車裡就把數量加上去。加總不是冪等，client 不自動重送。
  // SKU 不存在回 not_found；數量不在 1–99 回 invalid_argument；加總後超過 99 回 failed_precondition（不帶 reason）；
  // 購物車已有 100 列而且是新的規格回 failed_precondition 與 CART_LINE_LIMIT_REACHED；商品買家看不到或不能買回 failed_precondition 與
  // PRODUCT_NOT_PURCHASABLE；庫存不夠（含 0）回 failed_precondition 與 INSUFFICIENT_STOCK；
  // 呼叫者自己店的商品回 failed_precondition（不帶 reason）。
  rpc AddCartItem(AddCartItemRequest) returns (AddCartItemResponse);

  // UpdateCartItemQuantity 把購物車裡一列的數量設成指定值。列不存在回 not_found；數量不在 1–99 回 invalid_argument；
  // 能不能買與庫存的錯誤同 AddCartItem。移除用 RemoveCartItems，數量 0 不代表移除。
  rpc UpdateCartItemQuantity(UpdateCartItemQuantityRequest) returns (UpdateCartItemQuantityResponse) {
    option idempotency_level = IDEMPOTENT;
  }

  // RemoveCartItems 從購物車移除指定的規格；不在購物車裡的忽略。sku_ids 至少 1 個。
  rpc RemoveCartItems(RemoveCartItemsRequest) returns (RemoveCartItemsResponse) {
    option idempotency_level = IDEMPOTENT;
  }
}

message GetCartRequest {
  // client 勾選要結帳的規格，最多 100 個。
  repeated string selected_sku_ids = 1;
}

message GetCartResponse {
  Cart cart = 1;
}

message AddCartItemRequest {
  string sku_id = 1 [(google.api.field_behavior) = REQUIRED];
  // 要加入的件數，1–99。
  int32 quantity = 2 [(google.api.field_behavior) = REQUIRED];
}

message AddCartItemResponse {
  Cart cart = 1;
}

message UpdateCartItemQuantityRequest {
  string sku_id = 1 [(google.api.field_behavior) = REQUIRED];
  // 新的件數，1–99。
  int32 quantity = 2 [(google.api.field_behavior) = REQUIRED];
}

message UpdateCartItemQuantityResponse {
  Cart cart = 1;
}

message RemoveCartItemsRequest {
  // 1–100 個。
  repeated string sku_ids = 1 [(google.api.field_behavior) = REQUIRED];
}

message RemoveCartItemsResponse {
  Cart cart = 1;
}

// Cart 是呼叫者的整個購物車。寫入方法回傳寫入後的購物車，勾選視為空。
message Cart {
  // 依店家分組，組內依加入時間由舊到新；組的順序依組內最早加入的列。
  repeated CartStoreGroup groups = 1 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 所有列的數量總和（購物車圖示的數字）。
  int32 total_quantity = 2 [(google.api.field_behavior) = OUTPUT_ONLY];
}

// CartStoreGroup 是購物車裡同一家店的列。
message CartStoreGroup {
  // 店家卡片讀不到時不設。
  hawkr.common.v1alpha1.StoreCard store = 1 [(google.api.field_behavior) = OUTPUT_ONLY];
  repeated CartLine lines = 2 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 勾選而且能買的列的售價乘數量總和。
  int64 selected_subtotal = 3 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 依勾選小計算的運費預覽；這家店沒有勾選能買的列時不設。實際運費在結帳時決定。
  ShippingFeePreview shipping_fee_preview = 4 [(google.api.field_behavior) = OUTPUT_ONLY];
}

// ShippingFeePreview 是一家店依勾選小計算的運費。
message ShippingFeePreview {
  oneof fee {
    // 運費金額；達免運門檻時是 0。
    int64 amount = 1;
    // 店家還沒有設定運費，無法預覽（不是免運）。
    bool not_configured = 2;
  }
}

// CartLine 是購物車的一列（一個規格）。商品資料是讀取當下的值。
message CartLine {
  string sku_id = 1 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 商品讀不到（規格已不存在）時是空字串。
  string product_id = 2 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 商品標題；讀不到時是空字串。
  string title = 3 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 規格的選項值，依商品的選項軸順序；單一規格商品是空。
  repeated string option_values = 4 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 商品主圖；沒有圖不設。
  hawkr.common.v1alpha1.Image image = 5 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 售價；讀不到時不設。
  optional int64 price = 6 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 原價（劃線價）；沒有設不設。
  optional int64 compare_at_price = 7 [(google.api.field_behavior) = OUTPUT_ONLY];
  int32 quantity = 8 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 現在能買的件數上限（庫存）；商品不能買時是 0。
  int32 available_quantity = 9 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 這一列現在不能以 quantity 件結帳的原因；能買時不設。
  CartLineUnavailability unavailability = 10 [(google.api.field_behavior) = OUTPUT_ONLY];
}

// CartLineUnavailability 說明購物車一列為什麼現在不能結帳。
message CartLineUnavailability {
  // 原因，給 client 依原因分支用（例如庫存不足時提示調整數量）。伺服器一律設，不會是 UNSPECIFIED。
  CartLineUnavailableReason reason = 1 [(google.api.field_behavior) = OUTPUT_ONLY];
  // 給使用者看的完整一句話（locale 是實際用的語系），有主詞、不含 client 的畫面或選單名稱；client 直接顯示，不另建原因對照表，沒有 message 時才顯示通用文字。
  google.rpc.LocalizedMessage message = 2 [(google.api.field_behavior) = OUTPUT_ONLY];
}

// CartLineUnavailableReason 是購物車一列不能結帳的原因（CartLineUnavailability.reason）。client 用它分支，不用它組顯示文字。
enum CartLineUnavailableReason {
  CART_LINE_UNAVAILABLE_REASON_UNSPECIFIED = 0;
  // 買家看不到或不能買：商品下架、刪除、被平台下架、待審，店家不可曝光，或規格已不存在。
  CART_LINE_UNAVAILABLE_REASON_NOT_PURCHASABLE = 1;
  // 庫存為 0。
  CART_LINE_UNAVAILABLE_REASON_OUT_OF_STOCK = 2;
  // 有庫存但少於這一列的數量；available_quantity 是能買的件數。
  CART_LINE_UNAVAILABLE_REASON_INSUFFICIENT_STOCK = 3;
}
```
