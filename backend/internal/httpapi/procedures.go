package httpapi

import (
	commonv1alpha1 "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

type resource string

const (
	resourceAddress              resource = "address"
	resourceAfterSale            resource = "after_sale"
	resourceAfterSaleEvidence    resource = "after_sale_evidence"
	resourceAgentRun             resource = "agent_run"
	resourceAssistantSession     resource = "assistant_session"
	resourceAssistantTurn        resource = "assistant_turn"
	resourceBusinessRegistration resource = "business_registration"
	resourceBuyer                resource = "buyer"
	resourceCampaign             resource = "campaign"
	resourceCandidate            resource = "candidate"
	resourceCandidateSet         resource = "candidate_set"
	resourceCategory             resource = "category"
	resourceCollection           resource = "collection"
	resourceComment              resource = "comment"
	resourceConversation         resource = "conversation"
	resourceDelegationSession    resource = "delegation_session"
	resourceDeviceToken          resource = "device_token"
	resourceEnforcement          resource = "enforcement"
	resourceForumEntry           resource = "forum_entry"
	resourceInboxItem            resource = "inbox_item"
	resourceInquiry              resource = "inquiry"
	resourceInterrupt            resource = "interrupt"
	resourceKYCApplication       resource = "kyc_application"
	resourceKYCDocument          resource = "kyc_document"
	resourceLoginIdentity        resource = "login_identity"
	resourceMeasure              resource = "measure"
	resourceMediaAsset           resource = "media_asset"
	resourceMediaUpload          resource = "media_upload"
	resourceMessage              resource = "message"
	resourceNotReceivedReport    resource = "not_received_report"
	resourceOrder                resource = "order"
	resourceOrderItem            resource = "order_item"
	resourcePost                 resource = "post"
	resourceProcurementRequest   resource = "procurement_request"
	resourceProduct              resource = "product"
	resourceQuestionOption       resource = "question_option"
	resourceReferenceImage       resource = "reference_image"
	resourceReport               resource = "report"
	resourceRequestRevision      resource = "request_revision"
	resourceReturnRequest        resource = "return_request"
	resourceReview               resource = "review"
	resourceRFQApproval          resource = "rfq_approval"
	resourceRFQPublication       resource = "rfq_publication"
	resourceSellerResponse       resource = "seller_response"
	resourceSession              resource = "session"
	resourceShipmentTrackingNo   resource = "shipment_tracking_no"
	resourceShippingOption       resource = "shipping_option"
	resourceShippingProfile      resource = "shipping_profile"
	resourceSKU                  resource = "sku"
	resourceStore                resource = "store"
	resourceTag                  resource = "tag"
	resourceUploadChunk          resource = "upload_chunk"
	resourceVoucher              resource = "voucher"
)

var resources = []resource{
	resourceAddress,
	resourceAfterSale,
	resourceAfterSaleEvidence,
	resourceAgentRun,
	resourceAssistantSession,
	resourceAssistantTurn,
	resourceBusinessRegistration,
	resourceBuyer,
	resourceCampaign,
	resourceCandidate,
	resourceCandidateSet,
	resourceCategory,
	resourceCollection,
	resourceComment,
	resourceConversation,
	resourceDelegationSession,
	resourceDeviceToken,
	resourceEnforcement,
	resourceForumEntry,
	resourceInboxItem,
	resourceInquiry,
	resourceInterrupt,
	resourceKYCApplication,
	resourceKYCDocument,
	resourceLoginIdentity,
	resourceMeasure,
	resourceMediaAsset,
	resourceMediaUpload,
	resourceMessage,
	resourceNotReceivedReport,
	resourceOrder,
	resourceOrderItem,
	resourcePost,
	resourceProcurementRequest,
	resourceProduct,
	resourceQuestionOption,
	resourceReferenceImage,
	resourceReport,
	resourceRequestRevision,
	resourceReturnRequest,
	resourceReview,
	resourceRFQApproval,
	resourceRFQPublication,
	resourceSellerResponse,
	resourceSession,
	resourceShipmentTrackingNo,
	resourceShippingOption,
	resourceShippingProfile,
	resourceSKU,
	resourceStore,
	resourceTag,
	resourceUploadChunk,
	resourceVoucher,
}

var reportSubjects = subjects{
	commonv1alpha1.SubjectKind_SUBJECT_KIND_POST:         {resourcePost, relationPublic, refusalByState},
	commonv1alpha1.SubjectKind_SUBJECT_KIND_COMMENT:      {resourceComment, relationPublic, refusalByState},
	commonv1alpha1.SubjectKind_SUBJECT_KIND_FORUM_ENTRY:  {resourceForumEntry, relationPublic, refusalByState},
	commonv1alpha1.SubjectKind_SUBJECT_KIND_CHAT_MESSAGE: {resourceMessage, relationParticipant, refusalNotFound},
	commonv1alpha1.SubjectKind_SUBJECT_KIND_REVIEW_REPLY: {resourceReview, relationPublic, refusalByState},
	commonv1alpha1.SubjectKind_SUBJECT_KIND_PRODUCT:      {resourceProduct, relationPublic, refusalByState},
	commonv1alpha1.SubjectKind_SUBJECT_KIND_REVIEW:       {resourceReview, relationPublic, refusalByState},
	commonv1alpha1.SubjectKind_SUBJECT_KIND_BUYER:        {resourceBuyer, relationPublic, refusalByState},
	commonv1alpha1.SubjectKind_SUBJECT_KIND_STORE:        {resourceStore, relationPublic, refusalByState},
}

var customerProcedures = map[string]procedure{
	"/hawkr.assistant.v1alpha1.AssistantAppService/GetLatestAssistantSession": {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.assistant.v1alpha1.AssistantAppService/SendAssistantMessage":      {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"session_id": {resourceAssistantSession, relationOwned, refusalNotFound}}},
	"/hawkr.assistant.v1alpha1.AssistantAppService/WatchAssistantTurn":        {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"turn_id": {resourceAssistantTurn, relationOwned, refusalNotFound}}},

	"/hawkr.buyer.v1alpha1.BuyerAppService/AddFavorite":               {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"product_id": {resourceProduct, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/BatchCheckFavorites":       {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"product_ids": {resourceProduct, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/BatchCheckFollows":         {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"store_ids": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/BlockAuthor":               {effect: EffectSelfService, identities: rpc.CallerBuyer, fields: fields{"comment_id": {resourceComment, relationPublic, refusalByState}, "forum_entry_id": {resourceForumEntry, relationPublic, refusalByState}, "message_id": {resourceMessage, relationParticipant, refusalNotFound}, "review_id": {resourceReview, relationPublic, refusalByState}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/BlockStore":                {effect: EffectSelfService, identities: rpc.CallerBuyer, fields: fields{"store_id": {resourceStore, relationPublic, refusalByState}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/CheckFavorite":             {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"product_id": {resourceProduct, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/CheckFollow":               {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ClearVisits":               {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/CreateAddress":             {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"address.id": {resourceAddress, relationServerIgnored, refusalNone}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/DeleteAddress":             {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"id": {resourceAddress, relationOwned, refusalNotFound}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/FollowStore":               {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"store_id": {resourceStore, relationPublic, refusalByState}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/GetAddress":                {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"id": {resourceAddress, relationOwned, refusalNotFound}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/GetProfile":                {effect: EffectRead, identities: rpc.CallerAccount},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListAddresses":             {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListBlockedBuyers":         {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListBlockedStores":         {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListFavorites":             {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListFollowedStoreProducts": {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListFollows":               {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListMemberCards":           {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListRestockSubscriptions":  {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListSpendingRecords":       {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"store_id": {resourceStore, relationCounterparty, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListVisits":                {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.buyer.v1alpha1.BuyerAppService/RecordVisit":               {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"product_id": {resourceProduct, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/RemoveFavorite":            {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"product_id": {resourceProduct, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/SubscribeRestock":          {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"product_id": {resourceProduct, relationPublic, refusalByState}, "sku_id": {resourceSKU, relationPublic, refusalByState}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/UnblockBuyer":              {effect: EffectSelfService, identities: rpc.CallerBuyer, fields: fields{"buyer_id": {resourceBuyer, relationCounterparty, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/UnblockStore":              {effect: EffectSelfService, identities: rpc.CallerBuyer, fields: fields{"store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/UnfollowStore":             {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/UnsubscribeRestock":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"sku_id": {resourceSKU, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/UpdateAddress":             {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"address.id": {resourceAddress, relationOwned, refusalNotFound}}},
	"/hawkr.buyer.v1alpha1.BuyerAppService/UpdateProfile":             {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"profile.avatar_staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "profile.id": {resourceBuyer, relationServerIgnored, refusalNone}}},

	"/hawkr.cart.v1alpha1.CartAppService/AddCartItem":            {effect: EffectWrite, restriction: restrictedBuyerBlocked, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"sku_id": {resourceSKU, relationPublic, refusalByState}}},
	"/hawkr.cart.v1alpha1.CartAppService/GetCart":                {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"selected_sku_ids": {resourceSKU, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.cart.v1alpha1.CartAppService/RemoveCartItems":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"sku_ids": {resourceSKU, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.cart.v1alpha1.CartAppService/SetShippingSelection":   {effect: EffectWrite, restriction: restrictedBuyerBlocked, identities: rpc.CallerBuyer, fields: fields{"option_handle": {resourceShippingOption, relationPublic, refusalByState}, "selected_sku_ids": {resourceSKU, relationPublic, refusalSilentlyIgnored}, "store_id": {resourceStore, relationPublic, refusalNotFound}}},
	"/hawkr.cart.v1alpha1.CartAppService/UpdateCartItemQuantity": {effect: EffectWrite, restriction: restrictedBuyerBlocked, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"sku_id": {resourceSKU, relationPublic, refusalNotFound}}},

	"/hawkr.catalog.v1alpha1.CatalogPublicService/GetProduct":              {effect: EffectRead, fields: fields{"product_id": {resourceProduct, relationPublic, refusalByState}}},
	"/hawkr.catalog.v1alpha1.CatalogPublicService/GetProductFilterOptions": {effect: EffectRead, fields: fields{"filter.category_ids": {resourceCategory, relationPublic, refusalSilentlyIgnored}, "filter.store_ids": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.catalog.v1alpha1.CatalogPublicService/ListCategories":          {effect: EffectRead},
	"/hawkr.catalog.v1alpha1.CatalogPublicService/ListCollectionProducts":  {effect: EffectRead, fields: fields{"collection_id": {resourceCollection, relationPublic, refusalNotFound}}},
	"/hawkr.catalog.v1alpha1.CatalogPublicService/SearchProducts":          {effect: EffectRead, fields: fields{"filter.category_ids": {resourceCategory, relationPublic, refusalSilentlyIgnored}, "filter.store_ids": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.catalog.v1alpha1.CatalogPublicService/SuggestHashtags":         {effect: EffectRead},
	"/hawkr.catalog.v1alpha1.CatalogPublicService/SuggestProductNames":     {effect: EffectRead},
	"/hawkr.catalog.v1alpha1.CatalogPublicService/SuggestTrendingHashtags": {effect: EffectRead},

	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/AdjustStock":          {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"sku_id": {resourceSKU, relationOwned, refusalNotFound}}},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/BatchArchiveProducts": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"items.product_id": {resourceProduct, relationOwned, refusalNotFound}}},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/CountMyProducts":      {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/CreateProduct":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"product.category_id": {resourceCategory, relationPublic, refusalByState}, "product.description.image.asset_id": {resourceMediaAsset, relationNeverAccepted, refusalInvalidReference}, "product.description.image.staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "product.gallery.asset_id": {resourceMediaAsset, relationNeverAccepted, refusalInvalidReference}, "product.gallery.staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "product.shipping_profile_id": {resourceShippingProfile, relationOwned, refusalInvalidReference}}},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/DeleteProduct":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"product_id": {resourceProduct, relationOwned, refusalNotFound}}},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/GetMyProduct":         {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"product_id": {resourceProduct, relationOwned, refusalNotFound}}},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/ListMyProducts":       {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/SetProductStatus":     {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"product_id": {resourceProduct, relationOwned, refusalNotFound}}},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/SetStock":             {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"sku_id": {resourceSKU, relationOwned, refusalNotFound}}},
	"/hawkr.catalog.v1alpha1.SellerCatalogAppService/UpdateProduct":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"product.category_id": {resourceCategory, relationPublic, refusalByState}, "product.description.image.asset_id": {resourceMediaAsset, relationOwned, refusalInvalidReference}, "product.description.image.staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "product.gallery.asset_id": {resourceMediaAsset, relationOwned, refusalInvalidReference}, "product.gallery.staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "product.shipping_profile_id": {resourceShippingProfile, relationOwned, refusalInvalidReference}, "product_id": {resourceProduct, relationOwned, refusalNotFound}}},

	"/hawkr.chat.v1alpha1.ChatAppService/GetPresence":                 {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"conversation_ids": {resourceConversation, relationParticipant, refusalNotFound}}},
	"/hawkr.chat.v1alpha1.ChatAppService/GetStoreConversationByBuyer": {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"buyer_id": {resourceBuyer, relationCounterparty, refusalNotFound}}},
	"/hawkr.chat.v1alpha1.ChatAppService/GetStorePresence":            {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"conversation_ids": {resourceConversation, relationParticipant, refusalNotFound}}},
	"/hawkr.chat.v1alpha1.ChatAppService/GetStoreUnreadCount":         {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/GetUnreadCount":              {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/ListConversations":           {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/ListMessages":                {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"conversation_id": {resourceConversation, relationParticipant, refusalNotFound}}},
	"/hawkr.chat.v1alpha1.ChatAppService/ListStoreConversations":      {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/MarkAllRead":                 {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer},
	"/hawkr.chat.v1alpha1.ChatAppService/MarkAllStoreRead":            {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore},
	"/hawkr.chat.v1alpha1.ChatAppService/MarkConversationRead":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"conversation_id": {resourceConversation, relationParticipant, refusalNotFound}}},
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessage":                 {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"content.image_staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "conversation_id": {resourceConversation, relationParticipant, refusalNotFound}}},
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToBuyer":          {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"buyer_id": {resourceBuyer, relationPublic, refusalByState}, "content.image_staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}}},
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToStore":          {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer, fields: fields{"content.image_staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "store_id": {resourceStore, relationPublic, refusalByState}}},
	"/hawkr.chat.v1alpha1.ChatAppService/StreamEvents":                {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"cursors": {resourceConversation, relationParticipant, refusalSilentlyIgnored}}},
	"/hawkr.chat.v1alpha1.ChatAppService/StreamStoreEvents":           {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"cursors": {resourceConversation, relationParticipant, refusalSilentlyIgnored}}},

	"/hawkr.content.v1alpha1.ContentPublicService/CheckAppVersion": {effect: EffectRead},
	"/hawkr.content.v1alpha1.ContentPublicService/ListLiveBanners": {effect: EffectRead},

	"/hawkr.coupon.v1alpha1.CouponAppService/ClaimCoupon":    {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer, fields: fields{"campaign_id": {resourceCampaign, relationPublic, refusalByState}}},
	"/hawkr.coupon.v1alpha1.CouponAppService/CreateCampaign": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer | rpc.CallerStore, fields: fields{"campaign.designated_buyer_ids": {resourceBuyer, relationCounterparty, refusalInvalidReference}}},
	"/hawkr.coupon.v1alpha1.CouponAppService/EndCampaign":    {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"campaign_id": {resourceCampaign, relationOwned, refusalNotFound}}},
	"/hawkr.coupon.v1alpha1.CouponAppService/GetCampaign":    {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"campaign_id": {resourceCampaign, relationOwned, refusalNotFound}}},
	"/hawkr.coupon.v1alpha1.CouponAppService/ListCampaigns":  {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.coupon.v1alpha1.CouponAppService/ListMyVouchers": {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"checkout.stores.store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},

	"/hawkr.coupon.v1alpha1.CouponPublicService/ListClaimableCampaigns": {effect: EffectRead, identities: rpc.CallerBuyer, viewerReadable: true, viewerDependent: true, fields: fields{"store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},

	"/hawkr.crm.v1alpha1.CrmAppService/AddCustomerTags":   {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"buyer_id": {resourceBuyer, relationCounterparty, refusalNotFound}, "store_id": {resourceStore, relationOwned, refusalPermissionDenied}}},
	"/hawkr.crm.v1alpha1.CrmAppService/CreateTag":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"store_id": {resourceStore, relationOwned, refusalPermissionDenied}}},
	"/hawkr.crm.v1alpha1.CrmAppService/DeleteTag":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"store_id": {resourceStore, relationOwned, refusalPermissionDenied}, "tag_id": {resourceTag, relationOwned, refusalNotFound}}},
	"/hawkr.crm.v1alpha1.CrmAppService/GetCustomer":       {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"buyer_id": {resourceBuyer, relationCounterparty, refusalNotFound}, "store_id": {resourceStore, relationOwned, refusalPermissionDenied}}},
	"/hawkr.crm.v1alpha1.CrmAppService/ListCustomers":     {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"store_id": {resourceStore, relationOwned, refusalPermissionDenied}, "tag_id": {resourceTag, relationOwned, refusalSilentlyIgnored}}},
	"/hawkr.crm.v1alpha1.CrmAppService/ListTags":          {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"store_id": {resourceStore, relationOwned, refusalPermissionDenied}}},
	"/hawkr.crm.v1alpha1.CrmAppService/RemoveCustomerTag": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"buyer_id": {resourceBuyer, relationCounterparty, refusalNotFound}, "store_id": {resourceStore, relationOwned, refusalPermissionDenied}, "tag_id": {resourceTag, relationOwned, refusalSilentlyIgnored}}},
	"/hawkr.crm.v1alpha1.CrmAppService/UpdateCustomer":    {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"customer.buyer_id": {resourceBuyer, relationCounterparty, refusalNotFound}, "store_id": {resourceStore, relationOwned, refusalPermissionDenied}}},
	"/hawkr.crm.v1alpha1.CrmAppService/UpdateTag":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"store_id": {resourceStore, relationOwned, refusalPermissionDenied}, "tag.id": {resourceTag, relationOwned, refusalNotFound}}},

	"/hawkr.delegation.v1alpha1.DelegationAppService/ListMyDelegationActions":  {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"session_id": {resourceDelegationSession, relationOwned, refusalNotFound}}},
	"/hawkr.delegation.v1alpha1.DelegationAppService/ListMyDelegationSessions": {effect: EffectRead, identities: rpc.CallerStore},

	"/hawkr.discovery.v1alpha1.DiscoveryPublicService/ListHomeBlocks":            {effect: EffectRead},
	"/hawkr.discovery.v1alpha1.DiscoveryPublicService/SuggestRecommendedSellers": {effect: EffectRead},

	"/hawkr.identity.v1alpha1.IdentityAppService/DeleteAccount":        {effect: EffectSelfService, identities: rpc.CallerAccount},
	"/hawkr.identity.v1alpha1.IdentityAppService/GetContactEmail":      {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerSession},
	"/hawkr.identity.v1alpha1.IdentityAppService/GetSession":           {effect: EffectRead, identities: rpc.CallerAccount},
	"/hawkr.identity.v1alpha1.IdentityAppService/LinkIdentity":         {effect: EffectSelfService, identities: rpc.CallerAccount | rpc.CallerSession, fields: fields{"id_token": {resourceLoginIdentity, relationCredential, refusalInvalidCredential}}},
	"/hawkr.identity.v1alpha1.IdentityAppService/ListLinkedIdentities": {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerSession},
	"/hawkr.identity.v1alpha1.IdentityAppService/ListSessions":         {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerSession},
	"/hawkr.identity.v1alpha1.IdentityAppService/RevokeSession":        {effect: EffectSelfService, identities: rpc.CallerAccount | rpc.CallerSession, fields: fields{"session_id": {resourceSession, relationOwned, refusalNotFound}}},
	"/hawkr.identity.v1alpha1.IdentityAppService/SetContactEmail":      {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerSession},
	"/hawkr.identity.v1alpha1.IdentityAppService/SignOut":              {effect: EffectSelfService, identities: rpc.CallerAccount | rpc.CallerSession},

	"/hawkr.identity.v1alpha1.IdentityPublicService/ExchangeIdToken":    {effect: EffectWrite, fields: fields{"id_token": {resourceLoginIdentity, relationCredential, refusalInvalidCredential}}},
	"/hawkr.identity.v1alpha1.IdentityPublicService/IssueAppLoginNonce": {effect: EffectWrite},

	"/hawkr.imageai.v1alpha1.ImageAiAppService/ListAiStyles":   {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.imageai.v1alpha1.ImageAiAppService/TransformImage": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore},

	"/hawkr.media.v1alpha1.MediaAppService/BeginSecureUpload": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount},
	"/hawkr.media.v1alpha1.MediaAppService/BeginUpload":       {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount},
	"/hawkr.media.v1alpha1.MediaAppService/CompleteUpload":    {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount, fields: fields{"staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}}},
	"/hawkr.media.v1alpha1.MediaAppService/GetUpload":         {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}}},

	"/hawkr.moderation.v1alpha1.ModerationAppService/AddReportSupplement":     {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"evidence_staged_tokens": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "report_id": {resourceReport, relationOwned, refusalNotFound}}},
	"/hawkr.moderation.v1alpha1.ModerationAppService/GetMyEnforcement":        {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"enforcement_id": {resourceEnforcement, relationOwned, refusalNotFound}}},
	"/hawkr.moderation.v1alpha1.ModerationAppService/GetMyReport":             {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"report_id": {resourceReport, relationOwned, refusalNotFound}}},
	"/hawkr.moderation.v1alpha1.ModerationAppService/ListMyEnforcements":      {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.moderation.v1alpha1.ModerationAppService/ListMyReports":           {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.moderation.v1alpha1.ModerationAppService/ListMyStoreReports":      {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitEnforcementAppeal": {effect: EffectSelfService, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"enforcement_id": {resourceEnforcement, relationOwned, refusalNotFound}}},
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitReport":            {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"evidence_staged_tokens": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "order_no": {resourceOrder, relationParticipant, refusalNotFound}}, subjects: map[string]subjects{"target.id": reportSubjects}},

	"/hawkr.notification.v1alpha1.NotificationAppService/BatchDeleteInboxItems":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount, fields: fields{"ids": {resourceInboxItem, relationOwned, refusalNotFound}}},
	"/hawkr.notification.v1alpha1.NotificationAppService/DeleteDeviceToken":            {effect: EffectSelfService, identities: rpc.CallerAccount, fields: fields{"token": {resourceDeviceToken, relationOwned, refusalSilentlyIgnored}}},
	"/hawkr.notification.v1alpha1.NotificationAppService/GetNotificationPreferences":   {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/GetUnreadCount":               {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/ListInboxItems":               {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/MarkAllInboxItemsRead":        {effect: EffectSelfService, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/MarkInboxItemRead":            {effect: EffectSelfService, identities: rpc.CallerAccount, fields: fields{"id": {resourceInboxItem, relationOwned, refusalNotFound}}},
	"/hawkr.notification.v1alpha1.NotificationAppService/RegisterDeviceToken":          {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount, fields: fields{"token": {resourceDeviceToken, relationOwnershipTransfer, refusalNone}}},
	"/hawkr.notification.v1alpha1.NotificationAppService/UpdateNotificationPreference": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.notification.v1alpha1.NotificationAppService/WatchNotifications":           {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerStore},

	"/hawkr.ordering.v1alpha1.OrderingAppService/ApproveNotReceivedReport":    {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"report_id": {resourceNotReceivedReport, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ApproveReturnRequest":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"return_label.staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "return_label.tracking_no": {resourceShipmentTrackingNo, relationExternal, refusalNone}, "return_request_id": {resourceReturnRequest, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/CancelOrder":                 {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/CancelSellerOrder":           {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmCheckout":             {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"items.sku_id": {resourceSKU, relationPublic, refusalByState}, "store_selections.shipping_option_handle": {resourceShippingOption, relationPublic, refusalByState}, "store_selections.store_id": {resourceStore, relationPublic, refusalByState}, "voucher_id": {resourceVoucher, relationOwned, refusalUnavailable}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmReceipt":              {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmReturnReceipt":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"evidence_staged_tokens": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "return_request_id": {resourceReturnRequest, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/CreateReturnRequest":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"evidence_staged_tokens": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ExtendReturnConfirmation":    {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"return_request_id": {resourceReturnRequest, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetAfterSale":                {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"after_sale_id": {resourceAfterSale, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetOrder":                    {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetOrderStatusCounts":        {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetSellerAfterSale":          {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"after_sale_id": {resourceAfterSale, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetSellerOrder":              {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetSellerOrderStatusCounts":  {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ListAfterSales":              {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ListOrders":                  {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ListSellerAfterSales":        {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ListSellerOrders":            {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"buyer_id": {resourceBuyer, relationCounterparty, refusalSilentlyIgnored}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/PreviewCheckout":             {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"items.sku_id": {resourceSKU, relationPublic, refusalByState}, "store_selections.shipping_option_handle": {resourceShippingOption, relationPublic, refusalByState}, "store_selections.store_id": {resourceStore, relationPublic, refusalByState}, "voucher_id": {resourceVoucher, relationOwned, refusalUnavailable}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/RefundReturnWithoutShipping": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"return_request_id": {resourceReturnRequest, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/RefundSellerOrder":           {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/RejectNotReceivedReport":     {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"report_id": {resourceNotReceivedReport, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/RejectReturnRequest":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"return_request_id": {resourceReturnRequest, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ReportNotReceived":           {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/RevealRecipientContact":      {effect: EffectRead, identities: rpc.CallerAccount, delegatedOnly: true, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ShipOrder":                   {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}, "tracking_no": {resourceShipmentTrackingNo, relationExternal, refusalNone}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/ShipReturn":                  {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"return_request_id": {resourceReturnRequest, relationParticipant, refusalNotFound}, "tracking_no": {resourceShipmentTrackingNo, relationExternal, refusalNone}}},
	"/hawkr.ordering.v1alpha1.OrderingAppService/WithdrawAfterSale":           {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"after_sale_id": {resourceAfterSale, relationParticipant, refusalNotFound}}},

	"/hawkr.payment.v1alpha1.PaymentAppService/CreatePayment": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"order_nos": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.payment.v1alpha1.PaymentAppService/GetPayment":    {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}}},

	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/AcceptSellerQuote":       {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer, fields: fields{"request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}, "seller_response_id": {resourceSellerResponse, relationParticipant, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/CancelRun":               {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"run_id": {resourceAgentRun, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/DeleteConversation":      {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"conversation_id": {resourceConversation, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/DeleteShortlistEntry":    {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}, "seller_response_id": {resourceSellerResponse, relationParticipant, refusalSilentlyIgnored}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ExecuteRfqPublication":   {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer, fields: fields{"approval_id": {resourceRFQApproval, relationOwned, refusalNotFound}, "expected_revision_id": {resourceRequestRevision, relationOwned, refusalByState}, "request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetCandidateSearch":      {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}, "run_id": {resourceAgentRun, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetConversationMessages": {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"conversation_id": {resourceConversation, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetRuntimeSnapshot":      {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"conversation_id": {resourceConversation, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetSnapshot":             {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ListConversations":       {effect: EffectRead, identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ListSellerResponses":     {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"publication_id": {resourceRFQPublication, relationOwned, refusalNotFound}, "request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewQuoteCheckout":    {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}, "seller_response_id": {resourceSellerResponse, relationParticipant, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPrice":         {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"expected_revision_id": {resourceRequestRevision, relationOwned, refusalByState}, "request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPublication":   {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"candidate_set_id": {resourceCandidateSet, relationOwned, refusalNotFound}, "expected_revision_id": {resourceRequestRevision, relationOwned, refusalByState}, "request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}, "selected_candidate_ids": {resourceCandidate, relationOwned, refusalInvalidReference}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PutShortlistEntry":       {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}, "seller_response_id": {resourceSellerResponse, relationParticipant, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/RenameConversation":      {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"conversation_id": {resourceConversation, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ResumeRun":               {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"clarification.option_id": {resourceQuestionOption, relationOwned, refusalByState}, "interrupt_id": {resourceInterrupt, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/Rewind":                  {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"expected_revision_id": {resourceRequestRevision, relationOwned, refusalByState}, "request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/StartCandidateSearch":    {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitAnswer":            {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerBuyer, fields: fields{"expected_revision_id": {resourceRequestRevision, relationOwned, refusalByState}, "option_id": {resourceQuestionOption, relationPublic, refusalByState}, "reference_images.images.reference_image_id": {resourceReferenceImage, relationOwned, refusalInvalidReference}, "reference_images.images.staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}, "unit_option_id": {resourceQuestionOption, relationPublic, refusalByState}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitTurn":              {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ToggleSelection":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer, fields: fields{"candidate_id": {resourceCandidate, relationOwned, refusalNotFound}, "candidate_set_id": {resourceCandidateSet, relationOwned, refusalNotFound}, "request_id": {resourceProcurementRequest, relationOwned, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/WatchRun":                {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"run_id": {resourceAgentRun, relationOwned, refusalNotFound}}},

	"/hawkr.procurement.v1alpha1.SellerProcurementAppService/DeclineRfqPublication":  {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"publication_id": {resourceRFQPublication, relationParticipant, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.SellerProcurementAppService/GetSellerPublication":   {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"publication_id": {resourceRFQPublication, relationParticipant, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.SellerProcurementAppService/ListSellerPublications": {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.procurement.v1alpha1.SellerProcurementAppService/SubmitSellerResponse":   {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"publication_id": {resourceRFQPublication, relationParticipant, refusalNotFound}}},
	"/hawkr.procurement.v1alpha1.SellerProcurementAppService/WithdrawSellerResponse": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"publication_id": {resourceRFQPublication, relationParticipant, refusalNotFound}, "seller_response_id": {resourceSellerResponse, relationOwned, refusalNotFound}}},

	"/hawkr.review.v1alpha1.ReviewAppService/CreateReview":        {effect: EffectWrite, restriction: restrictedBuyerBlocked, identities: rpc.CallerBuyer, fields: fields{"image_staged_tokens": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "order_item_id": {resourceOrderItem, relationParticipant, refusalInvalidReference}, "order_no": {resourceOrder, relationParticipant, refusalNotFound}}},
	"/hawkr.review.v1alpha1.ReviewAppService/GetReview":           {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"review_id": {resourceReview, relationPublic, refusalByState}}},
	"/hawkr.review.v1alpha1.ReviewAppService/ListMyReviews":       {effect: EffectRead, identities: rpc.CallerBuyer, fields: fields{"order_item_id": {resourceOrderItem, relationParticipant, refusalSilentlyIgnored}}},
	"/hawkr.review.v1alpha1.ReviewAppService/ListOwnStoreReviews": {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.review.v1alpha1.ReviewAppService/ReplyReview":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"review_id": {resourceReview, relationParticipant, refusalByState}}},

	"/hawkr.review.v1alpha1.ReviewPublicService/GetProductReviewStats": {effect: EffectRead, fields: fields{"product_id": {resourceProduct, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.review.v1alpha1.ReviewPublicService/GetStoreReviewStats":   {effect: EffectRead, fields: fields{"store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.review.v1alpha1.ReviewPublicService/ListProductReviews":    {effect: EffectRead, identities: rpc.CallerBuyer, viewerReadable: true, viewerDependent: true, fields: fields{"product_id": {resourceProduct, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.review.v1alpha1.ReviewPublicService/ListStoreReviews":      {effect: EffectRead, identities: rpc.CallerBuyer, viewerReadable: true, viewerDependent: true, fields: fields{"store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},

	"/hawkr.seller.v1alpha1.SellerAppService/ApplyStore":                     {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerAccount},
	"/hawkr.seller.v1alpha1.SellerAppService/BlockBuyer":                     {effect: EffectSelfService, identities: rpc.CallerStore, fields: fields{"comment_id": {resourceComment, relationParticipant, refusalNotFound}, "forum_entry_id": {resourceForumEntry, relationParticipant, refusalNotFound}, "message_id": {resourceMessage, relationParticipant, refusalNotFound}, "review_id": {resourceReview, relationParticipant, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/CancelKYC":                      {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/CancelMyStoreClosing":           {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/CloseMyStore":                   {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/CompleteMyStoreOnboarding":      {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/CreateMyShippingOption":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"option.option_id": {resourceShippingOption, relationServerIgnored, refusalNone}}},
	"/hawkr.seller.v1alpha1.SellerAppService/CreateMyShippingProfile":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"profile.profile_id": {resourceShippingProfile, relationServerIgnored, refusalNone}, "profile.zones.rates.option_id": {resourceShippingOption, relationOwned, refusalInvalidReference}}},
	"/hawkr.seller.v1alpha1.SellerAppService/CreatePaymentOnboardingSession": {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount, fields: fields{"store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/CreatePayoutViewSession":        {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/DeleteMyShippingOption":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"option_id": {resourceShippingOption, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/DeleteMyShippingProfile":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"profile_id": {resourceShippingProfile, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyDashboard":                 {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyEarningsBalances":          {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyEarningsSummary":           {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyInquiry":                   {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"inquiry_id": {resourceInquiry, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyKYC":                       {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyMeasure":                   {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"measure_id": {resourceMeasure, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyOnboarding":                {effect: EffectRead, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyOrderEarnings":             {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"order_no": {resourceOrder, relationParticipant, refusalNotFound}, "store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyPaymentAccount":            {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyPayoutStores":              {effect: EffectRead, identities: rpc.CallerAccount},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyShippingProfile":           {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"profile_id": {resourceShippingProfile, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyStore":                     {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/GetMyStoreOpening":              {effect: EffectRead, identities: rpc.CallerAccount},
	"/hawkr.seller.v1alpha1.SellerAppService/ListBlockedBuyers":              {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/ListMyEarningsEntries":          {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/ListMyFollowers":                {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/ListMyInquiries":                {effect: EffectRead, identities: rpc.CallerAccount},
	"/hawkr.seller.v1alpha1.SellerAppService/ListMyMeasures":                 {effect: EffectRead, identities: rpc.CallerAccount},
	"/hawkr.seller.v1alpha1.SellerAppService/ListMyPayoutTransfers":          {effect: EffectRead, identities: rpc.CallerAccount, fields: fields{"store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/ListMyShippingOptions":          {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/ListMyShippingProfiles":         {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/ListShippingZoneTemplates":      {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/LookupBusinessRegistration":     {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"tax_id": {resourceBusinessRegistration, relationExternal, refusalNone}}},
	"/hawkr.seller.v1alpha1.SellerAppService/RefreshMyPaymentAccount":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount, fields: fields{"store_id": {resourceStore, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/ReplyToInquiry":                 {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount, fields: fields{"evidence_staged_tokens": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "inquiry_id": {resourceInquiry, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/RequestRemediation":             {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount, fields: fields{"evidence_staged_tokens": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "measure_id": {resourceMeasure, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/SaveKYCDraft":                   {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"application.business.company_documents.asset_id": {resourceMediaAsset, relationOwned, refusalInvalidReference}, "application.business.company_documents.staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "application.business.tax_id": {resourceBusinessRegistration, relationExternal, refusalNone}, "application.id": {resourceKYCApplication, relationServerIgnored, refusalNone}}},
	"/hawkr.seller.v1alpha1.SellerAppService/SubmitAppeal":                   {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount, fields: fields{"evidence_staged_tokens": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "measure_id": {resourceMeasure, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/SubmitKYC":                      {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.seller.v1alpha1.SellerAppService/UnblockBuyer":                   {effect: EffectSelfService, identities: rpc.CallerStore, fields: fields{"buyer_id": {resourceBuyer, relationCounterparty, refusalSilentlyIgnored}}},
	"/hawkr.seller.v1alpha1.SellerAppService/UpdateMyShippingOption":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"option.option_id": {resourceShippingOption, relationOwned, refusalNotFound}}},
	"/hawkr.seller.v1alpha1.SellerAppService/UpdateMyShippingProfile":        {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"profile.profile_id": {resourceShippingProfile, relationOwned, refusalNotFound}, "profile.zones.rates.option_id": {resourceShippingOption, relationOwned, refusalInvalidReference}}},
	"/hawkr.seller.v1alpha1.SellerAppService/UpdateMyStore":                  {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerAccount | rpc.CallerStore, fields: fields{"store.cover_staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "store.id": {resourceStore, relationServerIgnored, refusalNone}, "store.logo_staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}}},

	"/hawkr.seller.v1alpha1.SellerPublicService/BatchGetStores":      {effect: EffectRead, fields: fields{"ids": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.seller.v1alpha1.SellerPublicService/GetSellerAgreements": {effect: EffectRead},
	"/hawkr.seller.v1alpha1.SellerPublicService/GetStore":            {effect: EffectRead},
	"/hawkr.seller.v1alpha1.SellerPublicService/ListStores":          {effect: EffectRead},
	"/hawkr.seller.v1alpha1.SellerPublicService/RecordProductView":   {effect: EffectWrite, identities: rpc.CallerAccount | rpc.CallerStoreOptional, viewerReadable: true, fields: fields{"product_id": {resourceProduct, relationPublic, refusalSilentlyIgnored}}},

	"/hawkr.social.v1alpha1.SocialAppService/CancelPostSchedule":    {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"post_id": {resourcePost, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/CreateComment":         {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"parent_id": {resourceComment, relationPublic, refusalByState}, "post_id": {resourcePost, relationPublic, refusalByState}, "reply_to_id": {resourceComment, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/CreateForumEntry":      {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"parent_id": {resourceForumEntry, relationPublic, refusalByState}, "reply_to_id": {resourceForumEntry, relationPublic, refusalByState}, "store_id": {resourceStore, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/CreatePost":            {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"image_staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "product_id": {resourceProduct, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/DeleteComment":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"comment_id": {resourceComment, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/DeleteForumEntry":      {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"entry_id": {resourceForumEntry, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/DeletePost":            {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"post_id": {resourcePost, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/GetMyPost":             {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"post_id": {resourcePost, relationOwned, refusalNotFound}}},
	"/hawkr.social.v1alpha1.SocialAppService/GetStoreSocialSummary": {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/LikeComment":           {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"comment_id": {resourceComment, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/LikePost":              {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"post_id": {resourcePost, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/ListMyPosts":           {effect: EffectRead, identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/ListStoreComments":     {effect: EffectRead, identities: rpc.CallerStore, fields: fields{"post_id": {resourcePost, relationOwned, refusalNotFound}}},
	"/hawkr.social.v1alpha1.SocialAppService/PublishPost":           {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"post_id": {resourcePost, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/SchedulePost":          {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"post_id": {resourcePost, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/SharePost":             {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"post_id": {resourcePost, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/UnlikeComment":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"comment_id": {resourceComment, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/UnlikePost":            {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"post_id": {resourcePost, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.social.v1alpha1.SocialAppService/UnpublishPost":         {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"post_id": {resourcePost, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/UpdateComment":         {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"comment.id": {resourceComment, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/UpdateForumEntry":      {effect: EffectWrite, restriction: restrictedBuyerCheckedByModule, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, fields: fields{"entry.id": {resourceForumEntry, relationOwned, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialAppService/UpdatePost":            {effect: EffectWrite, restriction: restrictedBuyerAllowed, identities: rpc.CallerStore, fields: fields{"post.id": {resourcePost, relationOwned, refusalByState}, "post.image_staged_token": {resourceMediaUpload, relationOwned, refusalInvalidCredential}, "post.product_id": {resourceProduct, relationOwned, refusalByState}}},

	"/hawkr.social.v1alpha1.SocialPublicService/GetForumThread":       {effect: EffectRead, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, viewerReadable: true, viewerDependent: true, fields: fields{"store_id": {resourceStore, relationPublic, refusalByState}, "thread_id": {resourceForumEntry, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialPublicService/GetPost":              {effect: EffectRead, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, viewerReadable: true, viewerDependent: true, fields: fields{"post_id": {resourcePost, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialPublicService/ListComments":         {effect: EffectRead, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, viewerReadable: true, viewerDependent: true, fields: fields{"parent_id": {resourceComment, relationPublic, refusalByState}, "post_id": {resourcePost, relationPublic, refusalByState}}},
	"/hawkr.social.v1alpha1.SocialPublicService/ListForumEntries":     {effect: EffectRead, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, viewerReadable: true, viewerDependent: true, fields: fields{"parent_id": {resourceForumEntry, relationPublic, refusalByState}, "store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.social.v1alpha1.SocialPublicService/ListPosts":            {effect: EffectRead, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, viewerReadable: true, viewerDependent: true, fields: fields{"store_id": {resourceStore, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.social.v1alpha1.SocialPublicService/RecordPostView":       {effect: EffectWrite, identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional, viewerReadable: true, fields: fields{"post_id": {resourcePost, relationPublic, refusalSilentlyIgnored}}},
	"/hawkr.social.v1alpha1.SocialPublicService/SuggestTags":          {effect: EffectRead},
	"/hawkr.social.v1alpha1.SocialPublicService/SuggestTrendingPosts": {effect: EffectRead, identities: rpc.CallerBuyer | rpc.CallerStoreOptional, viewerReadable: true, viewerDependent: true},
	"/hawkr.social.v1alpha1.SocialPublicService/SuggestTrendingTags":  {effect: EffectRead},
}
