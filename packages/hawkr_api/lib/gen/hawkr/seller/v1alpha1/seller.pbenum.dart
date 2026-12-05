// This is a generated file - do not edit.
//
// Generated from hawkr/seller/v1alpha1/seller.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// AgreementKind 是賣家入駐時要同意或確認已閱讀的文件種類。每個操作要求的種類固定：ApplyStore 要 SELLER_TERMS；SubmitKYC 要
/// KYC_PRIVACY_NOTICE。
class AgreementKind extends $pb.ProtobufEnum {
  static const AgreementKind AGREEMENT_KIND_UNSPECIFIED =
      AgreementKind._(0, _omitEnumNames ? '' : 'AGREEMENT_KIND_UNSPECIFIED');

  /// 賣家契約，開店（ApplyStore）時同意。
  static const AgreementKind AGREEMENT_KIND_SELLER_TERMS =
      AgreementKind._(1, _omitEnumNames ? '' : 'AGREEMENT_KIND_SELLER_TERMS');

  /// 身分認證的個資蒐集告知，送出 KYC（SubmitKYC）時確認已閱讀（告知不是同意）。
  static const AgreementKind AGREEMENT_KIND_KYC_PRIVACY_NOTICE =
      AgreementKind._(
          2, _omitEnumNames ? '' : 'AGREEMENT_KIND_KYC_PRIVACY_NOTICE');

  static const $core.List<AgreementKind> values = <AgreementKind>[
    AGREEMENT_KIND_UNSPECIFIED,
    AGREEMENT_KIND_SELLER_TERMS,
    AGREEMENT_KIND_KYC_PRIVACY_NOTICE,
  ];

  static final $core.List<AgreementKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static AgreementKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const AgreementKind._(super.value, super.name);
}

/// StoreStatus 是店家的生命週期。停權是另一個維度（GetMyStoreResponse.suspended）。
class StoreStatus extends $pb.ProtobufEnum {
  static const StoreStatus STORE_STATUS_UNSPECIFIED =
      StoreStatus._(0, _omitEnumNames ? '' : 'STORE_STATUS_UNSPECIFIED');

  /// 營業中。
  static const StoreStatus STORE_STATUS_ACTIVE =
      StoreStatus._(1, _omitEnumNames ? '' : 'STORE_STATUS_ACTIVE');

  /// 隨帳號刪除，等待未結訂單結束；不能做經營類的事。
  static const StoreStatus STORE_STATUS_PENDING_DELETION =
      StoreStatus._(2, _omitEnumNames ? '' : 'STORE_STATUS_PENDING_DELETION');

  /// 已關閉；只出現在 CloseMyStore 的回應。
  static const StoreStatus STORE_STATUS_CLOSED =
      StoreStatus._(3, _omitEnumNames ? '' : 'STORE_STATUS_CLOSED');

  static const $core.List<StoreStatus> values = <StoreStatus>[
    STORE_STATUS_UNSPECIFIED,
    STORE_STATUS_ACTIVE,
    STORE_STATUS_PENDING_DELETION,
    STORE_STATUS_CLOSED,
  ];

  static final $core.List<StoreStatus?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static StoreStatus? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const StoreStatus._(super.value, super.name);
}

/// SellerCapability 是賣家能做的一類事，也是 GetMyStore 回報狀態的單位（CapabilityStatus）。能力由店家的生命週期、
/// 停權與前置條件（例如身分認證）一起決定：停權時只剩白名單，等待刪除時沒有經營類與關店，關閉時沒有能力，
/// 前置條件沒有滿足的能力不啟用；沒有啟用的能力連同缺的條件（SellerRequirement）一起回報。client 以它決定畫面上哪些
/// 操作可用、閘門顯示什麼，伺服器仍會逐方法檢查。
class SellerCapability extends $pb.ProtobufEnum {
  static const SellerCapability SELLER_CAPABILITY_UNSPECIFIED =
      SellerCapability._(
          0, _omitEnumNames ? '' : 'SELLER_CAPABILITY_UNSPECIFIED');

  /// 8 曾是查違規與申覆的能力：違規與申覆以帳號為範圍，沒有任何方法需要店家能力，已刪除。
  /// 看自己的店家資料與停權狀態。
  static const SellerCapability SELLER_CAPABILITY_ACCOUNT_SELF_READ =
      SellerCapability._(
          1, _omitEnumNames ? '' : 'SELLER_CAPABILITY_ACCOUNT_SELF_READ');

  /// 店面設定：資料、logo、封面、新手引導。
  static const SellerCapability SELLER_CAPABILITY_STOREFRONT_WRITE =
      SellerCapability._(
          2, _omitEnumNames ? '' : 'SELLER_CAPABILITY_STOREFRONT_WRITE');

  /// 商品的建立、編輯、上下架、價格。
  static const SellerCapability SELLER_CAPABILITY_PRODUCT_MANAGE =
      SellerCapability._(
          3, _omitEnumNames ? '' : 'SELLER_CAPABILITY_PRODUCT_MANAGE');

  /// 出貨、售後、訂單查詢。
  static const SellerCapability SELLER_CAPABILITY_ORDER_FULFILL =
      SellerCapability._(
          4, _omitEnumNames ? '' : 'SELLER_CAPABILITY_ORDER_FULFILL');

  /// 收縮型的訂單動作（取消出貨與退款受理）。
  static const SellerCapability SELLER_CAPABILITY_ORDER_CONTRACT =
      SellerCapability._(
          5, _omitEnumNames ? '' : 'SELLER_CAPABILITY_ORDER_CONTRACT');

  /// 行銷經營：優惠券、CRM、貼文發佈、AI 助理、dashboard 與報表。
  static const SellerCapability SELLER_CAPABILITY_MARKETING =
      SellerCapability._(
          6, _omitEnumNames ? '' : 'SELLER_CAPABILITY_MARKETING');

  /// 收縮型的內容動作（刪除、下架自己的貼文，撤回自己的券）。
  static const SellerCapability SELLER_CAPABILITY_CONTENT_CONTRACT =
      SellerCapability._(
          7, _omitEnumNames ? '' : 'SELLER_CAPABILITY_CONTENT_CONTRACT');

  /// 送出訊息。
  static const SellerCapability SELLER_CAPABILITY_CHAT_SEND =
      SellerCapability._(
          8, _omitEnumNames ? '' : 'SELLER_CAPABILITY_CHAT_SEND');

  /// 讀取訊息。
  static const SellerCapability SELLER_CAPABILITY_CHAT_READ =
      SellerCapability._(
          9, _omitEnumNames ? '' : 'SELLER_CAPABILITY_CHAT_READ');

  /// 通知收件箱、偏好與裝置（NotificationAppService 的 STORE 受眾）。在停權白名單內：停權的賣家仍要讀到停權通知。代行營運的管理員不能使用通知（走 DelegatedService 的憑證，不經此能力）。
  static const SellerCapability SELLER_CAPABILITY_NOTIFICATION =
      SellerCapability._(
          10, _omitEnumNames ? '' : 'SELLER_CAPABILITY_NOTIFICATION');

  /// 關店。
  static const SellerCapability SELLER_CAPABILITY_ACCOUNT_CLOSE =
      SellerCapability._(
          11, _omitEnumNames ? '' : 'SELLER_CAPABILITY_ACCOUNT_CLOSE');

  /// 發票與稅務憑證的查詢與設定。
  static const SellerCapability SELLER_CAPABILITY_INVOICE_MANAGE =
      SellerCapability._(
          12, _omitEnumNames ? '' : 'SELLER_CAPABILITY_INVOICE_MANAGE');

  /// 稅務身分的申請、補件與延長。
  static const SellerCapability SELLER_CAPABILITY_INVOICE_TAX_REMEDY =
      SellerCapability._(
          13, _omitEnumNames ? '' : 'SELLER_CAPABILITY_INVOICE_TAX_REMEDY');

  /// 物流建店、啟用與關閉配送方式。前置條件是開通完成（SELLER_REQUIREMENT_ONBOARDING_COMPLETE：平台審核核准且收款帳戶的轉帳能力啟用）。
  static const SellerCapability SELLER_CAPABILITY_SHIPPING_SETUP =
      SellerCapability._(
          14, _omitEnumNames ? '' : 'SELLER_CAPABILITY_SHIPPING_SETUP');

  /// 店家的狀態：買家看得到店面、可以結帳。缺的條件是公開曝光的全部條件（SellerRequirement）。這是狀態而不是
  /// 賣家能做的動作，只出現在 GetMyStore 的 capabilities，沒有任何方法需要它；「至少一個上架商品」由商品的曝光端檢查，不在其中。
  static const SellerCapability SELLER_CAPABILITY_PUBLIC_LISTING =
      SellerCapability._(
          15, _omitEnumNames ? '' : 'SELLER_CAPABILITY_PUBLIC_LISTING');

  static const $core.List<SellerCapability> values = <SellerCapability>[
    SELLER_CAPABILITY_UNSPECIFIED,
    SELLER_CAPABILITY_ACCOUNT_SELF_READ,
    SELLER_CAPABILITY_STOREFRONT_WRITE,
    SELLER_CAPABILITY_PRODUCT_MANAGE,
    SELLER_CAPABILITY_ORDER_FULFILL,
    SELLER_CAPABILITY_ORDER_CONTRACT,
    SELLER_CAPABILITY_MARKETING,
    SELLER_CAPABILITY_CONTENT_CONTRACT,
    SELLER_CAPABILITY_CHAT_SEND,
    SELLER_CAPABILITY_CHAT_READ,
    SELLER_CAPABILITY_NOTIFICATION,
    SELLER_CAPABILITY_ACCOUNT_CLOSE,
    SELLER_CAPABILITY_INVOICE_MANAGE,
    SELLER_CAPABILITY_INVOICE_TAX_REMEDY,
    SELLER_CAPABILITY_SHIPPING_SETUP,
    SELLER_CAPABILITY_PUBLIC_LISTING,
  ];

  static final $core.List<SellerCapability?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 15);
  static SellerCapability? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const SellerCapability._(super.value, super.name);
}

/// SellerRequirement 是能力啟用或店家公開的一項條件。CapabilityStatus.missing 依這個數字順序列出還沒滿足的條件。
class SellerRequirement extends $pb.ProtobufEnum {
  static const SellerRequirement SELLER_REQUIREMENT_UNSPECIFIED =
      SellerRequirement._(
          0, _omitEnumNames ? '' : 'SELLER_REQUIREMENT_UNSPECIFIED');

  /// 店家沒有關閉。
  static const SellerRequirement SELLER_REQUIREMENT_STORE_ACTIVE =
      SellerRequirement._(
          1, _omitEnumNames ? '' : 'SELLER_REQUIREMENT_STORE_ACTIVE');

  /// 帳號沒有生效中的停權。
  static const SellerRequirement SELLER_REQUIREMENT_NOT_SUSPENDED =
      SellerRequirement._(
          2, _omitEnumNames ? '' : 'SELLER_REQUIREMENT_NOT_SUSPENDED');

  /// 平台審核已核准，而且收款帳戶的轉帳能力已啟用。
  static const SellerRequirement SELLER_REQUIREMENT_ONBOARDING_COMPLETE =
      SellerRequirement._(
          3, _omitEnumNames ? '' : 'SELLER_REQUIREMENT_ONBOARDING_COMPLETE');

  /// 有店名。
  static const SellerRequirement SELLER_REQUIREMENT_STORE_NAME =
      SellerRequirement._(
          4, _omitEnumNames ? '' : 'SELLER_REQUIREMENT_STORE_NAME');

  /// 有 logo。
  static const SellerRequirement SELLER_REQUIREMENT_LOGO =
      SellerRequirement._(5, _omitEnumNames ? '' : 'SELLER_REQUIREMENT_LOGO');

  /// 有鄉鎮市區。
  static const SellerRequirement SELLER_REQUIREMENT_TOWN_CODE =
      SellerRequirement._(
          6, _omitEnumNames ? '' : 'SELLER_REQUIREMENT_TOWN_CODE');

  /// 店家沒有正在隨帳號刪除。
  static const SellerRequirement SELLER_REQUIREMENT_NOT_PENDING_DELETION =
      SellerRequirement._(
          7, _omitEnumNames ? '' : 'SELLER_REQUIREMENT_NOT_PENDING_DELETION');

  static const $core.List<SellerRequirement> values = <SellerRequirement>[
    SELLER_REQUIREMENT_UNSPECIFIED,
    SELLER_REQUIREMENT_STORE_ACTIVE,
    SELLER_REQUIREMENT_NOT_SUSPENDED,
    SELLER_REQUIREMENT_ONBOARDING_COMPLETE,
    SELLER_REQUIREMENT_STORE_NAME,
    SELLER_REQUIREMENT_LOGO,
    SELLER_REQUIREMENT_TOWN_CODE,
    SELLER_REQUIREMENT_NOT_PENDING_DELETION,
  ];

  static final $core.List<SellerRequirement?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 7);
  static SellerRequirement? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const SellerRequirement._(super.value, super.name);
}

/// StoreField 是店家上的一個欄位，值與 Store 的欄位一對一。送出 KYC 之前還缺的店家欄位
/// （KYCApplication.missing_store_fields）都用這一套。
class StoreField extends $pb.ProtobufEnum {
  static const StoreField STORE_FIELD_UNSPECIFIED =
      StoreField._(0, _omitEnumNames ? '' : 'STORE_FIELD_UNSPECIFIED');

  /// 店家地址（鄉鎮市區與地址明細）。
  static const StoreField STORE_FIELD_ADDRESS =
      StoreField._(1, _omitEnumNames ? '' : 'STORE_FIELD_ADDRESS');
  static const StoreField STORE_FIELD_CONTACT_NAME =
      StoreField._(2, _omitEnumNames ? '' : 'STORE_FIELD_CONTACT_NAME');
  static const StoreField STORE_FIELD_CONTACT_MOBILE =
      StoreField._(3, _omitEnumNames ? '' : 'STORE_FIELD_CONTACT_MOBILE');
  static const StoreField STORE_FIELD_SUPPORT_EMAIL =
      StoreField._(4, _omitEnumNames ? '' : 'STORE_FIELD_SUPPORT_EMAIL');

  /// 商店電話。
  static const StoreField STORE_FIELD_CONTACT_PHONE =
      StoreField._(5, _omitEnumNames ? '' : 'STORE_FIELD_CONTACT_PHONE');

  static const $core.List<StoreField> values = <StoreField>[
    STORE_FIELD_UNSPECIFIED,
    STORE_FIELD_ADDRESS,
    STORE_FIELD_CONTACT_NAME,
    STORE_FIELD_CONTACT_MOBILE,
    STORE_FIELD_SUPPORT_EMAIL,
    STORE_FIELD_CONTACT_PHONE,
  ];

  static final $core.List<StoreField?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static StoreField? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const StoreField._(super.value, super.name);
}

/// StoreOpeningUnavailableReason 是帳號此刻不能申請開店的原因（StoreOpeningUnavailability.reason）。client 用它分支，不用它組顯示文字。
class StoreOpeningUnavailableReason extends $pb.ProtobufEnum {
  static const StoreOpeningUnavailableReason
      STORE_OPENING_UNAVAILABLE_REASON_UNSPECIFIED =
      StoreOpeningUnavailableReason._(0,
          _omitEnumNames ? '' : 'STORE_OPENING_UNAVAILABLE_REASON_UNSPECIFIED');

  /// 帳號有生效中的終止合作，終止撤銷之前不能再開店。client 導向措施與申覆。對應 ErrorReason.STORE_OPENING_TERMINATED。
  static const StoreOpeningUnavailableReason
      STORE_OPENING_UNAVAILABLE_REASON_TERMINATED =
      StoreOpeningUnavailableReason._(1,
          _omitEnumNames ? '' : 'STORE_OPENING_UNAVAILABLE_REASON_TERMINATED');

  /// 帳號有生效中的停權。client 導向措施與申覆。對應 ErrorReason.STORE_OPENING_SUSPENDED。
  static const StoreOpeningUnavailableReason
      STORE_OPENING_UNAVAILABLE_REASON_SUSPENDED =
      StoreOpeningUnavailableReason._(2,
          _omitEnumNames ? '' : 'STORE_OPENING_UNAVAILABLE_REASON_SUSPENDED');

  /// 帳號已受理刪除申請、等待未結訂單結束。
  static const StoreOpeningUnavailableReason
      STORE_OPENING_UNAVAILABLE_REASON_ACCOUNT_DELETING =
      StoreOpeningUnavailableReason._(
          3,
          _omitEnumNames
              ? ''
              : 'STORE_OPENING_UNAVAILABLE_REASON_ACCOUNT_DELETING');

  /// 帳號已經有目前的店家；client 走更新店家的流程，不呼叫 ApplyStore。
  static const StoreOpeningUnavailableReason
      STORE_OPENING_UNAVAILABLE_REASON_STORE_EXISTS =
      StoreOpeningUnavailableReason._(
          4,
          _omitEnumNames
              ? ''
              : 'STORE_OPENING_UNAVAILABLE_REASON_STORE_EXISTS');

  static const $core.List<StoreOpeningUnavailableReason> values =
      <StoreOpeningUnavailableReason>[
    STORE_OPENING_UNAVAILABLE_REASON_UNSPECIFIED,
    STORE_OPENING_UNAVAILABLE_REASON_TERMINATED,
    STORE_OPENING_UNAVAILABLE_REASON_SUSPENDED,
    STORE_OPENING_UNAVAILABLE_REASON_ACCOUNT_DELETING,
    STORE_OPENING_UNAVAILABLE_REASON_STORE_EXISTS,
  ];

  static final $core.List<StoreOpeningUnavailableReason?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static StoreOpeningUnavailableReason? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const StoreOpeningUnavailableReason._(super.value, super.name);
}

/// OnboardingTaskId 是開通任務的種類。client 用它分支（圖示、路由），不用它組顯示文字。
class OnboardingTaskId extends $pb.ProtobufEnum {
  static const OnboardingTaskId ONBOARDING_TASK_ID_UNSPECIFIED =
      OnboardingTaskId._(
          0, _omitEnumNames ? '' : 'ONBOARDING_TASK_ID_UNSPECIFIED');

  /// 商店資料：店名、logo 與所在地都有值（公開曝光的條件）。
  static const OnboardingTaskId ONBOARDING_TASK_ID_PROFILE =
      OnboardingTaskId._(1, _omitEnumNames ? '' : 'ONBOARDING_TASK_ID_PROFILE');

  /// 平台審核：商家認證（KYC）核准。
  static const OnboardingTaskId ONBOARDING_TASK_ID_PLATFORM_REVIEW =
      OnboardingTaskId._(
          2, _omitEnumNames ? '' : 'ONBOARDING_TASK_ID_PLATFORM_REVIEW');

  /// 收款帳戶：金流商的收款帳戶轉帳能力啟用；平台審核完成之前是 LOCKED。
  static const OnboardingTaskId ONBOARDING_TASK_ID_PAYMENT_ACCOUNT =
      OnboardingTaskId._(
          3, _omitEnumNames ? '' : 'ONBOARDING_TASK_ID_PAYMENT_ACCOUNT');

  /// 運費設定：賣家店家的運費規則已設定。
  static const OnboardingTaskId ONBOARDING_TASK_ID_SHIPPING_FEE =
      OnboardingTaskId._(
          4, _omitEnumNames ? '' : 'ONBOARDING_TASK_ID_SHIPPING_FEE');

  static const $core.List<OnboardingTaskId> values = <OnboardingTaskId>[
    ONBOARDING_TASK_ID_UNSPECIFIED,
    ONBOARDING_TASK_ID_PROFILE,
    ONBOARDING_TASK_ID_PLATFORM_REVIEW,
    ONBOARDING_TASK_ID_PAYMENT_ACCOUNT,
    ONBOARDING_TASK_ID_SHIPPING_FEE,
  ];

  static final $core.List<OnboardingTaskId?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static OnboardingTaskId? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const OnboardingTaskId._(super.value, super.name);
}

/// OnboardingTaskState 是開通任務的狀態，只供 client 分支。
class OnboardingTaskState extends $pb.ProtobufEnum {
  static const OnboardingTaskState ONBOARDING_TASK_STATE_UNSPECIFIED =
      OnboardingTaskState._(
          0, _omitEnumNames ? '' : 'ONBOARDING_TASK_STATE_UNSPECIFIED');

  /// 已完成。
  static const OnboardingTaskState ONBOARDING_TASK_STATE_COMPLETED =
      OnboardingTaskState._(
          1, _omitEnumNames ? '' : 'ONBOARDING_TASK_STATE_COMPLETED');

  /// 需要賣家動作；action 說明下一步。
  static const OnboardingTaskState ONBOARDING_TASK_STATE_ACTION_REQUIRED =
      OnboardingTaskState._(
          2, _omitEnumNames ? '' : 'ONBOARDING_TASK_STATE_ACTION_REQUIRED');

  /// 進行中，賣家沒有要做的事（等平台或金流商）；action 是 NONE。
  static const OnboardingTaskState ONBOARDING_TASK_STATE_IN_PROGRESS =
      OnboardingTaskState._(
          3, _omitEnumNames ? '' : 'ONBOARDING_TASK_STATE_IN_PROGRESS');

  /// 前一項還沒完成，這一項尚未開放。
  static const OnboardingTaskState ONBOARDING_TASK_STATE_LOCKED =
      OnboardingTaskState._(
          4, _omitEnumNames ? '' : 'ONBOARDING_TASK_STATE_LOCKED');

  /// 這一項的來源暫時讀不到，狀態不明。
  static const OnboardingTaskState ONBOARDING_TASK_STATE_UNKNOWN =
      OnboardingTaskState._(
          5, _omitEnumNames ? '' : 'ONBOARDING_TASK_STATE_UNKNOWN');

  static const $core.List<OnboardingTaskState> values = <OnboardingTaskState>[
    ONBOARDING_TASK_STATE_UNSPECIFIED,
    ONBOARDING_TASK_STATE_COMPLETED,
    ONBOARDING_TASK_STATE_ACTION_REQUIRED,
    ONBOARDING_TASK_STATE_IN_PROGRESS,
    ONBOARDING_TASK_STATE_LOCKED,
    ONBOARDING_TASK_STATE_UNKNOWN,
  ];

  static final $core.List<OnboardingTaskState?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static OnboardingTaskState? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const OnboardingTaskState._(super.value, super.name);
}

/// OnboardingAction 是開通任務的下一步。client 對到自己的路由（網頁與 App 的位置不同）；按鈕文字由共用文案目錄依值決定。
class OnboardingAction extends $pb.ProtobufEnum {
  static const OnboardingAction ONBOARDING_ACTION_UNSPECIFIED =
      OnboardingAction._(
          0, _omitEnumNames ? '' : 'ONBOARDING_ACTION_UNSPECIFIED');

  /// 沒有賣家能做的事。
  static const OnboardingAction ONBOARDING_ACTION_NONE =
      OnboardingAction._(1, _omitEnumNames ? '' : 'ONBOARDING_ACTION_NONE');

  /// 到店家資料補齊店名、logo 或所在地。
  static const OnboardingAction ONBOARDING_ACTION_EDIT_PROFILE =
      OnboardingAction._(
          2, _omitEnumNames ? '' : 'ONBOARDING_ACTION_EDIT_PROFILE');

  /// 到商家認證送出或重新送出申請（尚未送出、草稿、被退回、已取消）。
  static const OnboardingAction ONBOARDING_ACTION_SUBMIT_CERTIFICATION =
      OnboardingAction._(
          3, _omitEnumNames ? '' : 'ONBOARDING_ACTION_SUBMIT_CERTIFICATION');

  /// 開始（或繼續）金流商的收款帳戶設定：呼叫 CreatePaymentOnboardingSession。
  static const OnboardingAction ONBOARDING_ACTION_START_PAYMENT_ONBOARDING =
      OnboardingAction._(4,
          _omitEnumNames ? '' : 'ONBOARDING_ACTION_START_PAYMENT_ONBOARDING');

  /// 聯絡客服：問題無法由賣家自行解決。
  static const OnboardingAction ONBOARDING_ACTION_CONTACT_SUPPORT =
      OnboardingAction._(
          5, _omitEnumNames ? '' : 'ONBOARDING_ACTION_CONTACT_SUPPORT');

  /// 到運費設定編輯固定運費、免運門檻與處理天數。
  static const OnboardingAction ONBOARDING_ACTION_EDIT_SHIPPING_FEE =
      OnboardingAction._(
          6, _omitEnumNames ? '' : 'ONBOARDING_ACTION_EDIT_SHIPPING_FEE');

  static const $core.List<OnboardingAction> values = <OnboardingAction>[
    ONBOARDING_ACTION_UNSPECIFIED,
    ONBOARDING_ACTION_NONE,
    ONBOARDING_ACTION_EDIT_PROFILE,
    ONBOARDING_ACTION_SUBMIT_CERTIFICATION,
    ONBOARDING_ACTION_START_PAYMENT_ONBOARDING,
    ONBOARDING_ACTION_CONTACT_SUPPORT,
    ONBOARDING_ACTION_EDIT_SHIPPING_FEE,
  ];

  static final $core.List<OnboardingAction?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 6);
  static OnboardingAction? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const OnboardingAction._(super.value, super.name);
}

/// KYCStatus 是申請的人工決定。
class KYCStatus extends $pb.ProtobufEnum {
  static const KYCStatus KYC_STATUS_UNSPECIFIED =
      KYCStatus._(0, _omitEnumNames ? '' : 'KYC_STATUS_UNSPECIFIED');

  /// 填寫中；被退回的申請編輯時也回到這裡。
  static const KYCStatus KYC_STATUS_DRAFT =
      KYCStatus._(1, _omitEnumNames ? '' : 'KYC_STATUS_DRAFT');

  /// 已送出，等待管理員審核。
  static const KYCStatus KYC_STATUS_SUBMITTED =
      KYCStatus._(2, _omitEnumNames ? '' : 'KYC_STATUS_SUBMITTED');

  /// 管理員核准。
  static const KYCStatus KYC_STATUS_APPROVED =
      KYCStatus._(3, _omitEnumNames ? '' : 'KYC_STATUS_APPROVED');

  /// 管理員退回，可以修改後重送。
  static const KYCStatus KYC_STATUS_REJECTED =
      KYCStatus._(4, _omitEnumNames ? '' : 'KYC_STATUS_REJECTED');

  /// 賣家取消；只出現在 CancelKYC 的回應。
  static const KYCStatus KYC_STATUS_CANCELLED =
      KYCStatus._(5, _omitEnumNames ? '' : 'KYC_STATUS_CANCELLED');

  static const $core.List<KYCStatus> values = <KYCStatus>[
    KYC_STATUS_UNSPECIFIED,
    KYC_STATUS_DRAFT,
    KYC_STATUS_SUBMITTED,
    KYC_STATUS_APPROVED,
    KYC_STATUS_REJECTED,
    KYC_STATUS_CANCELLED,
  ];

  static final $core.List<KYCStatus?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static KYCStatus? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const KYCStatus._(super.value, super.name);
}

/// KYCField 是申請上一個欄位，值與 KYCApplication 的欄位路徑一對一（名稱同樣是 snake_case，巢狀路徑的 . 換成 _：
/// KYC_FIELD_BUSINESS_TAX_ID 是 business.tax_id）。退回時指出有問題的欄位（KYCIssue.field）、還缺的
/// 欄位（KYCApplication.missing_fields）與送出時 BadRequest 的 field 都用這一套。
class KYCField extends $pb.ProtobufEnum {
  static const KYCField KYC_FIELD_UNSPECIFIED =
      KYCField._(0, _omitEnumNames ? '' : 'KYC_FIELD_UNSPECIFIED');
  static const KYCField KYC_FIELD_PRODUCT_TYPE =
      KYCField._(1, _omitEnumNames ? '' : 'KYC_FIELD_PRODUCT_TYPE');
  static const KYCField KYC_FIELD_WEBSITE_URL =
      KYCField._(2, _omitEnumNames ? '' : 'KYC_FIELD_WEBSITE_URL');
  static const KYCField KYC_FIELD_BUSINESS_COMPANY_NAME =
      KYCField._(3, _omitEnumNames ? '' : 'KYC_FIELD_BUSINESS_COMPANY_NAME');
  static const KYCField KYC_FIELD_BUSINESS_TAX_ID =
      KYCField._(4, _omitEnumNames ? '' : 'KYC_FIELD_BUSINESS_TAX_ID');
  static const KYCField KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE = KYCField._(
      5, _omitEnumNames ? '' : 'KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE');
  static const KYCField KYC_FIELD_BUSINESS_COMPANY_PHONE =
      KYCField._(6, _omitEnumNames ? '' : 'KYC_FIELD_BUSINESS_COMPANY_PHONE');
  static const KYCField KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS = KYCField._(
      7, _omitEnumNames ? '' : 'KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS');
  static const KYCField KYC_FIELD_BUSINESS_COMPANY_ADDRESS =
      KYCField._(8, _omitEnumNames ? '' : 'KYC_FIELD_BUSINESS_COMPANY_ADDRESS');

  static const $core.List<KYCField> values = <KYCField>[
    KYC_FIELD_UNSPECIFIED,
    KYC_FIELD_PRODUCT_TYPE,
    KYC_FIELD_WEBSITE_URL,
    KYC_FIELD_BUSINESS_COMPANY_NAME,
    KYC_FIELD_BUSINESS_TAX_ID,
    KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE,
    KYC_FIELD_BUSINESS_COMPANY_PHONE,
    KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS,
    KYC_FIELD_BUSINESS_COMPANY_ADDRESS,
  ];

  static final $core.List<KYCField?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 8);
  static KYCField? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const KYCField._(super.value, super.name);
}

/// KYCIssueCode 是退回時一個問題的原因類別：封閉集合，client 可以依它分支；具體的說明在 KYCIssue.message。
class KYCIssueCode extends $pb.ProtobufEnum {
  static const KYCIssueCode KYC_ISSUE_CODE_UNSPECIFIED =
      KYCIssueCode._(0, _omitEnumNames ? '' : 'KYC_ISSUE_CODE_UNSPECIFIED');

  /// 看不清楚（圖片模糊、反光、被遮住）。
  static const KYCIssueCode KYC_ISSUE_CODE_UNREADABLE =
      KYCIssueCode._(1, _omitEnumNames ? '' : 'KYC_ISSUE_CODE_UNREADABLE');

  /// 與其他資料或登記不一致。
  static const KYCIssueCode KYC_ISSUE_CODE_MISMATCH =
      KYCIssueCode._(2, _omitEnumNames ? '' : 'KYC_ISSUE_CODE_MISMATCH');

  /// 已過期。
  static const KYCIssueCode KYC_ISSUE_CODE_EXPIRED =
      KYCIssueCode._(3, _omitEnumNames ? '' : 'KYC_ISSUE_CODE_EXPIRED');

  /// 缺少。
  static const KYCIssueCode KYC_ISSUE_CODE_MISSING =
      KYCIssueCode._(4, _omitEnumNames ? '' : 'KYC_ISSUE_CODE_MISSING');

  /// 格式或內容不符規定。
  static const KYCIssueCode KYC_ISSUE_CODE_INVALID =
      KYCIssueCode._(5, _omitEnumNames ? '' : 'KYC_ISSUE_CODE_INVALID');

  /// 其他，靠 message 說明。
  static const KYCIssueCode KYC_ISSUE_CODE_OTHER =
      KYCIssueCode._(6, _omitEnumNames ? '' : 'KYC_ISSUE_CODE_OTHER');

  static const $core.List<KYCIssueCode> values = <KYCIssueCode>[
    KYC_ISSUE_CODE_UNSPECIFIED,
    KYC_ISSUE_CODE_UNREADABLE,
    KYC_ISSUE_CODE_MISMATCH,
    KYC_ISSUE_CODE_EXPIRED,
    KYC_ISSUE_CODE_MISSING,
    KYC_ISSUE_CODE_INVALID,
    KYC_ISSUE_CODE_OTHER,
  ];

  static final $core.List<KYCIssueCode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 6);
  static KYCIssueCode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const KYCIssueCode._(super.value, super.name);
}

/// OnboardingReturnDestination 是開通結束後金流商把賣家送回的頁面；網址由伺服器依 PUBLIC_WEB_ORIGIN 組，client 不傳網址。
class OnboardingReturnDestination extends $pb.ProtobufEnum {
  static const OnboardingReturnDestination
      ONBOARDING_RETURN_DESTINATION_UNSPECIFIED = OnboardingReturnDestination._(
          0, _omitEnumNames ? '' : 'ONBOARDING_RETURN_DESTINATION_UNSPECIFIED');

  /// 網站賣家中心的認證頁：完成回到 ?payment=return，連結過期回到 ?payment=refresh。
  static const OnboardingReturnDestination
      ONBOARDING_RETURN_DESTINATION_WEBSITE_CERTIFICATION =
      OnboardingReturnDestination._(
          1,
          _omitEnumNames
              ? ''
              : 'ONBOARDING_RETURN_DESTINATION_WEBSITE_CERTIFICATION');

  /// 網站給賣家 App 的回跳頁（請回到賣家 App）：完成回到 ?state=done，連結過期回到 ?state=expired。
  static const OnboardingReturnDestination
      ONBOARDING_RETURN_DESTINATION_SELLER_APP = OnboardingReturnDestination._(
          2, _omitEnumNames ? '' : 'ONBOARDING_RETURN_DESTINATION_SELLER_APP');

  static const $core.List<OnboardingReturnDestination> values =
      <OnboardingReturnDestination>[
    ONBOARDING_RETURN_DESTINATION_UNSPECIFIED,
    ONBOARDING_RETURN_DESTINATION_WEBSITE_CERTIFICATION,
    ONBOARDING_RETURN_DESTINATION_SELLER_APP,
  ];

  static final $core.List<OnboardingReturnDestination?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static OnboardingReturnDestination? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const OnboardingReturnDestination._(super.value, super.name);
}

/// ViolationSeverity 是認定套用的嚴重度，也是案件的嚴重度（開案時決定，之後只經 ChangeCaseSeverity 修改）。
class ViolationSeverity extends $pb.ProtobufEnum {
  static const ViolationSeverity VIOLATION_SEVERITY_UNSPECIFIED =
      ViolationSeverity._(
          0, _omitEnumNames ? '' : 'VIOLATION_SEVERITY_UNSPECIFIED');
  static const ViolationSeverity VIOLATION_SEVERITY_LOW =
      ViolationSeverity._(1, _omitEnumNames ? '' : 'VIOLATION_SEVERITY_LOW');
  static const ViolationSeverity VIOLATION_SEVERITY_MEDIUM =
      ViolationSeverity._(2, _omitEnumNames ? '' : 'VIOLATION_SEVERITY_MEDIUM');
  static const ViolationSeverity VIOLATION_SEVERITY_HIGH =
      ViolationSeverity._(3, _omitEnumNames ? '' : 'VIOLATION_SEVERITY_HIGH');
  static const ViolationSeverity VIOLATION_SEVERITY_CRITICAL =
      ViolationSeverity._(
          4, _omitEnumNames ? '' : 'VIOLATION_SEVERITY_CRITICAL');

  static const $core.List<ViolationSeverity> values = <ViolationSeverity>[
    VIOLATION_SEVERITY_UNSPECIFIED,
    VIOLATION_SEVERITY_LOW,
    VIOLATION_SEVERITY_MEDIUM,
    VIOLATION_SEVERITY_HIGH,
    VIOLATION_SEVERITY_CRITICAL,
  ];

  static final $core.List<ViolationSeverity?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static ViolationSeverity? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ViolationSeverity._(super.value, super.name);
}

/// RevokeReason 是撤銷措施或認定的原因。
class RevokeReason extends $pb.ProtobufEnum {
  static const RevokeReason REVOKE_REASON_UNSPECIFIED =
      RevokeReason._(0, _omitEnumNames ? '' : 'REVOKE_REASON_UNSPECIFIED');

  /// 接受申覆；只由裁定申覆寫入。
  static const RevokeReason REVOKE_REASON_APPEAL_ACCEPTED =
      RevokeReason._(1, _omitEnumNames ? '' : 'REVOKE_REASON_APPEAL_ACCEPTED');

  /// 平台更正誤判。
  static const RevokeReason REVOKE_REASON_ADMIN_CORRECTION =
      RevokeReason._(2, _omitEnumNames ? '' : 'REVOKE_REASON_ADMIN_CORRECTION');

  /// 主管機關或法院的決定。
  static const RevokeReason REVOKE_REASON_EXTERNAL_DECISION = RevokeReason._(
      3, _omitEnumNames ? '' : 'REVOKE_REASON_EXTERNAL_DECISION');

  /// 其他原因。
  static const RevokeReason REVOKE_REASON_OTHER =
      RevokeReason._(4, _omitEnumNames ? '' : 'REVOKE_REASON_OTHER');

  /// 措施引用的認定被撤銷，措施連帶撤銷；只由連帶撤銷寫入。
  static const RevokeReason REVOKE_REASON_FINDING_REVOKED =
      RevokeReason._(5, _omitEnumNames ? '' : 'REVOKE_REASON_FINDING_REVOKED');

  /// 關聯帳號的終止（TerminationGround.LINKED_ACCOUNT）所依據的來源終止被撤銷，連帶撤銷；只由連帶撤銷寫入。
  static const RevokeReason REVOKE_REASON_SOURCE_REVOKED =
      RevokeReason._(6, _omitEnumNames ? '' : 'REVOKE_REASON_SOURCE_REVOKED');

  static const $core.List<RevokeReason> values = <RevokeReason>[
    REVOKE_REASON_UNSPECIFIED,
    REVOKE_REASON_APPEAL_ACCEPTED,
    REVOKE_REASON_ADMIN_CORRECTION,
    REVOKE_REASON_EXTERNAL_DECISION,
    REVOKE_REASON_OTHER,
    REVOKE_REASON_FINDING_REVOKED,
    REVOKE_REASON_SOURCE_REVOKED,
  ];

  static final $core.List<RevokeReason?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 6);
  static RevokeReason? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const RevokeReason._(super.value, super.name);
}

/// ViolationStatus 是認定（違規）的狀態。
class ViolationStatus extends $pb.ProtobufEnum {
  static const ViolationStatus VIOLATION_STATUS_UNSPECIFIED = ViolationStatus._(
      0, _omitEnumNames ? '' : 'VIOLATION_STATUS_UNSPECIFIED');
  static const ViolationStatus VIOLATION_STATUS_ENFORCED =
      ViolationStatus._(1, _omitEnumNames ? '' : 'VIOLATION_STATUS_ENFORCED');

  /// 已撤銷（平台更正、接受申覆或主管機關的決定）。
  static const ViolationStatus VIOLATION_STATUS_REVOKED =
      ViolationStatus._(2, _omitEnumNames ? '' : 'VIOLATION_STATUS_REVOKED');

  static const $core.List<ViolationStatus> values = <ViolationStatus>[
    VIOLATION_STATUS_UNSPECIFIED,
    VIOLATION_STATUS_ENFORCED,
    VIOLATION_STATUS_REVOKED,
  ];

  static final $core.List<ViolationStatus?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static ViolationStatus? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ViolationStatus._(super.value, super.name);
}

/// MeasureKind 是措施的種類（條款第十七條）。
class MeasureKind extends $pb.ProtobufEnum {
  static const MeasureKind MEASURE_KIND_UNSPECIFIED =
      MeasureKind._(0, _omitEnumNames ? '' : 'MEASURE_KIND_UNSPECIFIED');

  /// 沒有限制，也沒有期間。
  static const MeasureKind MEASURE_KIND_WARNING =
      MeasureKind._(1, _omitEnumNames ? '' : 'MEASURE_KIND_WARNING');

  /// 帳號在期間內被限制。
  static const MeasureKind MEASURE_KIND_SUSPENSION =
      MeasureKind._(2, _omitEnumNames ? '' : 'MEASURE_KIND_SUSPENSION');

  /// 終止賣家合作條款（第二十一條）。生效時（period.start_time）店家暫停營業，未結訂單完成後店家關閉；沒有固定結束時間，
  /// 也沒有解除請求、複審或結束，只能由撤銷、申覆成立解除。事由看 Measure.termination_ground；申覆期間到 appeal_deadline_time 為止。
  static const MeasureKind MEASURE_KIND_TERMINATION =
      MeasureKind._(3, _omitEnumNames ? '' : 'MEASURE_KIND_TERMINATION');

  /// 內容下架：店家指定的內容（貼文、留言、討論區留言）不再公開；建立即生效，沒有期間、不限制帳號，也不影響店家的曝光。對象看 Measure.contents，建立後不能改，
  /// 要改就撤銷再建立；內容只能由撤銷或申覆成立恢復。
  static const MeasureKind MEASURE_KIND_CONTENT_TAKEDOWN =
      MeasureKind._(4, _omitEnumNames ? '' : 'MEASURE_KIND_CONTENT_TAKEDOWN');

  static const $core.List<MeasureKind> values = <MeasureKind>[
    MEASURE_KIND_UNSPECIFIED,
    MEASURE_KIND_WARNING,
    MEASURE_KIND_SUSPENSION,
    MEASURE_KIND_TERMINATION,
    MEASURE_KIND_CONTENT_TAKEDOWN,
  ];

  static final $core.List<MeasureKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static MeasureKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const MeasureKind._(super.value, super.name);
}

/// ContentKind 是內容下架措施對象的種類，對應社群內容的三種寫入。
class ContentKind extends $pb.ProtobufEnum {
  static const ContentKind CONTENT_KIND_UNSPECIFIED =
      ContentKind._(0, _omitEnumNames ? '' : 'CONTENT_KIND_UNSPECIFIED');

  /// 店家貼文。
  static const ContentKind CONTENT_KIND_POST =
      ContentKind._(1, _omitEnumNames ? '' : 'CONTENT_KIND_POST');

  /// 貼文底下的留言。
  static const ContentKind CONTENT_KIND_COMMENT =
      ContentKind._(2, _omitEnumNames ? '' : 'CONTENT_KIND_COMMENT');

  /// 討論區留言。
  static const ContentKind CONTENT_KIND_FORUM_ENTRY =
      ContentKind._(3, _omitEnumNames ? '' : 'CONTENT_KIND_FORUM_ENTRY');

  /// 店家寄出的聊天訊息。
  static const ContentKind CONTENT_KIND_CHAT_MESSAGE =
      ContentKind._(4, _omitEnumNames ? '' : 'CONTENT_KIND_CHAT_MESSAGE');

  /// 店家對評價的回覆（ID 是評價的 ID）。
  static const ContentKind CONTENT_KIND_REVIEW_REPLY =
      ContentKind._(5, _omitEnumNames ? '' : 'CONTENT_KIND_REVIEW_REPLY');
  static const ContentKind CONTENT_KIND_PRODUCT =
      ContentKind._(6, _omitEnumNames ? '' : 'CONTENT_KIND_PRODUCT');

  static const $core.List<ContentKind> values = <ContentKind>[
    CONTENT_KIND_UNSPECIFIED,
    CONTENT_KIND_POST,
    CONTENT_KIND_COMMENT,
    CONTENT_KIND_FORUM_ENTRY,
    CONTENT_KIND_CHAT_MESSAGE,
    CONTENT_KIND_REVIEW_REPLY,
    CONTENT_KIND_PRODUCT,
  ];

  static final $core.List<ContentKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 6);
  static ContentKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ContentKind._(super.value, super.name);
}

/// ContentSnapshotState 是內容下架對象上處分依據快照的狀態。
class ContentSnapshotState extends $pb.ProtobufEnum {
  static const ContentSnapshotState CONTENT_SNAPSHOT_STATE_UNSPECIFIED =
      ContentSnapshotState._(
          0, _omitEnumNames ? '' : 'CONTENT_SNAPSHOT_STATE_UNSPECIFIED');

  /// 快照在：excerpt、authored_time 與連結目標都有值。
  static const ContentSnapshotState CONTENT_SNAPSHOT_STATE_CAPTURED =
      ContentSnapshotState._(
          1, _omitEnumNames ? '' : 'CONTENT_SNAPSHOT_STATE_CAPTURED');

  /// 快照已依保留期（措施撤銷後 184 天）或店家退場清空；沒有 excerpt、authored_time 與連結目標。
  static const ContentSnapshotState CONTENT_SNAPSHOT_STATE_CLEARED =
      ContentSnapshotState._(
          2, _omitEnumNames ? '' : 'CONTENT_SNAPSHOT_STATE_CLEARED');
  static const ContentSnapshotState CONTENT_SNAPSHOT_STATE_OWNER_HELD =
      ContentSnapshotState._(
          3, _omitEnumNames ? '' : 'CONTENT_SNAPSHOT_STATE_OWNER_HELD');

  static const $core.List<ContentSnapshotState> values = <ContentSnapshotState>[
    CONTENT_SNAPSHOT_STATE_UNSPECIFIED,
    CONTENT_SNAPSHOT_STATE_CAPTURED,
    CONTENT_SNAPSHOT_STATE_CLEARED,
    CONTENT_SNAPSHOT_STATE_OWNER_HELD,
  ];

  static final $core.List<ContentSnapshotState?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static ContentSnapshotState? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ContentSnapshotState._(super.value, super.name);
}

/// MeasureBasis 是措施的依據：VIOLATION 依據違規的認定（有固定期間的處分），RISK 依據條款第 17.1 條的風險類型或第 17.5 條
/// 的外部要求（沒有固定期間時由平台定期複審），CONTRACT 依據契約條款（只配終止合作，無過錯或與認定無關）。
class MeasureBasis extends $pb.ProtobufEnum {
  static const MeasureBasis MEASURE_BASIS_UNSPECIFIED =
      MeasureBasis._(0, _omitEnumNames ? '' : 'MEASURE_BASIS_UNSPECIFIED');
  static const MeasureBasis MEASURE_BASIS_VIOLATION =
      MeasureBasis._(1, _omitEnumNames ? '' : 'MEASURE_BASIS_VIOLATION');
  static const MeasureBasis MEASURE_BASIS_RISK =
      MeasureBasis._(2, _omitEnumNames ? '' : 'MEASURE_BASIS_RISK');

  /// 終止合作依據賣家合作條款第 21 條，沒有認定也沒有風險類型。
  static const MeasureBasis MEASURE_BASIS_CONTRACT =
      MeasureBasis._(3, _omitEnumNames ? '' : 'MEASURE_BASIS_CONTRACT');

  static const $core.List<MeasureBasis> values = <MeasureBasis>[
    MEASURE_BASIS_UNSPECIFIED,
    MEASURE_BASIS_VIOLATION,
    MEASURE_BASIS_RISK,
    MEASURE_BASIS_CONTRACT,
  ];

  static final $core.List<MeasureBasis?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static MeasureBasis? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const MeasureBasis._(super.value, super.name);
}

/// RiskGround 是 RISK 措施的風險類型（條款第 17.1 條）與外部要求（第 17.5 條）。
class RiskGround extends $pb.ProtobufEnum {
  static const RiskGround RISK_GROUND_UNSPECIFIED =
      RiskGround._(0, _omitEnumNames ? '' : 'RISK_GROUND_UNSPECIFIED');

  /// 交易風險。
  static const RiskGround RISK_GROUND_TRANSACTION =
      RiskGround._(1, _omitEnumNames ? '' : 'RISK_GROUND_TRANSACTION');

  /// 食品安全風險。
  static const RiskGround RISK_GROUND_FOOD_SAFETY =
      RiskGround._(2, _omitEnumNames ? '' : 'RISK_GROUND_FOOD_SAFETY');

  /// 詐欺風險。
  static const RiskGround RISK_GROUND_FRAUD =
      RiskGround._(3, _omitEnumNames ? '' : 'RISK_GROUND_FRAUD');

  /// 個人資料風險。
  static const RiskGround RISK_GROUND_PERSONAL_DATA =
      RiskGround._(4, _omitEnumNames ? '' : 'RISK_GROUND_PERSONAL_DATA');

  /// 侵權風險。
  static const RiskGround RISK_GROUND_INFRINGEMENT =
      RiskGround._(5, _omitEnumNames ? '' : 'RISK_GROUND_INFRINGEMENT');

  /// 資安風險。
  static const RiskGround RISK_GROUND_SECURITY =
      RiskGround._(6, _omitEnumNames ? '' : 'RISK_GROUND_SECURITY');

  /// 履約風險。
  static const RiskGround RISK_GROUND_FULFILLMENT =
      RiskGround._(7, _omitEnumNames ? '' : 'RISK_GROUND_FULFILLMENT');

  /// 主管機關或司法機關的要求（第 17.5 條）。
  static const RiskGround RISK_GROUND_EXTERNAL_ORDER =
      RiskGround._(8, _omitEnumNames ? '' : 'RISK_GROUND_EXTERNAL_ORDER');

  static const $core.List<RiskGround> values = <RiskGround>[
    RISK_GROUND_UNSPECIFIED,
    RISK_GROUND_TRANSACTION,
    RISK_GROUND_FOOD_SAFETY,
    RISK_GROUND_FRAUD,
    RISK_GROUND_PERSONAL_DATA,
    RISK_GROUND_INFRINGEMENT,
    RISK_GROUND_SECURITY,
    RISK_GROUND_FULFILLMENT,
    RISK_GROUND_EXTERNAL_ORDER,
  ];

  static final $core.List<RiskGround?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 8);
  static RiskGround? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const RiskGround._(super.value, super.name);
}

/// MeasureState 是措施此刻的狀態，由伺服器在讀取時推導，不儲存：時間到了不改變 etag，只改變 state。
class MeasureState extends $pb.ProtobufEnum {
  static const MeasureState MEASURE_STATE_UNSPECIFIED =
      MeasureState._(0, _omitEnumNames ? '' : 'MEASURE_STATE_UNSPECIFIED');

  /// 警告或內容下架，未撤銷（不是「生效中」，沒有限制）。
  static const MeasureState MEASURE_STATE_ISSUED =
      MeasureState._(1, _omitEnumNames ? '' : 'MEASURE_STATE_ISSUED');

  /// 停權生效中。終止合作生效後（含店家已關閉）也是 ACTIVE。
  static const MeasureState MEASURE_STATE_ACTIVE =
      MeasureState._(2, _omitEnumNames ? '' : 'MEASURE_STATE_ACTIVE');

  /// 停權已結束（到期或平台結束）。
  static const MeasureState MEASURE_STATE_ENDED =
      MeasureState._(3, _omitEnumNames ? '' : 'MEASURE_STATE_ENDED');

  /// 措施已撤銷。
  static const MeasureState MEASURE_STATE_REVOKED =
      MeasureState._(4, _omitEnumNames ? '' : 'MEASURE_STATE_REVOKED');

  /// 已建立、還沒到開始時間（period.start_time 在未來）；目前只有預告終止（TerminationGround.NOTICE）。此時帳號不受限制。
  /// 預告期內店家關閉，措施直接變 ENDED，不會變 ACTIVE。
  static const MeasureState MEASURE_STATE_SCHEDULED =
      MeasureState._(5, _omitEnumNames ? '' : 'MEASURE_STATE_SCHEDULED');

  static const $core.List<MeasureState> values = <MeasureState>[
    MEASURE_STATE_UNSPECIFIED,
    MEASURE_STATE_ISSUED,
    MEASURE_STATE_ACTIVE,
    MEASURE_STATE_ENDED,
    MEASURE_STATE_REVOKED,
    MEASURE_STATE_SCHEDULED,
  ];

  static final $core.List<MeasureState?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static MeasureState? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const MeasureState._(super.value, super.name);
}

/// MeasureRequestKind 是措施上請求的種類。
class MeasureRequestKind extends $pb.ProtobufEnum {
  static const MeasureRequestKind MEASURE_REQUEST_KIND_UNSPECIFIED =
      MeasureRequestKind._(
          0, _omitEnumNames ? '' : 'MEASURE_REQUEST_KIND_UNSPECIFIED');

  /// 對措施本身的決定提出異議；接受時措施撤銷、效果解除。
  static const MeasureRequestKind MEASURE_REQUEST_KIND_APPEAL =
      MeasureRequestKind._(
          1, _omitEnumNames ? '' : 'MEASURE_REQUEST_KIND_APPEAL');

  /// 完成補救後請求解除（只有 RISK 依據的措施）；接受時措施結束（state 變 ENDED、期間結束在接受的當下），不是撤銷，
  /// 措施的依據與認定都不變，仍可申覆。
  static const MeasureRequestKind MEASURE_REQUEST_KIND_REMEDIATION =
      MeasureRequestKind._(
          2, _omitEnumNames ? '' : 'MEASURE_REQUEST_KIND_REMEDIATION');

  static const $core.List<MeasureRequestKind> values = <MeasureRequestKind>[
    MEASURE_REQUEST_KIND_UNSPECIFIED,
    MEASURE_REQUEST_KIND_APPEAL,
    MEASURE_REQUEST_KIND_REMEDIATION,
  ];

  static final $core.List<MeasureRequestKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static MeasureRequestKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const MeasureRequestKind._(super.value, super.name);
}

/// MeasureRequestState 是措施上請求（申覆與解除請求）的狀態；由伺服器推導（措施已不在生效中而仍待處理的解除請求是 CLOSED，見
/// MeasureRequestCloseCause）。ACCEPTED 的效果看 MeasureRequest.kind。
class MeasureRequestState extends $pb.ProtobufEnum {
  static const MeasureRequestState MEASURE_REQUEST_STATE_UNSPECIFIED =
      MeasureRequestState._(
          0, _omitEnumNames ? '' : 'MEASURE_REQUEST_STATE_UNSPECIFIED');
  static const MeasureRequestState MEASURE_REQUEST_STATE_PENDING =
      MeasureRequestState._(
          1, _omitEnumNames ? '' : 'MEASURE_REQUEST_STATE_PENDING');
  static const MeasureRequestState MEASURE_REQUEST_STATE_ACCEPTED =
      MeasureRequestState._(
          2, _omitEnumNames ? '' : 'MEASURE_REQUEST_STATE_ACCEPTED');
  static const MeasureRequestState MEASURE_REQUEST_STATE_REJECTED =
      MeasureRequestState._(
          3, _omitEnumNames ? '' : 'MEASURE_REQUEST_STATE_REJECTED');

  /// 請求沒有經裁定就結案，原因看 MeasureRequest.close_cause。
  static const MeasureRequestState MEASURE_REQUEST_STATE_CLOSED =
      MeasureRequestState._(
          4, _omitEnumNames ? '' : 'MEASURE_REQUEST_STATE_CLOSED');

  static const $core.List<MeasureRequestState> values = <MeasureRequestState>[
    MEASURE_REQUEST_STATE_UNSPECIFIED,
    MEASURE_REQUEST_STATE_PENDING,
    MEASURE_REQUEST_STATE_ACCEPTED,
    MEASURE_REQUEST_STATE_REJECTED,
    MEASURE_REQUEST_STATE_CLOSED,
  ];

  static final $core.List<MeasureRequestState?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static MeasureRequestState? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const MeasureRequestState._(super.value, super.name);
}

/// RemediationUnavailableReason 是賣家此刻不能請求解除的原因（RemediationUnavailability.reason）。client 用它分支，不用它組顯示文字。
class RemediationUnavailableReason extends $pb.ProtobufEnum {
  static const RemediationUnavailableReason
      REMEDIATION_UNAVAILABLE_REASON_UNSPECIFIED =
      RemediationUnavailableReason._(0,
          _omitEnumNames ? '' : 'REMEDIATION_UNAVAILABLE_REASON_UNSPECIFIED');

  /// 有待處理的解除請求。
  static const RemediationUnavailableReason
      REMEDIATION_UNAVAILABLE_REASON_REMEDIATION_PENDING =
      RemediationUnavailableReason._(
          1,
          _omitEnumNames
              ? ''
              : 'REMEDIATION_UNAVAILABLE_REASON_REMEDIATION_PENDING');

  /// 有待處理的申覆。
  static const RemediationUnavailableReason
      REMEDIATION_UNAVAILABLE_REASON_APPEAL_PENDING =
      RemediationUnavailableReason._(
          2,
          _omitEnumNames
              ? ''
              : 'REMEDIATION_UNAVAILABLE_REASON_APPEAL_PENDING');

  /// 在解除請求的冷卻期內，到 Measure.next_remediation_time 可以再提出。
  static const RemediationUnavailableReason
      REMEDIATION_UNAVAILABLE_REASON_COOLDOWN = RemediationUnavailableReason._(
          3, _omitEnumNames ? '' : 'REMEDIATION_UNAVAILABLE_REASON_COOLDOWN');

  /// 措施的依據不是風險類型（VIOLATION 依據沒有解除請求入口）。
  static const RemediationUnavailableReason
      REMEDIATION_UNAVAILABLE_REASON_NOT_RISK = RemediationUnavailableReason._(
          4, _omitEnumNames ? '' : 'REMEDIATION_UNAVAILABLE_REASON_NOT_RISK');

  /// 措施不在生效中（已撤銷、已結束或是警告）。
  static const RemediationUnavailableReason
      REMEDIATION_UNAVAILABLE_REASON_NOT_ACTIVE =
      RemediationUnavailableReason._(
          5, _omitEnumNames ? '' : 'REMEDIATION_UNAVAILABLE_REASON_NOT_ACTIVE');

  static const $core.List<RemediationUnavailableReason> values =
      <RemediationUnavailableReason>[
    REMEDIATION_UNAVAILABLE_REASON_UNSPECIFIED,
    REMEDIATION_UNAVAILABLE_REASON_REMEDIATION_PENDING,
    REMEDIATION_UNAVAILABLE_REASON_APPEAL_PENDING,
    REMEDIATION_UNAVAILABLE_REASON_COOLDOWN,
    REMEDIATION_UNAVAILABLE_REASON_NOT_RISK,
    REMEDIATION_UNAVAILABLE_REASON_NOT_ACTIVE,
  ];

  static final $core.List<RemediationUnavailableReason?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static RemediationUnavailableReason? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const RemediationUnavailableReason._(super.value, super.name);
}

/// TerminationGround 是終止合作（MeasureKind.TERMINATION）的事由，對應賣家合作條款第 21.2、21.3 條。
class TerminationGround extends $pb.ProtobufEnum {
  static const TerminationGround TERMINATION_GROUND_UNSPECIFIED =
      TerminationGround._(
          0, _omitEnumNames ? '' : 'TERMINATION_GROUND_UNSPECIFIED');

  /// 甲方預告終止，建立後 30 日生效（period.start_time）；預告期間店家照常營業，賣家可申覆。無過錯，
  /// 依據是 CONTRACT；不禁止賣家日後重新申請開店，不取身分快照。
  static const TerminationGround TERMINATION_GROUND_NOTICE =
      TerminationGround._(1, _omitEnumNames ? '' : 'TERMINATION_GROUND_NOTICE');

  /// 第 21.3 條第 1 款，立即生效。依據是 VIOLATION，至少引用一筆已存在 7 日以上、未撤銷的認定。
  static const TerminationGround TERMINATION_GROUND_MATERIAL_BREACH =
      TerminationGround._(
          2, _omitEnumNames ? '' : 'TERMINATION_GROUND_MATERIAL_BREACH');

  /// 第 21.3 條，立即生效。
  static const TerminationGround TERMINATION_GROUND_CEASED_BUSINESS =
      TerminationGround._(
          3, _omitEnumNames ? '' : 'TERMINATION_GROUND_CEASED_BUSINESS');

  /// 第 21.3 條，立即生效。
  static const TerminationGround TERMINATION_GROUND_DISSOLUTION =
      TerminationGround._(
          4, _omitEnumNames ? '' : 'TERMINATION_GROUND_DISSOLUTION');

  /// 第 21.3 條，立即生效。
  static const TerminationGround TERMINATION_GROUND_BANKRUPTCY =
      TerminationGround._(
          5, _omitEnumNames ? '' : 'TERMINATION_GROUND_BANKRUPTCY');

  /// 第 21.3 條，立即生效。
  static const TerminationGround TERMINATION_GROUND_LICENSE_REVOKED =
      TerminationGround._(
          6, _omitEnumNames ? '' : 'TERMINATION_GROUND_LICENSE_REVOKED');

  /// 第 21.3 條，立即生效。
  static const TerminationGround TERMINATION_GROUND_FOOD_SAFETY_INCIDENT =
      TerminationGround._(
          7, _omitEnumNames ? '' : 'TERMINATION_GROUND_FOOD_SAFETY_INCIDENT');

  /// 第 21.3 條，立即生效。
  static const TerminationGround TERMINATION_GROUND_FRAUD =
      TerminationGround._(8, _omitEnumNames ? '' : 'TERMINATION_GROUND_FRAUD');

  /// 第 21.3 條，立即生效。
  static const TerminationGround TERMINATION_GROUND_PLATFORM_SECURITY =
      TerminationGround._(
          9, _omitEnumNames ? '' : 'TERMINATION_GROUND_PLATFORM_SECURITY');

  /// 第 21.3 條，立即生效。
  static const TerminationGround TERMINATION_GROUND_OTHER_SERIOUS =
      TerminationGround._(
          10, _omitEnumNames ? '' : 'TERMINATION_GROUND_OTHER_SERIOUS');

  /// 與另一個帳號的終止（來源措施）使用同一個統一編號，立即生效；來源措施撤銷時一併撤銷
  /// （RevokeReason.SOURCE_REVOKED）。賣家可對這筆單獨申覆。
  static const TerminationGround TERMINATION_GROUND_LINKED_ACCOUNT =
      TerminationGround._(
          11, _omitEnumNames ? '' : 'TERMINATION_GROUND_LINKED_ACCOUNT');

  static const $core.List<TerminationGround> values = <TerminationGround>[
    TERMINATION_GROUND_UNSPECIFIED,
    TERMINATION_GROUND_NOTICE,
    TERMINATION_GROUND_MATERIAL_BREACH,
    TERMINATION_GROUND_CEASED_BUSINESS,
    TERMINATION_GROUND_DISSOLUTION,
    TERMINATION_GROUND_BANKRUPTCY,
    TERMINATION_GROUND_LICENSE_REVOKED,
    TERMINATION_GROUND_FOOD_SAFETY_INCIDENT,
    TERMINATION_GROUND_FRAUD,
    TERMINATION_GROUND_PLATFORM_SECURITY,
    TERMINATION_GROUND_OTHER_SERIOUS,
    TERMINATION_GROUND_LINKED_ACCOUNT,
  ];

  static final $core.List<TerminationGround?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 11);
  static TerminationGround? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const TerminationGround._(super.value, super.name);
}

/// AppealUnavailableReason 是賣家此刻不能對措施提出申覆的原因（AppealUnavailability.reason），依優先序排列；空表示可以申覆。
/// client 用它分支，不用它組顯示文字。
class AppealUnavailableReason extends $pb.ProtobufEnum {
  static const AppealUnavailableReason APPEAL_UNAVAILABLE_REASON_UNSPECIFIED =
      AppealUnavailableReason._(
          0, _omitEnumNames ? '' : 'APPEAL_UNAVAILABLE_REASON_UNSPECIFIED');

  /// 措施已撤銷。
  static const AppealUnavailableReason APPEAL_UNAVAILABLE_REASON_REVOKED =
      AppealUnavailableReason._(
          1, _omitEnumNames ? '' : 'APPEAL_UNAVAILABLE_REASON_REVOKED');

  /// 同一措施只能申覆一次。
  static const AppealUnavailableReason
      APPEAL_UNAVAILABLE_REASON_ALREADY_APPEALED = AppealUnavailableReason._(2,
          _omitEnumNames ? '' : 'APPEAL_UNAVAILABLE_REASON_ALREADY_APPEALED');

  /// 終止合作的申覆期間已結束（Measure.appeal_deadline_time）。
  static const AppealUnavailableReason
      APPEAL_UNAVAILABLE_REASON_APPEAL_WINDOW_ENDED = AppealUnavailableReason._(
          3,
          _omitEnumNames
              ? ''
              : 'APPEAL_UNAVAILABLE_REASON_APPEAL_WINDOW_ENDED');

  /// 措施上有待處理的請求（申覆或解除請求）。
  static const AppealUnavailableReason
      APPEAL_UNAVAILABLE_REASON_REQUEST_PENDING = AppealUnavailableReason._(
          4, _omitEnumNames ? '' : 'APPEAL_UNAVAILABLE_REASON_REQUEST_PENDING');

  static const $core.List<AppealUnavailableReason> values =
      <AppealUnavailableReason>[
    APPEAL_UNAVAILABLE_REASON_UNSPECIFIED,
    APPEAL_UNAVAILABLE_REASON_REVOKED,
    APPEAL_UNAVAILABLE_REASON_ALREADY_APPEALED,
    APPEAL_UNAVAILABLE_REASON_APPEAL_WINDOW_ENDED,
    APPEAL_UNAVAILABLE_REASON_REQUEST_PENDING,
  ];

  static final $core.List<AppealUnavailableReason?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static AppealUnavailableReason? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const AppealUnavailableReason._(super.value, super.name);
}

/// MeasureRequestCloseCause 是請求以 CLOSED 結案的原因。
class MeasureRequestCloseCause extends $pb.ProtobufEnum {
  static const MeasureRequestCloseCause
      MEASURE_REQUEST_CLOSE_CAUSE_UNSPECIFIED = MeasureRequestCloseCause._(
          0, _omitEnumNames ? '' : 'MEASURE_REQUEST_CLOSE_CAUSE_UNSPECIFIED');

  /// 措施被撤銷，待處理的請求由平台結案。
  static const MeasureRequestCloseCause MEASURE_REQUEST_CLOSE_CAUSE_REVOKED =
      MeasureRequestCloseCause._(
          1, _omitEnumNames ? '' : 'MEASURE_REQUEST_CLOSE_CAUSE_REVOKED');

  /// 措施已結束（到期或縮短到期），待處理的解除請求失去標的，由系統結案。
  static const MeasureRequestCloseCause MEASURE_REQUEST_CLOSE_CAUSE_ENDED =
      MeasureRequestCloseCause._(
          2, _omitEnumNames ? '' : 'MEASURE_REQUEST_CLOSE_CAUSE_ENDED');

  static const $core.List<MeasureRequestCloseCause> values =
      <MeasureRequestCloseCause>[
    MEASURE_REQUEST_CLOSE_CAUSE_UNSPECIFIED,
    MEASURE_REQUEST_CLOSE_CAUSE_REVOKED,
    MEASURE_REQUEST_CLOSE_CAUSE_ENDED,
  ];

  static final $core.List<MeasureRequestCloseCause?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static MeasureRequestCloseCause? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const MeasureRequestCloseCause._(super.value, super.name);
}

/// InquiryKind 是平台要賣家做的事。
class InquiryKind extends $pb.ProtobufEnum {
  static const InquiryKind INQUIRY_KIND_UNSPECIFIED =
      InquiryKind._(0, _omitEnumNames ? '' : 'INQUIRY_KIND_UNSPECIFIED');

  /// 提供紀錄：賣家合作條款第 11.3 條的來源、批次、效期、進出貨及流向。
  static const InquiryKind INQUIRY_KIND_RECORDS =
      InquiryKind._(1, _omitEnumNames ? '' : 'INQUIRY_KIND_RECORDS');

  /// 請說明。
  static const InquiryKind INQUIRY_KIND_EXPLANATION =
      InquiryKind._(2, _omitEnumNames ? '' : 'INQUIRY_KIND_EXPLANATION');

  static const $core.List<InquiryKind> values = <InquiryKind>[
    INQUIRY_KIND_UNSPECIFIED,
    INQUIRY_KIND_RECORDS,
    INQUIRY_KIND_EXPLANATION,
  ];

  static final $core.List<InquiryKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static InquiryKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const InquiryKind._(super.value, super.name);
}

/// InquiryState 由伺服器推導（不儲存）。逾期不是狀態：OPEN 而且現在晚於 reply_deadline.due_time。
class InquiryState extends $pb.ProtobufEnum {
  static const InquiryState INQUIRY_STATE_UNSPECIFIED =
      InquiryState._(0, _omitEnumNames ? '' : 'INQUIRY_STATE_UNSPECIFIED');

  /// 等賣家回覆。
  static const InquiryState INQUIRY_STATE_OPEN =
      InquiryState._(1, _omitEnumNames ? '' : 'INQUIRY_STATE_OPEN');

  /// 已回覆（終態）。
  static const InquiryState INQUIRY_STATE_REPLIED =
      InquiryState._(2, _omitEnumNames ? '' : 'INQUIRY_STATE_REPLIED');

  /// 已撤回（終態）：賣家不必再回覆。
  static const InquiryState INQUIRY_STATE_WITHDRAWN =
      InquiryState._(3, _omitEnumNames ? '' : 'INQUIRY_STATE_WITHDRAWN');

  static const $core.List<InquiryState> values = <InquiryState>[
    INQUIRY_STATE_UNSPECIFIED,
    INQUIRY_STATE_OPEN,
    INQUIRY_STATE_REPLIED,
    INQUIRY_STATE_WITHDRAWN,
  ];

  static final $core.List<InquiryState?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static InquiryState? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const InquiryState._(super.value, super.name);
}

/// InquiryReplyChannel 是回覆怎麼收到的。
class InquiryReplyChannel extends $pb.ProtobufEnum {
  static const InquiryReplyChannel INQUIRY_REPLY_CHANNEL_UNSPECIFIED =
      InquiryReplyChannel._(
          0, _omitEnumNames ? '' : 'INQUIRY_REPLY_CHANNEL_UNSPECIFIED');
  static const InquiryReplyChannel INQUIRY_REPLY_CHANNEL_PHONE =
      InquiryReplyChannel._(
          1, _omitEnumNames ? '' : 'INQUIRY_REPLY_CHANNEL_PHONE');
  static const InquiryReplyChannel INQUIRY_REPLY_CHANNEL_EMAIL =
      InquiryReplyChannel._(
          2, _omitEnumNames ? '' : 'INQUIRY_REPLY_CHANNEL_EMAIL');

  /// 通訊軟體。
  static const InquiryReplyChannel INQUIRY_REPLY_CHANNEL_MESSAGING =
      InquiryReplyChannel._(
          3, _omitEnumNames ? '' : 'INQUIRY_REPLY_CHANNEL_MESSAGING');
  static const InquiryReplyChannel INQUIRY_REPLY_CHANNEL_OTHER =
      InquiryReplyChannel._(
          4, _omitEnumNames ? '' : 'INQUIRY_REPLY_CHANNEL_OTHER');

  /// 賣家在賣家中心回覆。
  static const InquiryReplyChannel INQUIRY_REPLY_CHANNEL_SELLER_CENTER =
      InquiryReplyChannel._(
          5, _omitEnumNames ? '' : 'INQUIRY_REPLY_CHANNEL_SELLER_CENTER');

  static const $core.List<InquiryReplyChannel> values = <InquiryReplyChannel>[
    INQUIRY_REPLY_CHANNEL_UNSPECIFIED,
    INQUIRY_REPLY_CHANNEL_PHONE,
    INQUIRY_REPLY_CHANNEL_EMAIL,
    INQUIRY_REPLY_CHANNEL_MESSAGING,
    INQUIRY_REPLY_CHANNEL_OTHER,
    INQUIRY_REPLY_CHANNEL_SELLER_CENTER,
  ];

  static final $core.List<InquiryReplyChannel?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static InquiryReplyChannel? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const InquiryReplyChannel._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
