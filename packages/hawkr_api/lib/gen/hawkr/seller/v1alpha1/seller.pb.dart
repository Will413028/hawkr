// This is a generated file - do not edit.
//
// Generated from hawkr/seller/v1alpha1/seller.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;
import 'package:protobuf/well_known_types/google/protobuf/duration.pb.dart'
    as $7;
import 'package:protobuf/well_known_types/google/protobuf/field_mask.pb.dart'
    as $4;
import 'package:protobuf/well_known_types/google/protobuf/timestamp.pb.dart'
    as $2;

import '../../../google/rpc/error_details.pb.dart' as $3;
import '../../../google/type/date.pb.dart' as $6;
import '../../common/v1alpha1/deadline.pb.dart' as $8;
import '../../common/v1alpha1/image.pb.dart' as $1;
import '../../common/v1alpha1/policy_category.pbenum.dart' as $10;
import '../../common/v1alpha1/postal_address.pb.dart' as $0;
import '../../common/v1alpha1/store_card.pb.dart' as $9;
import '../../payment/v1alpha1/payment.pb.dart' as $5;
import 'seller.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'seller.pbenum.dart';

/// AgreementAcceptance 是賣家對一份文件的同意：client 送回它顯示給賣家的版本，伺服器核對後記錄。
class AgreementAcceptance extends $pb.GeneratedMessage {
  factory AgreementAcceptance({
    AgreementKind? kind,
    $core.String? version,
  }) {
    final result = AgreementAcceptance._();
    if (kind != null) result.kind = kind;
    if (version != null) result.version = version;
    return result;
  }

  AgreementAcceptance._();

  factory AgreementAcceptance.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgreementAcceptance()..mergeFromBuffer(data, registry);
  factory AgreementAcceptance.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgreementAcceptance()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgreementAcceptance',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: AgreementAcceptance.$_createMessage)
    ..aE<AgreementKind>(1, _omitFieldNames ? '' : 'kind',
        enumValues: AgreementKind.values)
    ..aOS(2, _omitFieldNames ? '' : 'version')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgreementAcceptance clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgreementAcceptance copyWith(void Function(AgreementAcceptance) updates) =>
      super.copyWith((message) => updates(message as AgreementAcceptance))
          as AgreementAcceptance;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use AgreementAcceptance() / AgreementAcceptance.new instead')
  static AgreementAcceptance create() => AgreementAcceptance._();
  static $pb.GeneratedMessage $_createMessage() => AgreementAcceptance._();
  @$core.override
  AgreementAcceptance createEmptyInstance() => AgreementAcceptance._();
  @$core.pragma('dart2js:noInline')
  static AgreementAcceptance getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgreementAcceptance>(
          AgreementAcceptance.$_createMessage);
  static AgreementAcceptance? _defaultInstance;

  /// 同意的文件種類，不能是 UNSPECIFIED。
  @$pb.TagNumber(1)
  AgreementKind get kind => $_getN(0);
  @$pb.TagNumber(1)
  set kind(AgreementKind value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearKind() => $_clearField(1);

  /// client 顯示給賣家的版本（取自 GetSellerAgreements 的 SellerAgreement.version），與現行版本不同時回
  /// failed_precondition，ErrorInfo.reason 是 AGREEMENT_OUTDATED：client 重讀 GetSellerAgreements，請賣家重新勾選。
  @$pb.TagNumber(2)
  $core.String get version => $_getSZ(1);
  @$pb.TagNumber(2)
  set version($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearVersion() => $_clearField(2);
}

/// SellerAgreement 是一份入駐文件的現行版本。
class SellerAgreement extends $pb.GeneratedMessage {
  factory SellerAgreement({
    AgreementKind? kind,
    $core.String? version,
    $core.String? url,
  }) {
    final result = SellerAgreement._();
    if (kind != null) result.kind = kind;
    if (version != null) result.version = version;
    if (url != null) result.url = url;
    return result;
  }

  SellerAgreement._();

  factory SellerAgreement.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SellerAgreement()..mergeFromBuffer(data, registry);
  factory SellerAgreement.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SellerAgreement()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SellerAgreement',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SellerAgreement.$_createMessage)
    ..aE<AgreementKind>(1, _omitFieldNames ? '' : 'kind',
        enumValues: AgreementKind.values)
    ..aOS(2, _omitFieldNames ? '' : 'version')
    ..aOS(3, _omitFieldNames ? '' : 'url')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SellerAgreement clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SellerAgreement copyWith(void Function(SellerAgreement) updates) =>
      super.copyWith((message) => updates(message as SellerAgreement))
          as SellerAgreement;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SellerAgreement() / SellerAgreement.new instead')
  static SellerAgreement create() => SellerAgreement._();
  static $pb.GeneratedMessage $_createMessage() => SellerAgreement._();
  @$core.override
  SellerAgreement createEmptyInstance() => SellerAgreement._();
  @$core.pragma('dart2js:noInline')
  static SellerAgreement getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SellerAgreement>(
          SellerAgreement.$_createMessage);
  static SellerAgreement? _defaultInstance;

  @$pb.TagNumber(1)
  AgreementKind get kind => $_getN(0);
  @$pb.TagNumber(1)
  set kind(AgreementKind value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearKind() => $_clearField(1);

  /// 現行版本，值是生效日（YYYY-MM-DD）；各版本的全文以 repo 裡的正本保存。
  @$pb.TagNumber(2)
  $core.String get version => $_getSZ(1);
  @$pb.TagNumber(2)
  set version($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearVersion() => $_clearField(2);

  /// 文件的位置，一律是絕對網址（站內文件由伺服器接上網站網域）。
  @$pb.TagNumber(3)
  $core.String get url => $_getSZ(2);
  @$pb.TagNumber(3)
  set url($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasUrl() => $_has(2);
  @$pb.TagNumber(3)
  void clearUrl() => $_clearField(3);
}

/// Store 是賣家的店家資料。
class Store extends $pb.GeneratedMessage {
  factory Store({
    $core.String? id,
    $core.String? storeCode,
    $core.String? storeName,
    $core.String? description,
    $core.String? contactPhone,
    $0.PostalAddress? address,
    $core.String? contactName,
    $core.String? contactMobile,
    $core.String? supportEmail,
    $core.String? prize,
    $core.String? websiteUrl,
    $core.bool? onboardingCompleted,
    $1.Image? logo,
    $1.Image? coverImage,
    StoreStatus? status,
    $2.Timestamp? createTime,
    $2.Timestamp? updateTime,
    $core.String? etag,
    $core.String? logoStagedToken,
    $core.String? coverStagedToken,
  }) {
    final result = Store._();
    if (id != null) result.id = id;
    if (storeCode != null) result.storeCode = storeCode;
    if (storeName != null) result.storeName = storeName;
    if (description != null) result.description = description;
    if (contactPhone != null) result.contactPhone = contactPhone;
    if (address != null) result.address = address;
    if (contactName != null) result.contactName = contactName;
    if (contactMobile != null) result.contactMobile = contactMobile;
    if (supportEmail != null) result.supportEmail = supportEmail;
    if (prize != null) result.prize = prize;
    if (websiteUrl != null) result.websiteUrl = websiteUrl;
    if (onboardingCompleted != null)
      result.onboardingCompleted = onboardingCompleted;
    if (logo != null) result.logo = logo;
    if (coverImage != null) result.coverImage = coverImage;
    if (status != null) result.status = status;
    if (createTime != null) result.createTime = createTime;
    if (updateTime != null) result.updateTime = updateTime;
    if (etag != null) result.etag = etag;
    if (logoStagedToken != null) result.logoStagedToken = logoStagedToken;
    if (coverStagedToken != null) result.coverStagedToken = coverStagedToken;
    return result;
  }

  Store._();

  factory Store.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Store()..mergeFromBuffer(data, registry);
  factory Store.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Store()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Store',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: Store.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'storeCode')
    ..aOS(3, _omitFieldNames ? '' : 'storeName')
    ..aOS(4, _omitFieldNames ? '' : 'description')
    ..aOS(5, _omitFieldNames ? '' : 'contactPhone')
    ..aOM<$0.PostalAddress>(6, _omitFieldNames ? '' : 'address',
        subBuilder: $0.PostalAddress.$_createMessage)
    ..aOS(7, _omitFieldNames ? '' : 'contactName')
    ..aOS(8, _omitFieldNames ? '' : 'contactMobile')
    ..aOS(9, _omitFieldNames ? '' : 'supportEmail')
    ..aOS(10, _omitFieldNames ? '' : 'prize')
    ..aOS(11, _omitFieldNames ? '' : 'websiteUrl')
    ..aOB(12, _omitFieldNames ? '' : 'onboardingCompleted')
    ..aOM<$1.Image>(13, _omitFieldNames ? '' : 'logo',
        subBuilder: $1.Image.$_createMessage)
    ..aOM<$1.Image>(14, _omitFieldNames ? '' : 'coverImage',
        subBuilder: $1.Image.$_createMessage)
    ..aE<StoreStatus>(15, _omitFieldNames ? '' : 'status',
        enumValues: StoreStatus.values)
    ..aOM<$2.Timestamp>(16, _omitFieldNames ? '' : 'createTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOM<$2.Timestamp>(17, _omitFieldNames ? '' : 'updateTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOS(18, _omitFieldNames ? '' : 'etag')
    ..aOS(19, _omitFieldNames ? '' : 'logoStagedToken')
    ..aOS(20, _omitFieldNames ? '' : 'coverStagedToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Store clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Store copyWith(void Function(Store) updates) =>
      super.copyWith((message) => updates(message as Store)) as Store;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Store() / Store.new instead')
  static Store create() => Store._();
  static $pb.GeneratedMessage $_createMessage() => Store._();
  @$core.override
  Store createEmptyInstance() => Store._();
  @$core.pragma('dart2js:noInline')
  static Store getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Store>(Store.$_createMessage);
  static Store? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  /// 店家網址的路徑段。
  @$pb.TagNumber(2)
  $core.String get storeCode => $_getSZ(1);
  @$pb.TagNumber(2)
  set storeCode($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasStoreCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearStoreCode() => $_clearField(2);

  /// 店名，1–100 字。
  @$pb.TagNumber(3)
  $core.String get storeName => $_getSZ(2);
  @$pb.TagNumber(3)
  set storeName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasStoreName() => $_has(2);
  @$pb.TagNumber(3)
  void clearStoreName() => $_clearField(3);

  /// 店家介紹，最多 2000 字；空字串表示沒有填。
  @$pb.TagNumber(4)
  $core.String get description => $_getSZ(3);
  @$pb.TagNumber(4)
  set description($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDescription() => $_has(3);
  @$pb.TagNumber(4)
  void clearDescription() => $_clearField(4);

  /// 商店電話，台灣的手機或市話；空字串表示沒有填。
  @$pb.TagNumber(5)
  $core.String get contactPhone => $_getSZ(4);
  @$pb.TagNumber(5)
  set contactPhone($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasContactPhone() => $_has(4);
  @$pb.TagNumber(5)
  void clearContactPhone() => $_clearField(5);

  /// 店家地址；不設表示沒有填。送出 KYC 之前要填，申請審核中或已核准時不能清掉。可以只填鄉鎮市區（address_detail 是空字串），有明細就一定有鄉鎮市區代碼。
  /// update_mask 列 address 時整個換成請求的地址，請求沒有 address 就是清掉。
  @$pb.TagNumber(6)
  $0.PostalAddress get address => $_getN(5);
  @$pb.TagNumber(6)
  set address($0.PostalAddress value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasAddress() => $_has(5);
  @$pb.TagNumber(6)
  void clearAddress() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.PostalAddress ensureAddress() => $_ensure(5);

  /// 聯絡人姓名，最多 50 字；空字串表示沒有填。選填，任何時候都能清掉。
  @$pb.TagNumber(7)
  $core.String get contactName => $_getSZ(6);
  @$pb.TagNumber(7)
  set contactName($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasContactName() => $_has(6);
  @$pb.TagNumber(7)
  void clearContactName() => $_clearField(7);

  /// 聯絡人手機，09 開頭的 10 碼；空字串表示沒有填。選填，任何時候都能清掉。
  @$pb.TagNumber(8)
  $core.String get contactMobile => $_getSZ(7);
  @$pb.TagNumber(8)
  set contactMobile($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasContactMobile() => $_has(7);
  @$pb.TagNumber(8)
  void clearContactMobile() => $_clearField(8);

  /// 客服電子信箱，最多 254 字；空字串表示沒有填。物流用它聯絡店家：送出 KYC 之前要填，申請審核中或已核准時不能清掉。
  @$pb.TagNumber(9)
  $core.String get supportEmail => $_getSZ(8);
  @$pb.TagNumber(9)
  set supportEmail($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasSupportEmail() => $_has(8);
  @$pb.TagNumber(9)
  void clearSupportEmail() => $_clearField(9);

  /// 得獎紀錄，最多 255 字。
  @$pb.TagNumber(10)
  $core.String get prize => $_getSZ(9);
  @$pb.TagNumber(10)
  set prize($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasPrize() => $_has(9);
  @$pb.TagNumber(10)
  void clearPrize() => $_clearField(10);

  /// 官網，http 或 https 網址。
  @$pb.TagNumber(11)
  $core.String get websiteUrl => $_getSZ(10);
  @$pb.TagNumber(11)
  set websiteUrl($core.String value) => $_setString(10, value);
  @$pb.TagNumber(11)
  $core.bool hasWebsiteUrl() => $_has(10);
  @$pb.TagNumber(11)
  void clearWebsiteUrl() => $_clearField(11);

  /// 已完成新手引導；由 CompleteMyStoreOnboarding 設定，完成之後不能改回未完成。
  @$pb.TagNumber(12)
  $core.bool get onboardingCompleted => $_getBF(11);
  @$pb.TagNumber(12)
  set onboardingCompleted($core.bool value) => $_setBool(11, value);
  @$pb.TagNumber(12)
  $core.bool hasOnboardingCompleted() => $_has(11);
  @$pb.TagNumber(12)
  void clearOnboardingCompleted() => $_clearField(12);

  /// 沒有設定時不設。
  @$pb.TagNumber(13)
  $1.Image get logo => $_getN(12);
  @$pb.TagNumber(13)
  set logo($1.Image value) => $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasLogo() => $_has(12);
  @$pb.TagNumber(13)
  void clearLogo() => $_clearField(13);
  @$pb.TagNumber(13)
  $1.Image ensureLogo() => $_ensure(12);

  /// 沒有設定時不設。
  @$pb.TagNumber(14)
  $1.Image get coverImage => $_getN(13);
  @$pb.TagNumber(14)
  set coverImage($1.Image value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasCoverImage() => $_has(13);
  @$pb.TagNumber(14)
  void clearCoverImage() => $_clearField(14);
  @$pb.TagNumber(14)
  $1.Image ensureCoverImage() => $_ensure(13);

  @$pb.TagNumber(15)
  StoreStatus get status => $_getN(14);
  @$pb.TagNumber(15)
  set status(StoreStatus value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasStatus() => $_has(14);
  @$pb.TagNumber(15)
  void clearStatus() => $_clearField(15);

  @$pb.TagNumber(16)
  $2.Timestamp get createTime => $_getN(15);
  @$pb.TagNumber(16)
  set createTime($2.Timestamp value) => $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasCreateTime() => $_has(15);
  @$pb.TagNumber(16)
  void clearCreateTime() => $_clearField(16);
  @$pb.TagNumber(16)
  $2.Timestamp ensureCreateTime() => $_ensure(15);

  /// 店家資料最後一次被編輯的時間。
  @$pb.TagNumber(17)
  $2.Timestamp get updateTime => $_getN(16);
  @$pb.TagNumber(17)
  set updateTime($2.Timestamp value) => $_setField(17, value);
  @$pb.TagNumber(17)
  $core.bool hasUpdateTime() => $_has(16);
  @$pb.TagNumber(17)
  void clearUpdateTime() => $_clearField(17);
  @$pb.TagNumber(17)
  $2.Timestamp ensureUpdateTime() => $_ensure(16);

  @$pb.TagNumber(18)
  $core.String get etag => $_getSZ(17);
  @$pb.TagNumber(18)
  set etag($core.String value) => $_setString(17, value);
  @$pb.TagNumber(18)
  $core.bool hasEtag() => $_has(17);
  @$pb.TagNumber(18)
  void clearEtag() => $_clearField(18);

  /// 上傳完成後拿到的 staged token；換 logo 時列進 update_mask。
  @$pb.TagNumber(19)
  $core.String get logoStagedToken => $_getSZ(18);
  @$pb.TagNumber(19)
  set logoStagedToken($core.String value) => $_setString(18, value);
  @$pb.TagNumber(19)
  $core.bool hasLogoStagedToken() => $_has(18);
  @$pb.TagNumber(19)
  void clearLogoStagedToken() => $_clearField(19);

  /// 上傳完成後拿到的 staged token；換封面時列進 update_mask。
  @$pb.TagNumber(20)
  $core.String get coverStagedToken => $_getSZ(19);
  @$pb.TagNumber(20)
  set coverStagedToken($core.String value) => $_setString(19, value);
  @$pb.TagNumber(20)
  $core.bool hasCoverStagedToken() => $_has(19);
  @$pb.TagNumber(20)
  void clearCoverStagedToken() => $_clearField(20);
}

/// CapabilityStatus 是一個能力此刻的狀態：啟用，或沒有啟用與還缺的條件。
class CapabilityStatus extends $pb.GeneratedMessage {
  factory CapabilityStatus({
    SellerCapability? capability,
    $core.bool? active,
    $core.Iterable<SellerRequirement>? missing,
  }) {
    final result = CapabilityStatus._();
    if (capability != null) result.capability = capability;
    if (active != null) result.active = active;
    if (missing != null) result.missing.addAll(missing);
    return result;
  }

  CapabilityStatus._();

  factory CapabilityStatus.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CapabilityStatus()..mergeFromBuffer(data, registry);
  factory CapabilityStatus.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CapabilityStatus()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CapabilityStatus',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: CapabilityStatus.$_createMessage)
    ..aE<SellerCapability>(1, _omitFieldNames ? '' : 'capability',
        enumValues: SellerCapability.values)
    ..aOB(2, _omitFieldNames ? '' : 'active')
    ..pc<SellerRequirement>(
        3, _omitFieldNames ? '' : 'missing', $pb.PbFieldType.KE,
        valueOf: SellerRequirement.valueOf,
        enumValues: SellerRequirement.values,
        defaultEnumValue: SellerRequirement.SELLER_REQUIREMENT_UNSPECIFIED)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CapabilityStatus clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CapabilityStatus copyWith(void Function(CapabilityStatus) updates) =>
      super.copyWith((message) => updates(message as CapabilityStatus))
          as CapabilityStatus;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CapabilityStatus() / CapabilityStatus.new instead')
  static CapabilityStatus create() => CapabilityStatus._();
  static $pb.GeneratedMessage $_createMessage() => CapabilityStatus._();
  @$core.override
  CapabilityStatus createEmptyInstance() => CapabilityStatus._();
  @$core.pragma('dart2js:noInline')
  static CapabilityStatus getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CapabilityStatus>(
          CapabilityStatus.$_createMessage);
  static CapabilityStatus? _defaultInstance;

  @$pb.TagNumber(1)
  SellerCapability get capability => $_getN(0);
  @$pb.TagNumber(1)
  set capability(SellerCapability value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasCapability() => $_has(0);
  @$pb.TagNumber(1)
  void clearCapability() => $_clearField(1);

  /// 能力是否啟用；啟用時 missing 是空的。
  @$pb.TagNumber(2)
  $core.bool get active => $_getBF(1);
  @$pb.TagNumber(2)
  set active($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasActive() => $_has(1);
  @$pb.TagNumber(2)
  void clearActive() => $_clearField(2);

  /// 還沒滿足的條件，依 SellerRequirement 的數字順序；沒有啟用的能力至少有一項。
  @$pb.TagNumber(3)
  $pb.PbList<SellerRequirement> get missing => $_getList(2);
}

class ApplyStoreRequest extends $pb.GeneratedMessage {
  factory ApplyStoreRequest({
    $core.String? storeName,
    $core.String? description,
    $core.String? contactPhone,
    $core.String? prize,
    $0.PostalAddress? address,
    $core.Iterable<AgreementAcceptance>? acceptedAgreements,
  }) {
    final result = ApplyStoreRequest._();
    if (storeName != null) result.storeName = storeName;
    if (description != null) result.description = description;
    if (contactPhone != null) result.contactPhone = contactPhone;
    if (prize != null) result.prize = prize;
    if (address != null) result.address = address;
    if (acceptedAgreements != null)
      result.acceptedAgreements.addAll(acceptedAgreements);
    return result;
  }

  ApplyStoreRequest._();

  factory ApplyStoreRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApplyStoreRequest()..mergeFromBuffer(data, registry);
  factory ApplyStoreRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApplyStoreRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ApplyStoreRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ApplyStoreRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'storeName')
    ..aOS(2, _omitFieldNames ? '' : 'description')
    ..aOS(3, _omitFieldNames ? '' : 'contactPhone')
    ..aOS(4, _omitFieldNames ? '' : 'prize')
    ..aOM<$0.PostalAddress>(5, _omitFieldNames ? '' : 'address',
        subBuilder: $0.PostalAddress.$_createMessage)
    ..pPM<AgreementAcceptance>(6, _omitFieldNames ? '' : 'acceptedAgreements',
        subBuilder: AgreementAcceptance.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApplyStoreRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApplyStoreRequest copyWith(void Function(ApplyStoreRequest) updates) =>
      super.copyWith((message) => updates(message as ApplyStoreRequest))
          as ApplyStoreRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ApplyStoreRequest() / ApplyStoreRequest.new instead')
  static ApplyStoreRequest create() => ApplyStoreRequest._();
  static $pb.GeneratedMessage $_createMessage() => ApplyStoreRequest._();
  @$core.override
  ApplyStoreRequest createEmptyInstance() => ApplyStoreRequest._();
  @$core.pragma('dart2js:noInline')
  static ApplyStoreRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ApplyStoreRequest>(
          ApplyStoreRequest.$_createMessage);
  static ApplyStoreRequest? _defaultInstance;

  /// 店名，1–100 字。
  @$pb.TagNumber(1)
  $core.String get storeName => $_getSZ(0);
  @$pb.TagNumber(1)
  set storeName($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStoreName() => $_has(0);
  @$pb.TagNumber(1)
  void clearStoreName() => $_clearField(1);

  /// 店家介紹，最多 2000 字。
  @$pb.TagNumber(2)
  $core.String get description => $_getSZ(1);
  @$pb.TagNumber(2)
  set description($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDescription() => $_has(1);
  @$pb.TagNumber(2)
  void clearDescription() => $_clearField(2);

  /// 聯絡電話，台灣的手機或市話。
  @$pb.TagNumber(3)
  $core.String get contactPhone => $_getSZ(2);
  @$pb.TagNumber(3)
  set contactPhone($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasContactPhone() => $_has(2);
  @$pb.TagNumber(3)
  void clearContactPhone() => $_clearField(3);

  /// 得獎紀錄，最多 255 字。
  @$pb.TagNumber(4)
  $core.String get prize => $_getSZ(3);
  @$pb.TagNumber(4)
  set prize($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasPrize() => $_has(3);
  @$pb.TagNumber(4)
  void clearPrize() => $_clearField(4);

  /// 店家地址；不設表示沒有填。可以只填鄉鎮市區（address_detail 是空字串）。
  @$pb.TagNumber(5)
  $0.PostalAddress get address => $_getN(4);
  @$pb.TagNumber(5)
  set address($0.PostalAddress value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasAddress() => $_has(4);
  @$pb.TagNumber(5)
  void clearAddress() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.PostalAddress ensureAddress() => $_ensure(4);

  /// 賣家同意的文件，剛好是 SELLER_TERMS 一份。缺種類、多出不屬於這個操作的種類、同一種重複或 UNSPECIFIED 回
  /// invalid_argument（field violation 指向 accepted_agreements）；版本不是現行版本回 failed_precondition，
  /// ErrorInfo.reason 是 AGREEMENT_OUTDATED，client 重讀 GetSellerAgreements，請賣家重新勾選。同意與開店同一個
  /// transaction，連同時間與來源 IP、User-Agent 記錄。
  @$pb.TagNumber(6)
  $pb.PbList<AgreementAcceptance> get acceptedAgreements => $_getList(5);
}

class ApplyStoreResponse extends $pb.GeneratedMessage {
  factory ApplyStoreResponse({
    Store? store,
  }) {
    final result = ApplyStoreResponse._();
    if (store != null) result.store = store;
    return result;
  }

  ApplyStoreResponse._();

  factory ApplyStoreResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApplyStoreResponse()..mergeFromBuffer(data, registry);
  factory ApplyStoreResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApplyStoreResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ApplyStoreResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ApplyStoreResponse.$_createMessage)
    ..aOM<Store>(1, _omitFieldNames ? '' : 'store',
        subBuilder: Store.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApplyStoreResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApplyStoreResponse copyWith(void Function(ApplyStoreResponse) updates) =>
      super.copyWith((message) => updates(message as ApplyStoreResponse))
          as ApplyStoreResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ApplyStoreResponse() / ApplyStoreResponse.new instead')
  static ApplyStoreResponse create() => ApplyStoreResponse._();
  static $pb.GeneratedMessage $_createMessage() => ApplyStoreResponse._();
  @$core.override
  ApplyStoreResponse createEmptyInstance() => ApplyStoreResponse._();
  @$core.pragma('dart2js:noInline')
  static ApplyStoreResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ApplyStoreResponse>(
          ApplyStoreResponse.$_createMessage);
  static ApplyStoreResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Store get store => $_getN(0);
  @$pb.TagNumber(1)
  set store(Store value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStore() => $_has(0);
  @$pb.TagNumber(1)
  void clearStore() => $_clearField(1);
  @$pb.TagNumber(1)
  Store ensureStore() => $_ensure(0);
}

class GetMyStoreOpeningRequest extends $pb.GeneratedMessage {
  factory GetMyStoreOpeningRequest() => GetMyStoreOpeningRequest._();

  GetMyStoreOpeningRequest._();

  factory GetMyStoreOpeningRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyStoreOpeningRequest()..mergeFromBuffer(data, registry);
  factory GetMyStoreOpeningRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyStoreOpeningRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyStoreOpeningRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyStoreOpeningRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyStoreOpeningRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyStoreOpeningRequest copyWith(
          void Function(GetMyStoreOpeningRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyStoreOpeningRequest))
          as GetMyStoreOpeningRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyStoreOpeningRequest() / GetMyStoreOpeningRequest.new instead')
  static GetMyStoreOpeningRequest create() => GetMyStoreOpeningRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetMyStoreOpeningRequest._();
  @$core.override
  GetMyStoreOpeningRequest createEmptyInstance() =>
      GetMyStoreOpeningRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyStoreOpeningRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyStoreOpeningRequest>(
          GetMyStoreOpeningRequest.$_createMessage);
  static GetMyStoreOpeningRequest? _defaultInstance;
}

class GetMyStoreOpeningResponse extends $pb.GeneratedMessage {
  factory GetMyStoreOpeningResponse({
    $core.bool? canApplyStore,
    $core.Iterable<StoreOpeningUnavailability>? unavailabilities,
  }) {
    final result = GetMyStoreOpeningResponse._();
    if (canApplyStore != null) result.canApplyStore = canApplyStore;
    if (unavailabilities != null)
      result.unavailabilities.addAll(unavailabilities);
    return result;
  }

  GetMyStoreOpeningResponse._();

  factory GetMyStoreOpeningResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyStoreOpeningResponse()..mergeFromBuffer(data, registry);
  factory GetMyStoreOpeningResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyStoreOpeningResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyStoreOpeningResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyStoreOpeningResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'canApplyStore')
    ..pPM<StoreOpeningUnavailability>(
        2, _omitFieldNames ? '' : 'unavailabilities',
        subBuilder: StoreOpeningUnavailability.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyStoreOpeningResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyStoreOpeningResponse copyWith(
          void Function(GetMyStoreOpeningResponse) updates) =>
      super.copyWith((message) => updates(message as GetMyStoreOpeningResponse))
          as GetMyStoreOpeningResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyStoreOpeningResponse() / GetMyStoreOpeningResponse.new instead')
  static GetMyStoreOpeningResponse create() => GetMyStoreOpeningResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      GetMyStoreOpeningResponse._();
  @$core.override
  GetMyStoreOpeningResponse createEmptyInstance() =>
      GetMyStoreOpeningResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyStoreOpeningResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyStoreOpeningResponse>(
          GetMyStoreOpeningResponse.$_createMessage);
  static GetMyStoreOpeningResponse? _defaultInstance;

  /// 此刻能不能申請開店；等於 unavailabilities 為空。client 只呈現，不從 GetMyStore 的狀態或措施推導。
  @$pb.TagNumber(1)
  $core.bool get canApplyStore => $_getBF(0);
  @$pb.TagNumber(1)
  set canApplyStore($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCanApplyStore() => $_has(0);
  @$pb.TagNumber(1)
  void clearCanApplyStore() => $_clearField(1);

  /// 不能申請的原因，依優先序（結構性的在前，第一個是主要原因，終止合作先於停權：終止撤銷之前解除停權也開不了店）；can_apply_store 為 true 時為空。
  @$pb.TagNumber(2)
  $pb.PbList<StoreOpeningUnavailability> get unavailabilities => $_getList(1);
}

/// StoreOpeningUnavailability 是帳號此刻不能申請開店的一個原因。與 ApplyStore 的前置檢查是同一個規則，message 與 ApplyStore 被擋下時錯誤的
/// LocalizedMessage 是同一份文字（同一個 Go 函式）。
class StoreOpeningUnavailability extends $pb.GeneratedMessage {
  factory StoreOpeningUnavailability({
    StoreOpeningUnavailableReason? reason,
    $3.LocalizedMessage? message,
  }) {
    final result = StoreOpeningUnavailability._();
    if (reason != null) result.reason = reason;
    if (message != null) result.message = message;
    return result;
  }

  StoreOpeningUnavailability._();

  factory StoreOpeningUnavailability.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StoreOpeningUnavailability()..mergeFromBuffer(data, registry);
  factory StoreOpeningUnavailability.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StoreOpeningUnavailability()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StoreOpeningUnavailability',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: StoreOpeningUnavailability.$_createMessage)
    ..aE<StoreOpeningUnavailableReason>(1, _omitFieldNames ? '' : 'reason',
        enumValues: StoreOpeningUnavailableReason.values)
    ..aOM<$3.LocalizedMessage>(2, _omitFieldNames ? '' : 'message',
        subBuilder: $3.LocalizedMessage.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StoreOpeningUnavailability clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StoreOpeningUnavailability copyWith(
          void Function(StoreOpeningUnavailability) updates) =>
      super.copyWith(
              (message) => updates(message as StoreOpeningUnavailability))
          as StoreOpeningUnavailability;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use StoreOpeningUnavailability() / StoreOpeningUnavailability.new instead')
  static StoreOpeningUnavailability create() => StoreOpeningUnavailability._();
  static $pb.GeneratedMessage $_createMessage() =>
      StoreOpeningUnavailability._();
  @$core.override
  StoreOpeningUnavailability createEmptyInstance() =>
      StoreOpeningUnavailability._();
  @$core.pragma('dart2js:noInline')
  static StoreOpeningUnavailability getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StoreOpeningUnavailability>(
          StoreOpeningUnavailability.$_createMessage);
  static StoreOpeningUnavailability? _defaultInstance;

  /// 原因，給 client 依原因分支用（例如導向措施與申覆）。伺服器一律設，不會是 UNSPECIFIED。
  @$pb.TagNumber(1)
  StoreOpeningUnavailableReason get reason => $_getN(0);
  @$pb.TagNumber(1)
  set reason(StoreOpeningUnavailableReason value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasReason() => $_has(0);
  @$pb.TagNumber(1)
  void clearReason() => $_clearField(1);

  /// 給使用者看的完整一句話（locale 是實際用的語系），有主詞、不含 client 的畫面或選單名稱；client 直接顯示，不另建原因對照表，沒有 message 時才顯示通用文字。
  @$pb.TagNumber(2)
  $3.LocalizedMessage get message => $_getN(1);
  @$pb.TagNumber(2)
  set message($3.LocalizedMessage value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasMessage() => $_has(1);
  @$pb.TagNumber(2)
  void clearMessage() => $_clearField(2);
  @$pb.TagNumber(2)
  $3.LocalizedMessage ensureMessage() => $_ensure(1);
}

class GetMyStoreRequest extends $pb.GeneratedMessage {
  factory GetMyStoreRequest() => GetMyStoreRequest._();

  GetMyStoreRequest._();

  factory GetMyStoreRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyStoreRequest()..mergeFromBuffer(data, registry);
  factory GetMyStoreRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyStoreRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyStoreRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyStoreRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyStoreRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyStoreRequest copyWith(void Function(GetMyStoreRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyStoreRequest))
          as GetMyStoreRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetMyStoreRequest() / GetMyStoreRequest.new instead')
  static GetMyStoreRequest create() => GetMyStoreRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetMyStoreRequest._();
  @$core.override
  GetMyStoreRequest createEmptyInstance() => GetMyStoreRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyStoreRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetMyStoreRequest>(
          GetMyStoreRequest.$_createMessage);
  static GetMyStoreRequest? _defaultInstance;
}

class GetMyStoreResponse extends $pb.GeneratedMessage {
  factory GetMyStoreResponse({
    Store? store,
    $core.Iterable<CapabilityStatus>? capabilities,
    StoreStats? stats,
    $core.bool? suspended,
  }) {
    final result = GetMyStoreResponse._();
    if (store != null) result.store = store;
    if (capabilities != null) result.capabilities.addAll(capabilities);
    if (stats != null) result.stats = stats;
    if (suspended != null) result.suspended = suspended;
    return result;
  }

  GetMyStoreResponse._();

  factory GetMyStoreResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyStoreResponse()..mergeFromBuffer(data, registry);
  factory GetMyStoreResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyStoreResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyStoreResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyStoreResponse.$_createMessage)
    ..aOM<Store>(1, _omitFieldNames ? '' : 'store',
        subBuilder: Store.$_createMessage)
    ..pPM<CapabilityStatus>(2, _omitFieldNames ? '' : 'capabilities',
        subBuilder: CapabilityStatus.$_createMessage)
    ..aOM<StoreStats>(3, _omitFieldNames ? '' : 'stats',
        subBuilder: StoreStats.$_createMessage)
    ..aOB(4, _omitFieldNames ? '' : 'suspended')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyStoreResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyStoreResponse copyWith(void Function(GetMyStoreResponse) updates) =>
      super.copyWith((message) => updates(message as GetMyStoreResponse))
          as GetMyStoreResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetMyStoreResponse() / GetMyStoreResponse.new instead')
  static GetMyStoreResponse create() => GetMyStoreResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetMyStoreResponse._();
  @$core.override
  GetMyStoreResponse createEmptyInstance() => GetMyStoreResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyStoreResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyStoreResponse>(
          GetMyStoreResponse.$_createMessage);
  static GetMyStoreResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Store get store => $_getN(0);
  @$pb.TagNumber(1)
  set store(Store value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStore() => $_has(0);
  @$pb.TagNumber(1)
  void clearStore() => $_clearField(1);
  @$pb.TagNumber(1)
  Store ensureStore() => $_ensure(0);

  /// 每個能力（含 PUBLIC_LISTING，不含 UNSPECIFIED）此刻的狀態，依 SellerCapability 的數字順序，所以沒有出現的能力
  /// 不代表沒有啟用。
  @$pb.TagNumber(2)
  $pb.PbList<CapabilityStatus> get capabilities => $_getList(1);

  /// 店家自己看的統計，與前台店面頁的 StoreStats 同一份組裝。粉絲與評價各自讀，讀不到的欄位不設；預覽自己的店，不論是否公開都讀得到。
  @$pb.TagNumber(3)
  StoreStats get stats => $_getN(2);
  @$pb.TagNumber(3)
  set stats(StoreStats value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasStats() => $_has(2);
  @$pb.TagNumber(3)
  void clearStats() => $_clearField(3);
  @$pb.TagNumber(3)
  StoreStats ensureStats() => $_ensure(2);

  /// 帳號此刻是否停權（任何一個店家的生效中措施都算）。與 capabilities 裡的 NOT_SUSPENDED 缺項來自同一次推導；
  /// 停權的內容讀 ListMyMeasures(state=ACTIVE)。
  @$pb.TagNumber(4)
  $core.bool get suspended => $_getBF(3);
  @$pb.TagNumber(4)
  set suspended($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasSuspended() => $_has(3);
  @$pb.TagNumber(4)
  void clearSuspended() => $_clearField(4);
}

class GetMyOnboardingRequest extends $pb.GeneratedMessage {
  factory GetMyOnboardingRequest() => GetMyOnboardingRequest._();

  GetMyOnboardingRequest._();

  factory GetMyOnboardingRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyOnboardingRequest()..mergeFromBuffer(data, registry);
  factory GetMyOnboardingRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyOnboardingRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyOnboardingRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyOnboardingRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyOnboardingRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyOnboardingRequest copyWith(
          void Function(GetMyOnboardingRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyOnboardingRequest))
          as GetMyOnboardingRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyOnboardingRequest() / GetMyOnboardingRequest.new instead')
  static GetMyOnboardingRequest create() => GetMyOnboardingRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetMyOnboardingRequest._();
  @$core.override
  GetMyOnboardingRequest createEmptyInstance() => GetMyOnboardingRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyOnboardingRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyOnboardingRequest>(
          GetMyOnboardingRequest.$_createMessage);
  static GetMyOnboardingRequest? _defaultInstance;
}

class GetMyOnboardingResponse extends $pb.GeneratedMessage {
  factory GetMyOnboardingResponse({
    $core.Iterable<OnboardingTask>? tasks,
    $core.bool? complete,
  }) {
    final result = GetMyOnboardingResponse._();
    if (tasks != null) result.tasks.addAll(tasks);
    if (complete != null) result.complete = complete;
    return result;
  }

  GetMyOnboardingResponse._();

  factory GetMyOnboardingResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyOnboardingResponse()..mergeFromBuffer(data, registry);
  factory GetMyOnboardingResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyOnboardingResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyOnboardingResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyOnboardingResponse.$_createMessage)
    ..pPM<OnboardingTask>(1, _omitFieldNames ? '' : 'tasks',
        subBuilder: OnboardingTask.$_createMessage)
    ..aOB(2, _omitFieldNames ? '' : 'complete')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyOnboardingResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyOnboardingResponse copyWith(
          void Function(GetMyOnboardingResponse) updates) =>
      super.copyWith((message) => updates(message as GetMyOnboardingResponse))
          as GetMyOnboardingResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyOnboardingResponse() / GetMyOnboardingResponse.new instead')
  static GetMyOnboardingResponse create() => GetMyOnboardingResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetMyOnboardingResponse._();
  @$core.override
  GetMyOnboardingResponse createEmptyInstance() => GetMyOnboardingResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyOnboardingResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyOnboardingResponse>(
          GetMyOnboardingResponse.$_createMessage);
  static GetMyOnboardingResponse? _defaultInstance;

  /// 必要任務，依顯示順序（OnboardingTaskId 的順序：PROFILE、PLATFORM_REVIEW、PAYMENT_ACCOUNT、SHIPPING_FEE）。
  /// 順序與分組三端相同，client 照順序呈現。建議任務（物流、商品、簡介）不在這裡。
  @$pb.TagNumber(1)
  $pb.PbList<OnboardingTask> get tasks => $_getList(0);

  /// 開通閘門是否通過，等於 GetMyStore 的 capabilities 裡 SELLER_REQUIREMENT_ONBOARDING_COMPLETE 沒有缺（平台審核核准且收款帳戶的轉帳能力啟用，
  /// 與 PLATFORM_REVIEW、PAYMENT_ACCOUNT 兩項都是 COMPLETED 同義，同一組來源欄位）。不含 PROFILE：商店資料齊全是公開曝光的條件、不是開通閘門。
  @$pb.TagNumber(2)
  $core.bool get complete => $_getBF(1);
  @$pb.TagNumber(2)
  set complete($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasComplete() => $_has(1);
  @$pb.TagNumber(2)
  void clearComplete() => $_clearField(2);
}

/// OnboardingTask 是一個開通任務。client 用 state 與 action 分支，title 與 status 直接顯示；不從其他方法推導任務狀態，也不另建對照表。
class OnboardingTask extends $pb.GeneratedMessage {
  factory OnboardingTask({
    OnboardingTaskId? id,
    OnboardingTaskState? state,
    OnboardingAction? action,
    $3.LocalizedMessage? title,
    $3.LocalizedMessage? status,
  }) {
    final result = OnboardingTask._();
    if (id != null) result.id = id;
    if (state != null) result.state = state;
    if (action != null) result.action = action;
    if (title != null) result.title = title;
    if (status != null) result.status = status;
    return result;
  }

  OnboardingTask._();

  factory OnboardingTask.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OnboardingTask()..mergeFromBuffer(data, registry);
  factory OnboardingTask.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OnboardingTask()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OnboardingTask',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: OnboardingTask.$_createMessage)
    ..aE<OnboardingTaskId>(1, _omitFieldNames ? '' : 'id',
        enumValues: OnboardingTaskId.values)
    ..aE<OnboardingTaskState>(2, _omitFieldNames ? '' : 'state',
        enumValues: OnboardingTaskState.values)
    ..aE<OnboardingAction>(3, _omitFieldNames ? '' : 'action',
        enumValues: OnboardingAction.values)
    ..aOM<$3.LocalizedMessage>(4, _omitFieldNames ? '' : 'title',
        subBuilder: $3.LocalizedMessage.$_createMessage)
    ..aOM<$3.LocalizedMessage>(5, _omitFieldNames ? '' : 'status',
        subBuilder: $3.LocalizedMessage.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OnboardingTask clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OnboardingTask copyWith(void Function(OnboardingTask) updates) =>
      super.copyWith((message) => updates(message as OnboardingTask))
          as OnboardingTask;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use OnboardingTask() / OnboardingTask.new instead')
  static OnboardingTask create() => OnboardingTask._();
  static $pb.GeneratedMessage $_createMessage() => OnboardingTask._();
  @$core.override
  OnboardingTask createEmptyInstance() => OnboardingTask._();
  @$core.pragma('dart2js:noInline')
  static OnboardingTask getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<OnboardingTask>(
          OnboardingTask.$_createMessage);
  static OnboardingTask? _defaultInstance;

  /// 任務。伺服器一律設，不會是 UNSPECIFIED。
  @$pb.TagNumber(1)
  OnboardingTaskId get id => $_getN(0);
  @$pb.TagNumber(1)
  set id(OnboardingTaskId value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  /// 任務的狀態，只供 client 分支（圖示、鎖頭、按鈕是否可按），不用它組顯示文字。伺服器一律設，不會是 UNSPECIFIED；UNKNOWN 只表示這一項的來源讀取失敗。
  @$pb.TagNumber(2)
  OnboardingTaskState get state => $_getN(1);
  @$pb.TagNumber(2)
  set state(OnboardingTaskState value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasState() => $_has(1);
  @$pb.TagNumber(2)
  void clearState() => $_clearField(2);

  /// 賣家下一步要做什麼；client 對到自己的路由與按鈕文字（按鈕文字由共用文案目錄依這個值決定）。COMPLETED、LOCKED、UNKNOWN 與沒有賣家能做的事時是 NONE。
  /// 伺服器一律設，不會是 UNSPECIFIED。
  @$pb.TagNumber(3)
  OnboardingAction get action => $_getN(2);
  @$pb.TagNumber(3)
  set action(OnboardingAction value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasAction() => $_has(2);
  @$pb.TagNumber(3)
  void clearAction() => $_clearField(3);

  /// 任務標題（locale 是實際用的語系）。client 直接顯示。
  @$pb.TagNumber(4)
  $3.LocalizedMessage get title => $_getN(3);
  @$pb.TagNumber(4)
  set title($3.LocalizedMessage value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasTitle() => $_has(3);
  @$pb.TagNumber(4)
  void clearTitle() => $_clearField(4);
  @$pb.TagNumber(4)
  $3.LocalizedMessage ensureTitle() => $_ensure(3);

  /// 任務目前狀態的一句話（locale 是實際用的語系），有主詞、不含 client 的畫面或選單名稱。client 直接顯示。
  @$pb.TagNumber(5)
  $3.LocalizedMessage get status => $_getN(4);
  @$pb.TagNumber(5)
  set status($3.LocalizedMessage value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasStatus() => $_has(4);
  @$pb.TagNumber(5)
  void clearStatus() => $_clearField(5);
  @$pb.TagNumber(5)
  $3.LocalizedMessage ensureStatus() => $_ensure(4);
}

class UpdateMyStoreRequest extends $pb.GeneratedMessage {
  factory UpdateMyStoreRequest({
    Store? store,
    $4.FieldMask? updateMask,
  }) {
    final result = UpdateMyStoreRequest._();
    if (store != null) result.store = store;
    if (updateMask != null) result.updateMask = updateMask;
    return result;
  }

  UpdateMyStoreRequest._();

  factory UpdateMyStoreRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UpdateMyStoreRequest()..mergeFromBuffer(data, registry);
  factory UpdateMyStoreRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UpdateMyStoreRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateMyStoreRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: UpdateMyStoreRequest.$_createMessage)
    ..aOM<Store>(1, _omitFieldNames ? '' : 'store',
        subBuilder: Store.$_createMessage)
    ..aOM<$4.FieldMask>(2, _omitFieldNames ? '' : 'updateMask',
        subBuilder: $4.FieldMask.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateMyStoreRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateMyStoreRequest copyWith(void Function(UpdateMyStoreRequest) updates) =>
      super.copyWith((message) => updates(message as UpdateMyStoreRequest))
          as UpdateMyStoreRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use UpdateMyStoreRequest() / UpdateMyStoreRequest.new instead')
  static UpdateMyStoreRequest create() => UpdateMyStoreRequest._();
  static $pb.GeneratedMessage $_createMessage() => UpdateMyStoreRequest._();
  @$core.override
  UpdateMyStoreRequest createEmptyInstance() => UpdateMyStoreRequest._();
  @$core.pragma('dart2js:noInline')
  static UpdateMyStoreRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpdateMyStoreRequest>(
          UpdateMyStoreRequest.$_createMessage);
  static UpdateMyStoreRequest? _defaultInstance;

  /// etag 必填。
  @$pb.TagNumber(1)
  Store get store => $_getN(0);
  @$pb.TagNumber(1)
  set store(Store value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStore() => $_has(0);
  @$pb.TagNumber(1)
  void clearStore() => $_clearField(1);
  @$pb.TagNumber(1)
  Store ensureStore() => $_ensure(0);

  @$pb.TagNumber(2)
  $4.FieldMask get updateMask => $_getN(1);
  @$pb.TagNumber(2)
  set updateMask($4.FieldMask value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasUpdateMask() => $_has(1);
  @$pb.TagNumber(2)
  void clearUpdateMask() => $_clearField(2);
  @$pb.TagNumber(2)
  $4.FieldMask ensureUpdateMask() => $_ensure(1);
}

class UpdateMyStoreResponse extends $pb.GeneratedMessage {
  factory UpdateMyStoreResponse({
    Store? store,
  }) {
    final result = UpdateMyStoreResponse._();
    if (store != null) result.store = store;
    return result;
  }

  UpdateMyStoreResponse._();

  factory UpdateMyStoreResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UpdateMyStoreResponse()..mergeFromBuffer(data, registry);
  factory UpdateMyStoreResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UpdateMyStoreResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateMyStoreResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: UpdateMyStoreResponse.$_createMessage)
    ..aOM<Store>(1, _omitFieldNames ? '' : 'store',
        subBuilder: Store.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateMyStoreResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateMyStoreResponse copyWith(
          void Function(UpdateMyStoreResponse) updates) =>
      super.copyWith((message) => updates(message as UpdateMyStoreResponse))
          as UpdateMyStoreResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use UpdateMyStoreResponse() / UpdateMyStoreResponse.new instead')
  static UpdateMyStoreResponse create() => UpdateMyStoreResponse._();
  static $pb.GeneratedMessage $_createMessage() => UpdateMyStoreResponse._();
  @$core.override
  UpdateMyStoreResponse createEmptyInstance() => UpdateMyStoreResponse._();
  @$core.pragma('dart2js:noInline')
  static UpdateMyStoreResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpdateMyStoreResponse>(
          UpdateMyStoreResponse.$_createMessage);
  static UpdateMyStoreResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Store get store => $_getN(0);
  @$pb.TagNumber(1)
  set store(Store value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStore() => $_has(0);
  @$pb.TagNumber(1)
  void clearStore() => $_clearField(1);
  @$pb.TagNumber(1)
  Store ensureStore() => $_ensure(0);
}

class ListMyEarningsRequest extends $pb.GeneratedMessage {
  factory ListMyEarningsRequest({
    $core.int? pageSize,
    $core.String? pageToken,
    $core.String? orderNo,
    $2.Timestamp? fromTime,
    $2.Timestamp? toTime,
  }) {
    final result = ListMyEarningsRequest._();
    if (pageSize != null) result.pageSize = pageSize;
    if (pageToken != null) result.pageToken = pageToken;
    if (orderNo != null) result.orderNo = orderNo;
    if (fromTime != null) result.fromTime = fromTime;
    if (toTime != null) result.toTime = toTime;
    return result;
  }

  ListMyEarningsRequest._();

  factory ListMyEarningsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyEarningsRequest()..mergeFromBuffer(data, registry);
  factory ListMyEarningsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyEarningsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMyEarningsRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListMyEarningsRequest.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'pageSize')
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..aOS(3, _omitFieldNames ? '' : 'orderNo')
    ..aOM<$2.Timestamp>(4, _omitFieldNames ? '' : 'fromTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOM<$2.Timestamp>(5, _omitFieldNames ? '' : 'toTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyEarningsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyEarningsRequest copyWith(
          void Function(ListMyEarningsRequest) updates) =>
      super.copyWith((message) => updates(message as ListMyEarningsRequest))
          as ListMyEarningsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListMyEarningsRequest() / ListMyEarningsRequest.new instead')
  static ListMyEarningsRequest create() => ListMyEarningsRequest._();
  static $pb.GeneratedMessage $_createMessage() => ListMyEarningsRequest._();
  @$core.override
  ListMyEarningsRequest createEmptyInstance() => ListMyEarningsRequest._();
  @$core.pragma('dart2js:noInline')
  static ListMyEarningsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMyEarningsRequest>(
          ListMyEarningsRequest.$_createMessage);
  static ListMyEarningsRequest? _defaultInstance;

  /// 預設 20，上限 100。
  @$pb.TagNumber(1)
  $core.int get pageSize => $_getIZ(0);
  @$pb.TagNumber(1)
  set pageSize($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPageSize() => $_has(0);
  @$pb.TagNumber(1)
  void clearPageSize() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get pageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set pageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearPageToken() => $_clearField(2);

  /// 只列這張訂單的列；空字串不篩。
  @$pb.TagNumber(3)
  $core.String get orderNo => $_getSZ(2);
  @$pb.TagNumber(3)
  set orderNo($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasOrderNo() => $_has(2);
  @$pb.TagNumber(3)
  void clearOrderNo() => $_clearField(3);

  /// 記錄時間不早於它（含）；不設就不限。
  @$pb.TagNumber(4)
  $2.Timestamp get fromTime => $_getN(3);
  @$pb.TagNumber(4)
  set fromTime($2.Timestamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasFromTime() => $_has(3);
  @$pb.TagNumber(4)
  void clearFromTime() => $_clearField(4);
  @$pb.TagNumber(4)
  $2.Timestamp ensureFromTime() => $_ensure(3);

  /// 記錄時間早於它（不含）；不設就不限。
  @$pb.TagNumber(5)
  $2.Timestamp get toTime => $_getN(4);
  @$pb.TagNumber(5)
  set toTime($2.Timestamp value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasToTime() => $_has(4);
  @$pb.TagNumber(5)
  void clearToTime() => $_clearField(5);
  @$pb.TagNumber(5)
  $2.Timestamp ensureToTime() => $_ensure(4);
}

class ListMyEarningsResponse extends $pb.GeneratedMessage {
  factory ListMyEarningsResponse({
    $core.Iterable<$5.EarningsEntry>? entries,
    $core.String? nextPageToken,
  }) {
    final result = ListMyEarningsResponse._();
    if (entries != null) result.entries.addAll(entries);
    if (nextPageToken != null) result.nextPageToken = nextPageToken;
    return result;
  }

  ListMyEarningsResponse._();

  factory ListMyEarningsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyEarningsResponse()..mergeFromBuffer(data, registry);
  factory ListMyEarningsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyEarningsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMyEarningsResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListMyEarningsResponse.$_createMessage)
    ..pPM<$5.EarningsEntry>(1, _omitFieldNames ? '' : 'entries',
        subBuilder: $5.EarningsEntry.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'nextPageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyEarningsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyEarningsResponse copyWith(
          void Function(ListMyEarningsResponse) updates) =>
      super.copyWith((message) => updates(message as ListMyEarningsResponse))
          as ListMyEarningsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListMyEarningsResponse() / ListMyEarningsResponse.new instead')
  static ListMyEarningsResponse create() => ListMyEarningsResponse._();
  static $pb.GeneratedMessage $_createMessage() => ListMyEarningsResponse._();
  @$core.override
  ListMyEarningsResponse createEmptyInstance() => ListMyEarningsResponse._();
  @$core.pragma('dart2js:noInline')
  static ListMyEarningsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMyEarningsResponse>(
          ListMyEarningsResponse.$_createMessage);
  static ListMyEarningsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$5.EarningsEntry> get entries => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get nextPageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextPageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNextPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextPageToken() => $_clearField(2);
}

class GetMyOrderEarningsRequest extends $pb.GeneratedMessage {
  factory GetMyOrderEarningsRequest({
    $core.String? orderNo,
  }) {
    final result = GetMyOrderEarningsRequest._();
    if (orderNo != null) result.orderNo = orderNo;
    return result;
  }

  GetMyOrderEarningsRequest._();

  factory GetMyOrderEarningsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyOrderEarningsRequest()..mergeFromBuffer(data, registry);
  factory GetMyOrderEarningsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyOrderEarningsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyOrderEarningsRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyOrderEarningsRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'orderNo')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyOrderEarningsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyOrderEarningsRequest copyWith(
          void Function(GetMyOrderEarningsRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyOrderEarningsRequest))
          as GetMyOrderEarningsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyOrderEarningsRequest() / GetMyOrderEarningsRequest.new instead')
  static GetMyOrderEarningsRequest create() => GetMyOrderEarningsRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      GetMyOrderEarningsRequest._();
  @$core.override
  GetMyOrderEarningsRequest createEmptyInstance() =>
      GetMyOrderEarningsRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyOrderEarningsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyOrderEarningsRequest>(
          GetMyOrderEarningsRequest.$_createMessage);
  static GetMyOrderEarningsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get orderNo => $_getSZ(0);
  @$pb.TagNumber(1)
  set orderNo($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOrderNo() => $_has(0);
  @$pb.TagNumber(1)
  void clearOrderNo() => $_clearField(1);
}

class GetMyOrderEarningsResponse extends $pb.GeneratedMessage {
  factory GetMyOrderEarningsResponse({
    $core.Iterable<$5.EarningsEntry>? entries,
    $fixnum.Int64? netAmount,
  }) {
    final result = GetMyOrderEarningsResponse._();
    if (entries != null) result.entries.addAll(entries);
    if (netAmount != null) result.netAmount = netAmount;
    return result;
  }

  GetMyOrderEarningsResponse._();

  factory GetMyOrderEarningsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyOrderEarningsResponse()..mergeFromBuffer(data, registry);
  factory GetMyOrderEarningsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyOrderEarningsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyOrderEarningsResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyOrderEarningsResponse.$_createMessage)
    ..pPM<$5.EarningsEntry>(1, _omitFieldNames ? '' : 'entries',
        subBuilder: $5.EarningsEntry.$_createMessage)
    ..aInt64(2, _omitFieldNames ? '' : 'netAmount')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyOrderEarningsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyOrderEarningsResponse copyWith(
          void Function(GetMyOrderEarningsResponse) updates) =>
      super.copyWith(
              (message) => updates(message as GetMyOrderEarningsResponse))
          as GetMyOrderEarningsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyOrderEarningsResponse() / GetMyOrderEarningsResponse.new instead')
  static GetMyOrderEarningsResponse create() => GetMyOrderEarningsResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      GetMyOrderEarningsResponse._();
  @$core.override
  GetMyOrderEarningsResponse createEmptyInstance() =>
      GetMyOrderEarningsResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyOrderEarningsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyOrderEarningsResponse>(
          GetMyOrderEarningsResponse.$_createMessage);
  static GetMyOrderEarningsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$5.EarningsEntry> get entries => $_getList(0);

  /// 狀態是 COMPLETED 的列的金額加總（新台幣元，帶正負）：這張訂單店家實際淨入帳的金額。處理中與失敗的列不計。
  @$pb.TagNumber(2)
  $fixnum.Int64 get netAmount => $_getI64(1);
  @$pb.TagNumber(2)
  set netAmount($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNetAmount() => $_has(1);
  @$pb.TagNumber(2)
  void clearNetAmount() => $_clearField(2);
}

class RefreshMyPaymentAccountRequest extends $pb.GeneratedMessage {
  factory RefreshMyPaymentAccountRequest() =>
      RefreshMyPaymentAccountRequest._();

  RefreshMyPaymentAccountRequest._();

  factory RefreshMyPaymentAccountRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshMyPaymentAccountRequest()..mergeFromBuffer(data, registry);
  factory RefreshMyPaymentAccountRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshMyPaymentAccountRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RefreshMyPaymentAccountRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: RefreshMyPaymentAccountRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshMyPaymentAccountRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshMyPaymentAccountRequest copyWith(
          void Function(RefreshMyPaymentAccountRequest) updates) =>
      super.copyWith(
              (message) => updates(message as RefreshMyPaymentAccountRequest))
          as RefreshMyPaymentAccountRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RefreshMyPaymentAccountRequest() / RefreshMyPaymentAccountRequest.new instead')
  static RefreshMyPaymentAccountRequest create() =>
      RefreshMyPaymentAccountRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      RefreshMyPaymentAccountRequest._();
  @$core.override
  RefreshMyPaymentAccountRequest createEmptyInstance() =>
      RefreshMyPaymentAccountRequest._();
  @$core.pragma('dart2js:noInline')
  static RefreshMyPaymentAccountRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RefreshMyPaymentAccountRequest>(
          RefreshMyPaymentAccountRequest.$_createMessage);
  static RefreshMyPaymentAccountRequest? _defaultInstance;
}

class RefreshMyPaymentAccountResponse extends $pb.GeneratedMessage {
  factory RefreshMyPaymentAccountResponse() =>
      RefreshMyPaymentAccountResponse._();

  RefreshMyPaymentAccountResponse._();

  factory RefreshMyPaymentAccountResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshMyPaymentAccountResponse()..mergeFromBuffer(data, registry);
  factory RefreshMyPaymentAccountResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshMyPaymentAccountResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RefreshMyPaymentAccountResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: RefreshMyPaymentAccountResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshMyPaymentAccountResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshMyPaymentAccountResponse copyWith(
          void Function(RefreshMyPaymentAccountResponse) updates) =>
      super.copyWith(
              (message) => updates(message as RefreshMyPaymentAccountResponse))
          as RefreshMyPaymentAccountResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RefreshMyPaymentAccountResponse() / RefreshMyPaymentAccountResponse.new instead')
  static RefreshMyPaymentAccountResponse create() =>
      RefreshMyPaymentAccountResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RefreshMyPaymentAccountResponse._();
  @$core.override
  RefreshMyPaymentAccountResponse createEmptyInstance() =>
      RefreshMyPaymentAccountResponse._();
  @$core.pragma('dart2js:noInline')
  static RefreshMyPaymentAccountResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RefreshMyPaymentAccountResponse>(
          RefreshMyPaymentAccountResponse.$_createMessage);
  static RefreshMyPaymentAccountResponse? _defaultInstance;
}

class CompleteMyStoreOnboardingRequest extends $pb.GeneratedMessage {
  factory CompleteMyStoreOnboardingRequest({
    $core.String? etag,
  }) {
    final result = CompleteMyStoreOnboardingRequest._();
    if (etag != null) result.etag = etag;
    return result;
  }

  CompleteMyStoreOnboardingRequest._();

  factory CompleteMyStoreOnboardingRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CompleteMyStoreOnboardingRequest()..mergeFromBuffer(data, registry);
  factory CompleteMyStoreOnboardingRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CompleteMyStoreOnboardingRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CompleteMyStoreOnboardingRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: CompleteMyStoreOnboardingRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'etag')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CompleteMyStoreOnboardingRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CompleteMyStoreOnboardingRequest copyWith(
          void Function(CompleteMyStoreOnboardingRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CompleteMyStoreOnboardingRequest))
          as CompleteMyStoreOnboardingRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CompleteMyStoreOnboardingRequest() / CompleteMyStoreOnboardingRequest.new instead')
  static CompleteMyStoreOnboardingRequest create() =>
      CompleteMyStoreOnboardingRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CompleteMyStoreOnboardingRequest._();
  @$core.override
  CompleteMyStoreOnboardingRequest createEmptyInstance() =>
      CompleteMyStoreOnboardingRequest._();
  @$core.pragma('dart2js:noInline')
  static CompleteMyStoreOnboardingRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CompleteMyStoreOnboardingRequest>(
          CompleteMyStoreOnboardingRequest.$_createMessage);
  static CompleteMyStoreOnboardingRequest? _defaultInstance;

  /// 讀到的店家的 etag。
  @$pb.TagNumber(1)
  $core.String get etag => $_getSZ(0);
  @$pb.TagNumber(1)
  set etag($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEtag() => $_has(0);
  @$pb.TagNumber(1)
  void clearEtag() => $_clearField(1);
}

class CompleteMyStoreOnboardingResponse extends $pb.GeneratedMessage {
  factory CompleteMyStoreOnboardingResponse({
    Store? store,
  }) {
    final result = CompleteMyStoreOnboardingResponse._();
    if (store != null) result.store = store;
    return result;
  }

  CompleteMyStoreOnboardingResponse._();

  factory CompleteMyStoreOnboardingResponse.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CompleteMyStoreOnboardingResponse()..mergeFromBuffer(data, registry);
  factory CompleteMyStoreOnboardingResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CompleteMyStoreOnboardingResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CompleteMyStoreOnboardingResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: CompleteMyStoreOnboardingResponse.$_createMessage)
    ..aOM<Store>(1, _omitFieldNames ? '' : 'store',
        subBuilder: Store.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CompleteMyStoreOnboardingResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CompleteMyStoreOnboardingResponse copyWith(
          void Function(CompleteMyStoreOnboardingResponse) updates) =>
      super.copyWith((message) =>
              updates(message as CompleteMyStoreOnboardingResponse))
          as CompleteMyStoreOnboardingResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CompleteMyStoreOnboardingResponse() / CompleteMyStoreOnboardingResponse.new instead')
  static CompleteMyStoreOnboardingResponse create() =>
      CompleteMyStoreOnboardingResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      CompleteMyStoreOnboardingResponse._();
  @$core.override
  CompleteMyStoreOnboardingResponse createEmptyInstance() =>
      CompleteMyStoreOnboardingResponse._();
  @$core.pragma('dart2js:noInline')
  static CompleteMyStoreOnboardingResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CompleteMyStoreOnboardingResponse>(
          CompleteMyStoreOnboardingResponse.$_createMessage);
  static CompleteMyStoreOnboardingResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Store get store => $_getN(0);
  @$pb.TagNumber(1)
  set store(Store value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStore() => $_has(0);
  @$pb.TagNumber(1)
  void clearStore() => $_clearField(1);
  @$pb.TagNumber(1)
  Store ensureStore() => $_ensure(0);
}

class ShippingFeeSettings extends $pb.GeneratedMessage {
  factory ShippingFeeSettings({
    $fixnum.Int64? flatFee,
    $fixnum.Int64? freeShippingThreshold,
    $core.int? handlingDays,
    $core.String? etag,
    $2.Timestamp? createTime,
    $2.Timestamp? updateTime,
  }) {
    final result = ShippingFeeSettings._();
    if (flatFee != null) result.flatFee = flatFee;
    if (freeShippingThreshold != null)
      result.freeShippingThreshold = freeShippingThreshold;
    if (handlingDays != null) result.handlingDays = handlingDays;
    if (etag != null) result.etag = etag;
    if (createTime != null) result.createTime = createTime;
    if (updateTime != null) result.updateTime = updateTime;
    return result;
  }

  ShippingFeeSettings._();

  factory ShippingFeeSettings.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ShippingFeeSettings()..mergeFromBuffer(data, registry);
  factory ShippingFeeSettings.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ShippingFeeSettings()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ShippingFeeSettings',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ShippingFeeSettings.$_createMessage)
    ..aInt64(1, _omitFieldNames ? '' : 'flatFee')
    ..aInt64(2, _omitFieldNames ? '' : 'freeShippingThreshold')
    ..aI(3, _omitFieldNames ? '' : 'handlingDays')
    ..aOS(4, _omitFieldNames ? '' : 'etag')
    ..aOM<$2.Timestamp>(5, _omitFieldNames ? '' : 'createTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOM<$2.Timestamp>(6, _omitFieldNames ? '' : 'updateTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ShippingFeeSettings clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ShippingFeeSettings copyWith(void Function(ShippingFeeSettings) updates) =>
      super.copyWith((message) => updates(message as ShippingFeeSettings))
          as ShippingFeeSettings;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use ShippingFeeSettings() / ShippingFeeSettings.new instead')
  static ShippingFeeSettings create() => ShippingFeeSettings._();
  static $pb.GeneratedMessage $_createMessage() => ShippingFeeSettings._();
  @$core.override
  ShippingFeeSettings createEmptyInstance() => ShippingFeeSettings._();
  @$core.pragma('dart2js:noInline')
  static ShippingFeeSettings getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ShippingFeeSettings>(
          ShippingFeeSettings.$_createMessage);
  static ShippingFeeSettings? _defaultInstance;

  /// 新台幣整數元，範圍為 0 以上；0 表示免運。
  @$pb.TagNumber(1)
  $fixnum.Int64 get flatFee => $_getI64(0);
  @$pb.TagNumber(1)
  set flatFee($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasFlatFee() => $_has(0);
  @$pb.TagNumber(1)
  void clearFlatFee() => $_clearField(1);

  /// 新台幣整數元，範圍為 1 以上；未設定表示不提供免運。設定時 flat_fee 必須大於 0。
  @$pb.TagNumber(2)
  $fixnum.Int64 get freeShippingThreshold => $_getI64(1);
  @$pb.TagNumber(2)
  set freeShippingThreshold($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasFreeShippingThreshold() => $_has(1);
  @$pb.TagNumber(2)
  void clearFreeShippingThreshold() => $_clearField(2);

  /// 必填，範圍為 1 到 7 天。
  @$pb.TagNumber(3)
  $core.int get handlingDays => $_getIZ(2);
  @$pb.TagNumber(3)
  set handlingDays($core.int value) => $_setSignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasHandlingDays() => $_has(2);
  @$pb.TagNumber(3)
  void clearHandlingDays() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get etag => $_getSZ(3);
  @$pb.TagNumber(4)
  set etag($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasEtag() => $_has(3);
  @$pb.TagNumber(4)
  void clearEtag() => $_clearField(4);

  @$pb.TagNumber(5)
  $2.Timestamp get createTime => $_getN(4);
  @$pb.TagNumber(5)
  set createTime($2.Timestamp value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasCreateTime() => $_has(4);
  @$pb.TagNumber(5)
  void clearCreateTime() => $_clearField(5);
  @$pb.TagNumber(5)
  $2.Timestamp ensureCreateTime() => $_ensure(4);

  @$pb.TagNumber(6)
  $2.Timestamp get updateTime => $_getN(5);
  @$pb.TagNumber(6)
  set updateTime($2.Timestamp value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasUpdateTime() => $_has(5);
  @$pb.TagNumber(6)
  void clearUpdateTime() => $_clearField(6);
  @$pb.TagNumber(6)
  $2.Timestamp ensureUpdateTime() => $_ensure(5);
}

class GetMyShippingFeeRequest extends $pb.GeneratedMessage {
  factory GetMyShippingFeeRequest() => GetMyShippingFeeRequest._();

  GetMyShippingFeeRequest._();

  factory GetMyShippingFeeRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyShippingFeeRequest()..mergeFromBuffer(data, registry);
  factory GetMyShippingFeeRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyShippingFeeRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyShippingFeeRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyShippingFeeRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyShippingFeeRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyShippingFeeRequest copyWith(
          void Function(GetMyShippingFeeRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyShippingFeeRequest))
          as GetMyShippingFeeRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyShippingFeeRequest() / GetMyShippingFeeRequest.new instead')
  static GetMyShippingFeeRequest create() => GetMyShippingFeeRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetMyShippingFeeRequest._();
  @$core.override
  GetMyShippingFeeRequest createEmptyInstance() => GetMyShippingFeeRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyShippingFeeRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyShippingFeeRequest>(
          GetMyShippingFeeRequest.$_createMessage);
  static GetMyShippingFeeRequest? _defaultInstance;
}

class GetMyShippingFeeResponse extends $pb.GeneratedMessage {
  factory GetMyShippingFeeResponse({
    ShippingFeeSettings? settings,
  }) {
    final result = GetMyShippingFeeResponse._();
    if (settings != null) result.settings = settings;
    return result;
  }

  GetMyShippingFeeResponse._();

  factory GetMyShippingFeeResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyShippingFeeResponse()..mergeFromBuffer(data, registry);
  factory GetMyShippingFeeResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyShippingFeeResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyShippingFeeResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyShippingFeeResponse.$_createMessage)
    ..aOM<ShippingFeeSettings>(1, _omitFieldNames ? '' : 'settings',
        subBuilder: ShippingFeeSettings.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyShippingFeeResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyShippingFeeResponse copyWith(
          void Function(GetMyShippingFeeResponse) updates) =>
      super.copyWith((message) => updates(message as GetMyShippingFeeResponse))
          as GetMyShippingFeeResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyShippingFeeResponse() / GetMyShippingFeeResponse.new instead')
  static GetMyShippingFeeResponse create() => GetMyShippingFeeResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetMyShippingFeeResponse._();
  @$core.override
  GetMyShippingFeeResponse createEmptyInstance() =>
      GetMyShippingFeeResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyShippingFeeResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyShippingFeeResponse>(
          GetMyShippingFeeResponse.$_createMessage);
  static GetMyShippingFeeResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ShippingFeeSettings get settings => $_getN(0);
  @$pb.TagNumber(1)
  set settings(ShippingFeeSettings value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSettings() => $_has(0);
  @$pb.TagNumber(1)
  void clearSettings() => $_clearField(1);
  @$pb.TagNumber(1)
  ShippingFeeSettings ensureSettings() => $_ensure(0);
}

class SaveMyShippingFeeRequest extends $pb.GeneratedMessage {
  factory SaveMyShippingFeeRequest({
    ShippingFeeSettings? settings,
  }) {
    final result = SaveMyShippingFeeRequest._();
    if (settings != null) result.settings = settings;
    return result;
  }

  SaveMyShippingFeeRequest._();

  factory SaveMyShippingFeeRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SaveMyShippingFeeRequest()..mergeFromBuffer(data, registry);
  factory SaveMyShippingFeeRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SaveMyShippingFeeRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SaveMyShippingFeeRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SaveMyShippingFeeRequest.$_createMessage)
    ..aOM<ShippingFeeSettings>(1, _omitFieldNames ? '' : 'settings',
        subBuilder: ShippingFeeSettings.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SaveMyShippingFeeRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SaveMyShippingFeeRequest copyWith(
          void Function(SaveMyShippingFeeRequest) updates) =>
      super.copyWith((message) => updates(message as SaveMyShippingFeeRequest))
          as SaveMyShippingFeeRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SaveMyShippingFeeRequest() / SaveMyShippingFeeRequest.new instead')
  static SaveMyShippingFeeRequest create() => SaveMyShippingFeeRequest._();
  static $pb.GeneratedMessage $_createMessage() => SaveMyShippingFeeRequest._();
  @$core.override
  SaveMyShippingFeeRequest createEmptyInstance() =>
      SaveMyShippingFeeRequest._();
  @$core.pragma('dart2js:noInline')
  static SaveMyShippingFeeRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SaveMyShippingFeeRequest>(
          SaveMyShippingFeeRequest.$_createMessage);
  static SaveMyShippingFeeRequest? _defaultInstance;

  @$pb.TagNumber(1)
  ShippingFeeSettings get settings => $_getN(0);
  @$pb.TagNumber(1)
  set settings(ShippingFeeSettings value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSettings() => $_has(0);
  @$pb.TagNumber(1)
  void clearSettings() => $_clearField(1);
  @$pb.TagNumber(1)
  ShippingFeeSettings ensureSettings() => $_ensure(0);
}

class SaveMyShippingFeeResponse extends $pb.GeneratedMessage {
  factory SaveMyShippingFeeResponse({
    ShippingFeeSettings? settings,
  }) {
    final result = SaveMyShippingFeeResponse._();
    if (settings != null) result.settings = settings;
    return result;
  }

  SaveMyShippingFeeResponse._();

  factory SaveMyShippingFeeResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SaveMyShippingFeeResponse()..mergeFromBuffer(data, registry);
  factory SaveMyShippingFeeResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SaveMyShippingFeeResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SaveMyShippingFeeResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SaveMyShippingFeeResponse.$_createMessage)
    ..aOM<ShippingFeeSettings>(1, _omitFieldNames ? '' : 'settings',
        subBuilder: ShippingFeeSettings.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SaveMyShippingFeeResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SaveMyShippingFeeResponse copyWith(
          void Function(SaveMyShippingFeeResponse) updates) =>
      super.copyWith((message) => updates(message as SaveMyShippingFeeResponse))
          as SaveMyShippingFeeResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SaveMyShippingFeeResponse() / SaveMyShippingFeeResponse.new instead')
  static SaveMyShippingFeeResponse create() => SaveMyShippingFeeResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      SaveMyShippingFeeResponse._();
  @$core.override
  SaveMyShippingFeeResponse createEmptyInstance() =>
      SaveMyShippingFeeResponse._();
  @$core.pragma('dart2js:noInline')
  static SaveMyShippingFeeResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SaveMyShippingFeeResponse>(
          SaveMyShippingFeeResponse.$_createMessage);
  static SaveMyShippingFeeResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ShippingFeeSettings get settings => $_getN(0);
  @$pb.TagNumber(1)
  set settings(ShippingFeeSettings value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSettings() => $_has(0);
  @$pb.TagNumber(1)
  void clearSettings() => $_clearField(1);
  @$pb.TagNumber(1)
  ShippingFeeSettings ensureSettings() => $_ensure(0);
}

class ListMyFollowersRequest extends $pb.GeneratedMessage {
  factory ListMyFollowersRequest({
    $core.int? pageSize,
    $core.String? pageToken,
  }) {
    final result = ListMyFollowersRequest._();
    if (pageSize != null) result.pageSize = pageSize;
    if (pageToken != null) result.pageToken = pageToken;
    return result;
  }

  ListMyFollowersRequest._();

  factory ListMyFollowersRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyFollowersRequest()..mergeFromBuffer(data, registry);
  factory ListMyFollowersRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyFollowersRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMyFollowersRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListMyFollowersRequest.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'pageSize')
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyFollowersRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyFollowersRequest copyWith(
          void Function(ListMyFollowersRequest) updates) =>
      super.copyWith((message) => updates(message as ListMyFollowersRequest))
          as ListMyFollowersRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListMyFollowersRequest() / ListMyFollowersRequest.new instead')
  static ListMyFollowersRequest create() => ListMyFollowersRequest._();
  static $pb.GeneratedMessage $_createMessage() => ListMyFollowersRequest._();
  @$core.override
  ListMyFollowersRequest createEmptyInstance() => ListMyFollowersRequest._();
  @$core.pragma('dart2js:noInline')
  static ListMyFollowersRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMyFollowersRequest>(
          ListMyFollowersRequest.$_createMessage);
  static ListMyFollowersRequest? _defaultInstance;

  /// 預設 20，上限 100。
  @$pb.TagNumber(1)
  $core.int get pageSize => $_getIZ(0);
  @$pb.TagNumber(1)
  set pageSize($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPageSize() => $_has(0);
  @$pb.TagNumber(1)
  void clearPageSize() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get pageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set pageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearPageToken() => $_clearField(2);
}

class ListMyFollowersResponse extends $pb.GeneratedMessage {
  factory ListMyFollowersResponse({
    $core.Iterable<Follower>? followers,
    $core.String? nextPageToken,
  }) {
    final result = ListMyFollowersResponse._();
    if (followers != null) result.followers.addAll(followers);
    if (nextPageToken != null) result.nextPageToken = nextPageToken;
    return result;
  }

  ListMyFollowersResponse._();

  factory ListMyFollowersResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyFollowersResponse()..mergeFromBuffer(data, registry);
  factory ListMyFollowersResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyFollowersResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMyFollowersResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListMyFollowersResponse.$_createMessage)
    ..pPM<Follower>(1, _omitFieldNames ? '' : 'followers',
        subBuilder: Follower.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'nextPageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyFollowersResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyFollowersResponse copyWith(
          void Function(ListMyFollowersResponse) updates) =>
      super.copyWith((message) => updates(message as ListMyFollowersResponse))
          as ListMyFollowersResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListMyFollowersResponse() / ListMyFollowersResponse.new instead')
  static ListMyFollowersResponse create() => ListMyFollowersResponse._();
  static $pb.GeneratedMessage $_createMessage() => ListMyFollowersResponse._();
  @$core.override
  ListMyFollowersResponse createEmptyInstance() => ListMyFollowersResponse._();
  @$core.pragma('dart2js:noInline')
  static ListMyFollowersResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMyFollowersResponse>(
          ListMyFollowersResponse.$_createMessage);
  static ListMyFollowersResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<Follower> get followers => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get nextPageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextPageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNextPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextPageToken() => $_clearField(2);
}

/// BuyerCard 是賣家看到的買家卡片。
class BuyerCard extends $pb.GeneratedMessage {
  factory BuyerCard({
    $core.String? id,
    $core.bool? deleted,
    $core.String? displayName,
    $1.Image? avatar,
  }) {
    final result = BuyerCard._();
    if (id != null) result.id = id;
    if (deleted != null) result.deleted = deleted;
    if (displayName != null) result.displayName = displayName;
    if (avatar != null) result.avatar = avatar;
    return result;
  }

  BuyerCard._();

  factory BuyerCard.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BuyerCard()..mergeFromBuffer(data, registry);
  factory BuyerCard.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BuyerCard()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BuyerCard',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: BuyerCard.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOB(2, _omitFieldNames ? '' : 'deleted')
    ..aOS(3, _omitFieldNames ? '' : 'displayName')
    ..aOM<$1.Image>(4, _omitFieldNames ? '' : 'avatar',
        subBuilder: $1.Image.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BuyerCard clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BuyerCard copyWith(void Function(BuyerCard) updates) =>
      super.copyWith((message) => updates(message as BuyerCard)) as BuyerCard;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use BuyerCard() / BuyerCard.new instead')
  static BuyerCard create() => BuyerCard._();
  static $pb.GeneratedMessage $_createMessage() => BuyerCard._();
  @$core.override
  BuyerCard createEmptyInstance() => BuyerCard._();
  @$core.pragma('dart2js:noInline')
  static BuyerCard getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BuyerCard>(BuyerCard.$_createMessage);
  static BuyerCard? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  /// 買家已刪除帳號：只有 id，其他欄位不設，client 顯示「已刪除的帳號」。
  @$pb.TagNumber(2)
  $core.bool get deleted => $_getBF(1);
  @$pb.TagNumber(2)
  set deleted($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeleted() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeleted() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get displayName => $_getSZ(2);
  @$pb.TagNumber(3)
  set displayName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDisplayName() => $_has(2);
  @$pb.TagNumber(3)
  void clearDisplayName() => $_clearField(3);

  @$pb.TagNumber(4)
  $1.Image get avatar => $_getN(3);
  @$pb.TagNumber(4)
  set avatar($1.Image value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasAvatar() => $_has(3);
  @$pb.TagNumber(4)
  void clearAvatar() => $_clearField(4);
  @$pb.TagNumber(4)
  $1.Image ensureAvatar() => $_ensure(3);
}

/// Follower 是追蹤店家的買家。
class Follower extends $pb.GeneratedMessage {
  factory Follower({
    BuyerCard? buyer,
    $2.Timestamp? createTime,
  }) {
    final result = Follower._();
    if (buyer != null) result.buyer = buyer;
    if (createTime != null) result.createTime = createTime;
    return result;
  }

  Follower._();

  factory Follower.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Follower()..mergeFromBuffer(data, registry);
  factory Follower.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Follower()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Follower',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: Follower.$_createMessage)
    ..aOM<BuyerCard>(1, _omitFieldNames ? '' : 'buyer',
        subBuilder: BuyerCard.$_createMessage)
    ..aOM<$2.Timestamp>(2, _omitFieldNames ? '' : 'createTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Follower clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Follower copyWith(void Function(Follower) updates) =>
      super.copyWith((message) => updates(message as Follower)) as Follower;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Follower() / Follower.new instead')
  static Follower create() => Follower._();
  static $pb.GeneratedMessage $_createMessage() => Follower._();
  @$core.override
  Follower createEmptyInstance() => Follower._();
  @$core.pragma('dart2js:noInline')
  static Follower getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Follower>(Follower.$_createMessage);
  static Follower? _defaultInstance;

  @$pb.TagNumber(1)
  BuyerCard get buyer => $_getN(0);
  @$pb.TagNumber(1)
  set buyer(BuyerCard value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasBuyer() => $_has(0);
  @$pb.TagNumber(1)
  void clearBuyer() => $_clearField(1);
  @$pb.TagNumber(1)
  BuyerCard ensureBuyer() => $_ensure(0);

  @$pb.TagNumber(2)
  $2.Timestamp get createTime => $_getN(1);
  @$pb.TagNumber(2)
  set createTime($2.Timestamp value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasCreateTime() => $_has(1);
  @$pb.TagNumber(2)
  void clearCreateTime() => $_clearField(2);
  @$pb.TagNumber(2)
  $2.Timestamp ensureCreateTime() => $_ensure(1);
}

class GetMyDashboardRequest extends $pb.GeneratedMessage {
  factory GetMyDashboardRequest() => GetMyDashboardRequest._();

  GetMyDashboardRequest._();

  factory GetMyDashboardRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyDashboardRequest()..mergeFromBuffer(data, registry);
  factory GetMyDashboardRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyDashboardRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyDashboardRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyDashboardRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyDashboardRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyDashboardRequest copyWith(
          void Function(GetMyDashboardRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyDashboardRequest))
          as GetMyDashboardRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyDashboardRequest() / GetMyDashboardRequest.new instead')
  static GetMyDashboardRequest create() => GetMyDashboardRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetMyDashboardRequest._();
  @$core.override
  GetMyDashboardRequest createEmptyInstance() => GetMyDashboardRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyDashboardRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyDashboardRequest>(
          GetMyDashboardRequest.$_createMessage);
  static GetMyDashboardRequest? _defaultInstance;
}

class GetMyDashboardResponse extends $pb.GeneratedMessage {
  factory GetMyDashboardResponse({
    Dashboard? dashboard,
  }) {
    final result = GetMyDashboardResponse._();
    if (dashboard != null) result.dashboard = dashboard;
    return result;
  }

  GetMyDashboardResponse._();

  factory GetMyDashboardResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyDashboardResponse()..mergeFromBuffer(data, registry);
  factory GetMyDashboardResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyDashboardResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyDashboardResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyDashboardResponse.$_createMessage)
    ..aOM<Dashboard>(1, _omitFieldNames ? '' : 'dashboard',
        subBuilder: Dashboard.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyDashboardResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyDashboardResponse copyWith(
          void Function(GetMyDashboardResponse) updates) =>
      super.copyWith((message) => updates(message as GetMyDashboardResponse))
          as GetMyDashboardResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyDashboardResponse() / GetMyDashboardResponse.new instead')
  static GetMyDashboardResponse create() => GetMyDashboardResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetMyDashboardResponse._();
  @$core.override
  GetMyDashboardResponse createEmptyInstance() => GetMyDashboardResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyDashboardResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyDashboardResponse>(
          GetMyDashboardResponse.$_createMessage);
  static GetMyDashboardResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Dashboard get dashboard => $_getN(0);
  @$pb.TagNumber(1)
  set dashboard(Dashboard value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasDashboard() => $_has(0);
  @$pb.TagNumber(1)
  void clearDashboard() => $_clearField(1);
  @$pb.TagNumber(1)
  Dashboard ensureDashboard() => $_ensure(0);
}

/// Dashboard 是賣家首頁儀表板。兩個期間由伺服器固定（不接受參數）：current_period 是最近 7 個完整的台北日曆日、不含
/// 今天，previous_period 是它前面緊鄰的 7 日。四個區塊各自來自不同的模組，讀不到時（失敗、逾時、數值超出範圍）該
/// 區塊不設，不是 0。
class Dashboard extends $pb.GeneratedMessage {
  factory Dashboard({
    DashboardPeriod? currentPeriod,
    DashboardPeriod? previousPeriod,
    DashboardSales? sales,
    DashboardFollowers? followers,
    PeriodCount? productViews,
    OrderStatusCounts? orderStatusCounts,
  }) {
    final result = Dashboard._();
    if (currentPeriod != null) result.currentPeriod = currentPeriod;
    if (previousPeriod != null) result.previousPeriod = previousPeriod;
    if (sales != null) result.sales = sales;
    if (followers != null) result.followers = followers;
    if (productViews != null) result.productViews = productViews;
    if (orderStatusCounts != null) result.orderStatusCounts = orderStatusCounts;
    return result;
  }

  Dashboard._();

  factory Dashboard.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Dashboard()..mergeFromBuffer(data, registry);
  factory Dashboard.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Dashboard()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Dashboard',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: Dashboard.$_createMessage)
    ..aOM<DashboardPeriod>(1, _omitFieldNames ? '' : 'currentPeriod',
        subBuilder: DashboardPeriod.$_createMessage)
    ..aOM<DashboardPeriod>(2, _omitFieldNames ? '' : 'previousPeriod',
        subBuilder: DashboardPeriod.$_createMessage)
    ..aOM<DashboardSales>(3, _omitFieldNames ? '' : 'sales',
        subBuilder: DashboardSales.$_createMessage)
    ..aOM<DashboardFollowers>(4, _omitFieldNames ? '' : 'followers',
        subBuilder: DashboardFollowers.$_createMessage)
    ..aOM<PeriodCount>(5, _omitFieldNames ? '' : 'productViews',
        subBuilder: PeriodCount.$_createMessage)
    ..aOM<OrderStatusCounts>(6, _omitFieldNames ? '' : 'orderStatusCounts',
        subBuilder: OrderStatusCounts.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Dashboard clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Dashboard copyWith(void Function(Dashboard) updates) =>
      super.copyWith((message) => updates(message as Dashboard)) as Dashboard;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Dashboard() / Dashboard.new instead')
  static Dashboard create() => Dashboard._();
  static $pb.GeneratedMessage $_createMessage() => Dashboard._();
  @$core.override
  Dashboard createEmptyInstance() => Dashboard._();
  @$core.pragma('dart2js:noInline')
  static Dashboard getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Dashboard>(Dashboard.$_createMessage);
  static Dashboard? _defaultInstance;

  @$pb.TagNumber(1)
  DashboardPeriod get currentPeriod => $_getN(0);
  @$pb.TagNumber(1)
  set currentPeriod(DashboardPeriod value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasCurrentPeriod() => $_has(0);
  @$pb.TagNumber(1)
  void clearCurrentPeriod() => $_clearField(1);
  @$pb.TagNumber(1)
  DashboardPeriod ensureCurrentPeriod() => $_ensure(0);

  @$pb.TagNumber(2)
  DashboardPeriod get previousPeriod => $_getN(1);
  @$pb.TagNumber(2)
  set previousPeriod(DashboardPeriod value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasPreviousPeriod() => $_has(1);
  @$pb.TagNumber(2)
  void clearPreviousPeriod() => $_clearField(2);
  @$pb.TagNumber(2)
  DashboardPeriod ensurePreviousPeriod() => $_ensure(1);

  /// 銷售；讀不到時不設。
  @$pb.TagNumber(3)
  DashboardSales get sales => $_getN(2);
  @$pb.TagNumber(3)
  set sales(DashboardSales value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasSales() => $_has(2);
  @$pb.TagNumber(3)
  void clearSales() => $_clearField(3);
  @$pb.TagNumber(3)
  DashboardSales ensureSales() => $_ensure(2);

  /// 粉絲；讀不到時不設。
  @$pb.TagNumber(4)
  DashboardFollowers get followers => $_getN(3);
  @$pb.TagNumber(4)
  set followers(DashboardFollowers value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasFollowers() => $_has(3);
  @$pb.TagNumber(4)
  void clearFollowers() => $_clearField(4);
  @$pb.TagNumber(4)
  DashboardFollowers ensureFollowers() => $_ensure(3);

  /// 商品瀏覽數：店家全部商品在期間內的總次數、不去重（匿名訪客與登入買家合計）。來自每日彙總，彙總每 5 分鐘更新一次，
  /// 所以最近一次的瀏覽可能還沒計入，期間的最後一天也一樣；讀不到時不設。
  @$pb.TagNumber(5)
  PeriodCount get productViews => $_getN(4);
  @$pb.TagNumber(5)
  set productViews(PeriodCount value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasProductViews() => $_has(4);
  @$pb.TagNumber(5)
  void clearProductViews() => $_clearField(5);
  @$pb.TagNumber(5)
  PeriodCount ensureProductViews() => $_ensure(4);

  /// 訂單狀態的目前快照，不屬於任何期間；讀不到時不設。
  @$pb.TagNumber(6)
  OrderStatusCounts get orderStatusCounts => $_getN(5);
  @$pb.TagNumber(6)
  set orderStatusCounts(OrderStatusCounts value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasOrderStatusCounts() => $_has(5);
  @$pb.TagNumber(6)
  void clearOrderStatusCounts() => $_clearField(6);
  @$pb.TagNumber(6)
  OrderStatusCounts ensureOrderStatusCounts() => $_ensure(5);
}

/// DashboardPeriod 是一個期間，以台北日曆日表示，含頭含尾（共 7 日）。
class DashboardPeriod extends $pb.GeneratedMessage {
  factory DashboardPeriod({
    $6.Date? firstDate,
    $6.Date? lastDate,
  }) {
    final result = DashboardPeriod._();
    if (firstDate != null) result.firstDate = firstDate;
    if (lastDate != null) result.lastDate = lastDate;
    return result;
  }

  DashboardPeriod._();

  factory DashboardPeriod.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DashboardPeriod()..mergeFromBuffer(data, registry);
  factory DashboardPeriod.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DashboardPeriod()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DashboardPeriod',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: DashboardPeriod.$_createMessage)
    ..aOM<$6.Date>(1, _omitFieldNames ? '' : 'firstDate',
        subBuilder: $6.Date.$_createMessage)
    ..aOM<$6.Date>(2, _omitFieldNames ? '' : 'lastDate',
        subBuilder: $6.Date.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DashboardPeriod clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DashboardPeriod copyWith(void Function(DashboardPeriod) updates) =>
      super.copyWith((message) => updates(message as DashboardPeriod))
          as DashboardPeriod;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DashboardPeriod() / DashboardPeriod.new instead')
  static DashboardPeriod create() => DashboardPeriod._();
  static $pb.GeneratedMessage $_createMessage() => DashboardPeriod._();
  @$core.override
  DashboardPeriod createEmptyInstance() => DashboardPeriod._();
  @$core.pragma('dart2js:noInline')
  static DashboardPeriod getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<DashboardPeriod>(
          DashboardPeriod.$_createMessage);
  static DashboardPeriod? _defaultInstance;

  @$pb.TagNumber(1)
  $6.Date get firstDate => $_getN(0);
  @$pb.TagNumber(1)
  set firstDate($6.Date value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasFirstDate() => $_has(0);
  @$pb.TagNumber(1)
  void clearFirstDate() => $_clearField(1);
  @$pb.TagNumber(1)
  $6.Date ensureFirstDate() => $_ensure(0);

  @$pb.TagNumber(2)
  $6.Date get lastDate => $_getN(1);
  @$pb.TagNumber(2)
  set lastDate($6.Date value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasLastDate() => $_has(1);
  @$pb.TagNumber(2)
  void clearLastDate() => $_clearField(2);
  @$pb.TagNumber(2)
  $6.Date ensureLastDate() => $_ensure(1);
}

/// PeriodAmount 是兩個期間的金額，新台幣元。
class PeriodAmount extends $pb.GeneratedMessage {
  factory PeriodAmount({
    $fixnum.Int64? current,
    $fixnum.Int64? previous,
  }) {
    final result = PeriodAmount._();
    if (current != null) result.current = current;
    if (previous != null) result.previous = previous;
    return result;
  }

  PeriodAmount._();

  factory PeriodAmount.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PeriodAmount()..mergeFromBuffer(data, registry);
  factory PeriodAmount.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PeriodAmount()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PeriodAmount',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: PeriodAmount.$_createMessage)
    ..aInt64(1, _omitFieldNames ? '' : 'current')
    ..aInt64(2, _omitFieldNames ? '' : 'previous')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PeriodAmount clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PeriodAmount copyWith(void Function(PeriodAmount) updates) =>
      super.copyWith((message) => updates(message as PeriodAmount))
          as PeriodAmount;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PeriodAmount() / PeriodAmount.new instead')
  static PeriodAmount create() => PeriodAmount._();
  static $pb.GeneratedMessage $_createMessage() => PeriodAmount._();
  @$core.override
  PeriodAmount createEmptyInstance() => PeriodAmount._();
  @$core.pragma('dart2js:noInline')
  static PeriodAmount getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PeriodAmount>(
          PeriodAmount.$_createMessage);
  static PeriodAmount? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get current => $_getI64(0);
  @$pb.TagNumber(1)
  set current($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCurrent() => $_has(0);
  @$pb.TagNumber(1)
  void clearCurrent() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get previous => $_getI64(1);
  @$pb.TagNumber(2)
  set previous($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPrevious() => $_has(1);
  @$pb.TagNumber(2)
  void clearPrevious() => $_clearField(2);
}

/// PeriodCount 是兩個期間的次數。
class PeriodCount extends $pb.GeneratedMessage {
  factory PeriodCount({
    $core.int? current,
    $core.int? previous,
  }) {
    final result = PeriodCount._();
    if (current != null) result.current = current;
    if (previous != null) result.previous = previous;
    return result;
  }

  PeriodCount._();

  factory PeriodCount.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PeriodCount()..mergeFromBuffer(data, registry);
  factory PeriodCount.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PeriodCount()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PeriodCount',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: PeriodCount.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'current')
    ..aI(2, _omitFieldNames ? '' : 'previous')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PeriodCount clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PeriodCount copyWith(void Function(PeriodCount) updates) =>
      super.copyWith((message) => updates(message as PeriodCount))
          as PeriodCount;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PeriodCount() / PeriodCount.new instead')
  static PeriodCount create() => PeriodCount._();
  static $pb.GeneratedMessage $_createMessage() => PeriodCount._();
  @$core.override
  PeriodCount createEmptyInstance() => PeriodCount._();
  @$core.pragma('dart2js:noInline')
  static PeriodCount getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PeriodCount>(
          PeriodCount.$_createMessage);
  static PeriodCount? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get current => $_getIZ(0);
  @$pb.TagNumber(1)
  set current($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCurrent() => $_has(0);
  @$pb.TagNumber(1)
  void clearCurrent() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get previous => $_getIZ(1);
  @$pb.TagNumber(2)
  set previous($core.int value) => $_setSignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPrevious() => $_has(1);
  @$pb.TagNumber(2)
  void clearPrevious() => $_clearField(2);
}

/// DashboardSales 的三個數字都來自成立訂單：已付款、未取消、未全額退款的訂單，以付款時間落在期間內計（不是下單時間）。
/// 店家自己買自己的訂單照樣計入。退款發生在訂單付款的期間之後時，那個過去的期間會變小，所以同一個期間在不同時間
/// 讀到的值可能不同。
class DashboardSales extends $pb.GeneratedMessage {
  factory DashboardSales({
    PeriodAmount? revenue,
    PeriodCount? orders,
    PeriodCount? customers,
  }) {
    final result = DashboardSales._();
    if (revenue != null) result.revenue = revenue;
    if (orders != null) result.orders = orders;
    if (customers != null) result.customers = customers;
    return result;
  }

  DashboardSales._();

  factory DashboardSales.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DashboardSales()..mergeFromBuffer(data, registry);
  factory DashboardSales.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DashboardSales()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DashboardSales',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: DashboardSales.$_createMessage)
    ..aOM<PeriodAmount>(1, _omitFieldNames ? '' : 'revenue',
        subBuilder: PeriodAmount.$_createMessage)
    ..aOM<PeriodCount>(2, _omitFieldNames ? '' : 'orders',
        subBuilder: PeriodCount.$_createMessage)
    ..aOM<PeriodCount>(3, _omitFieldNames ? '' : 'customers',
        subBuilder: PeriodCount.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DashboardSales clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DashboardSales copyWith(void Function(DashboardSales) updates) =>
      super.copyWith((message) => updates(message as DashboardSales))
          as DashboardSales;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DashboardSales() / DashboardSales.new instead')
  static DashboardSales create() => DashboardSales._();
  static $pb.GeneratedMessage $_createMessage() => DashboardSales._();
  @$core.override
  DashboardSales createEmptyInstance() => DashboardSales._();
  @$core.pragma('dart2js:noInline')
  static DashboardSales getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<DashboardSales>(
          DashboardSales.$_createMessage);
  static DashboardSales? _defaultInstance;

  /// 營收：成立訂單的實付金額，扣掉已完成的退款金額。
  @$pb.TagNumber(1)
  PeriodAmount get revenue => $_getN(0);
  @$pb.TagNumber(1)
  set revenue(PeriodAmount value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasRevenue() => $_has(0);
  @$pb.TagNumber(1)
  void clearRevenue() => $_clearField(1);
  @$pb.TagNumber(1)
  PeriodAmount ensureRevenue() => $_ensure(0);

  /// 成立訂單數。
  @$pb.TagNumber(2)
  PeriodCount get orders => $_getN(1);
  @$pb.TagNumber(2)
  set orders(PeriodCount value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasOrders() => $_has(1);
  @$pb.TagNumber(2)
  void clearOrders() => $_clearField(2);
  @$pb.TagNumber(2)
  PeriodCount ensureOrders() => $_ensure(1);

  /// 顧客數：期間內有成立訂單的不重複買家數；同一個買家在兩個期間都買過，兩邊都計一次。
  @$pb.TagNumber(3)
  PeriodCount get customers => $_getN(2);
  @$pb.TagNumber(3)
  set customers(PeriodCount value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasCustomers() => $_has(2);
  @$pb.TagNumber(3)
  void clearCustomers() => $_clearField(3);
  @$pb.TagNumber(3)
  PeriodCount ensureCustomers() => $_ensure(2);
}

/// DashboardFollowers 是店家的粉絲。
class DashboardFollowers extends $pb.GeneratedMessage {
  factory DashboardFollowers({
    $core.int? total,
    PeriodCount? newFollowers,
  }) {
    final result = DashboardFollowers._();
    if (total != null) result.total = total;
    if (newFollowers != null) result.newFollowers = newFollowers;
    return result;
  }

  DashboardFollowers._();

  factory DashboardFollowers.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DashboardFollowers()..mergeFromBuffer(data, registry);
  factory DashboardFollowers.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DashboardFollowers()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DashboardFollowers',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: DashboardFollowers.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'total')
    ..aOM<PeriodCount>(2, _omitFieldNames ? '' : 'newFollowers',
        subBuilder: PeriodCount.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DashboardFollowers clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DashboardFollowers copyWith(void Function(DashboardFollowers) updates) =>
      super.copyWith((message) => updates(message as DashboardFollowers))
          as DashboardFollowers;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DashboardFollowers() / DashboardFollowers.new instead')
  static DashboardFollowers create() => DashboardFollowers._();
  static $pb.GeneratedMessage $_createMessage() => DashboardFollowers._();
  @$core.override
  DashboardFollowers createEmptyInstance() => DashboardFollowers._();
  @$core.pragma('dart2js:noInline')
  static DashboardFollowers getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DashboardFollowers>(
          DashboardFollowers.$_createMessage);
  static DashboardFollowers? _defaultInstance;

  /// 目前的粉絲總數，不屬於任何期間。
  @$pb.TagNumber(1)
  $core.int get total => $_getIZ(0);
  @$pb.TagNumber(1)
  set total($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasTotal() => $_has(0);
  @$pb.TagNumber(1)
  void clearTotal() => $_clearField(1);

  /// 期間內新增的追蹤次數（以追蹤時間計）。
  @$pb.TagNumber(2)
  PeriodCount get newFollowers => $_getN(1);
  @$pb.TagNumber(2)
  set newFollowers(PeriodCount value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasNewFollowers() => $_has(1);
  @$pb.TagNumber(2)
  void clearNewFollowers() => $_clearField(2);
  @$pb.TagNumber(2)
  PeriodCount ensureNewFollowers() => $_ensure(1);
}

/// OrderStatusCounts 是店家訂單狀態的目前快照，共同的規則：店家自己買的訂單不計，待付款的訂單不計；有售後處理中的訂單
/// 不在前三項，只算在 aftersales_count。前三項互斥。
class OrderStatusCounts extends $pb.GeneratedMessage {
  factory OrderStatusCounts({
    $core.int? pendingShipmentCount,
    $core.int? inProgressCount,
    $core.int? closedCount,
    $core.int? aftersalesCount,
  }) {
    final result = OrderStatusCounts._();
    if (pendingShipmentCount != null)
      result.pendingShipmentCount = pendingShipmentCount;
    if (inProgressCount != null) result.inProgressCount = inProgressCount;
    if (closedCount != null) result.closedCount = closedCount;
    if (aftersalesCount != null) result.aftersalesCount = aftersalesCount;
    return result;
  }

  OrderStatusCounts._();

  factory OrderStatusCounts.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OrderStatusCounts()..mergeFromBuffer(data, registry);
  factory OrderStatusCounts.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OrderStatusCounts()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OrderStatusCounts',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: OrderStatusCounts.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'pendingShipmentCount')
    ..aI(2, _omitFieldNames ? '' : 'inProgressCount')
    ..aI(3, _omitFieldNames ? '' : 'closedCount')
    ..aI(4, _omitFieldNames ? '' : 'aftersalesCount')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OrderStatusCounts clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OrderStatusCounts copyWith(void Function(OrderStatusCounts) updates) =>
      super.copyWith((message) => updates(message as OrderStatusCounts))
          as OrderStatusCounts;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use OrderStatusCounts() / OrderStatusCounts.new instead')
  static OrderStatusCounts create() => OrderStatusCounts._();
  static $pb.GeneratedMessage $_createMessage() => OrderStatusCounts._();
  @$core.override
  OrderStatusCounts createEmptyInstance() => OrderStatusCounts._();
  @$core.pragma('dart2js:noInline')
  static OrderStatusCounts getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<OrderStatusCounts>(
          OrderStatusCounts.$_createMessage);
  static OrderStatusCounts? _defaultInstance;

  /// 待出貨：已付款與待出貨的訂單。
  @$pb.TagNumber(1)
  $core.int get pendingShipmentCount => $_getIZ(0);
  @$pb.TagNumber(1)
  set pendingShipmentCount($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPendingShipmentCount() => $_has(0);
  @$pb.TagNumber(1)
  void clearPendingShipmentCount() => $_clearField(1);

  /// 進行中：配送中、待取貨、物流異常與已送達（買家還沒確認收貨）的訂單。
  @$pb.TagNumber(2)
  $core.int get inProgressCount => $_getIZ(1);
  @$pb.TagNumber(2)
  set inProgressCount($core.int value) => $_setSignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasInProgressCount() => $_has(1);
  @$pb.TagNumber(2)
  void clearInProgressCount() => $_clearField(2);

  /// 已結束：賣家不需要再處理的訂單，包含已完成、部分退款、全額退款與已取消，以及售後已經結案、訂單狀態卻還沒進入終態的
  /// 訂單。因為含已取消與全額退款，所以不是成交數。
  @$pb.TagNumber(3)
  $core.int get closedCount => $_getIZ(2);
  @$pb.TagNumber(3)
  set closedCount($core.int value) => $_setSignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasClosedCount() => $_has(2);
  @$pb.TagNumber(3)
  void clearClosedCount() => $_clearField(3);

  /// 售後處理中：進行中的售後案件數。
  @$pb.TagNumber(4)
  $core.int get aftersalesCount => $_getIZ(3);
  @$pb.TagNumber(4)
  set aftersalesCount($core.int value) => $_setSignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAftersalesCount() => $_has(3);
  @$pb.TagNumber(4)
  void clearAftersalesCount() => $_clearField(4);
}

class CloseMyStoreRequest extends $pb.GeneratedMessage {
  factory CloseMyStoreRequest() => CloseMyStoreRequest._();

  CloseMyStoreRequest._();

  factory CloseMyStoreRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloseMyStoreRequest()..mergeFromBuffer(data, registry);
  factory CloseMyStoreRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloseMyStoreRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloseMyStoreRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: CloseMyStoreRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloseMyStoreRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloseMyStoreRequest copyWith(void Function(CloseMyStoreRequest) updates) =>
      super.copyWith((message) => updates(message as CloseMyStoreRequest))
          as CloseMyStoreRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use CloseMyStoreRequest() / CloseMyStoreRequest.new instead')
  static CloseMyStoreRequest create() => CloseMyStoreRequest._();
  static $pb.GeneratedMessage $_createMessage() => CloseMyStoreRequest._();
  @$core.override
  CloseMyStoreRequest createEmptyInstance() => CloseMyStoreRequest._();
  @$core.pragma('dart2js:noInline')
  static CloseMyStoreRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloseMyStoreRequest>(
          CloseMyStoreRequest.$_createMessage);
  static CloseMyStoreRequest? _defaultInstance;
}

class CloseMyStoreResponse extends $pb.GeneratedMessage {
  factory CloseMyStoreResponse({
    Store? store,
  }) {
    final result = CloseMyStoreResponse._();
    if (store != null) result.store = store;
    return result;
  }

  CloseMyStoreResponse._();

  factory CloseMyStoreResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloseMyStoreResponse()..mergeFromBuffer(data, registry);
  factory CloseMyStoreResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloseMyStoreResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloseMyStoreResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: CloseMyStoreResponse.$_createMessage)
    ..aOM<Store>(1, _omitFieldNames ? '' : 'store',
        subBuilder: Store.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloseMyStoreResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloseMyStoreResponse copyWith(void Function(CloseMyStoreResponse) updates) =>
      super.copyWith((message) => updates(message as CloseMyStoreResponse))
          as CloseMyStoreResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloseMyStoreResponse() / CloseMyStoreResponse.new instead')
  static CloseMyStoreResponse create() => CloseMyStoreResponse._();
  static $pb.GeneratedMessage $_createMessage() => CloseMyStoreResponse._();
  @$core.override
  CloseMyStoreResponse createEmptyInstance() => CloseMyStoreResponse._();
  @$core.pragma('dart2js:noInline')
  static CloseMyStoreResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloseMyStoreResponse>(
          CloseMyStoreResponse.$_createMessage);
  static CloseMyStoreResponse? _defaultInstance;

  /// 關閉後的店家：status 是 CLOSED，logo 與封面已清掉。
  @$pb.TagNumber(1)
  Store get store => $_getN(0);
  @$pb.TagNumber(1)
  set store(Store value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStore() => $_has(0);
  @$pb.TagNumber(1)
  void clearStore() => $_clearField(1);
  @$pb.TagNumber(1)
  Store ensureStore() => $_ensure(0);
}

/// KYCIssue 是退回時指出的一個問題：哪個欄位（文件類的欄位可以再指到哪一張）、什麼原因、給賣家看的說明。不含欄位的值。
class KYCIssue extends $pb.GeneratedMessage {
  factory KYCIssue({
    KYCField? field_1,
    $core.String? documentAssetId,
    KYCIssueCode? code,
    $core.String? message,
  }) {
    final result = KYCIssue._();
    if (field_1 != null) result.field_1 = field_1;
    if (documentAssetId != null) result.documentAssetId = documentAssetId;
    if (code != null) result.code = code;
    if (message != null) result.message = message;
    return result;
  }

  KYCIssue._();

  factory KYCIssue.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KYCIssue()..mergeFromBuffer(data, registry);
  factory KYCIssue.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KYCIssue()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'KYCIssue',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: KYCIssue.$_createMessage)
    ..aE<KYCField>(1, _omitFieldNames ? '' : 'field',
        enumValues: KYCField.values)
    ..aOS(2, _omitFieldNames ? '' : 'documentAssetId')
    ..aE<KYCIssueCode>(3, _omitFieldNames ? '' : 'code',
        enumValues: KYCIssueCode.values)
    ..aOS(4, _omitFieldNames ? '' : 'message')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KYCIssue clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KYCIssue copyWith(void Function(KYCIssue) updates) =>
      super.copyWith((message) => updates(message as KYCIssue)) as KYCIssue;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use KYCIssue() / KYCIssue.new instead')
  static KYCIssue create() => KYCIssue._();
  static $pb.GeneratedMessage $_createMessage() => KYCIssue._();
  @$core.override
  KYCIssue createEmptyInstance() => KYCIssue._();
  @$core.pragma('dart2js:noInline')
  static KYCIssue getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<KYCIssue>(KYCIssue.$_createMessage);
  static KYCIssue? _defaultInstance;

  /// 有問題的欄位。
  @$pb.TagNumber(1)
  KYCField get field_1 => $_getN(0);
  @$pb.TagNumber(1)
  set field_1(KYCField value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasField_1() => $_has(0);
  @$pb.TagNumber(1)
  void clearField_1() => $_clearField(1);

  /// field 是文件類（business.company_documents）時，指出的那一張文件的 asset_id
  /// （KYCDocument.asset_id），公司文件有多張時用它指到其中一張，順序改變也不會指錯。非文件類的欄位必須是空字串。
  /// 文件類欄位的規則依原因碼：UNREADABLE、EXPIRED、MISMATCH、INVALID 必須指定是哪一張文件（這些問題出在某一張文件上）；
  /// MISSING 不可以指定（缺的是整個位置，沒有那一張）；OTHER 兩者皆可。違反時 RejectKYC 回 invalid_argument。
  @$pb.TagNumber(2)
  $core.String get documentAssetId => $_getSZ(1);
  @$pb.TagNumber(2)
  set documentAssetId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDocumentAssetId() => $_has(1);
  @$pb.TagNumber(2)
  void clearDocumentAssetId() => $_clearField(2);

  @$pb.TagNumber(3)
  KYCIssueCode get code => $_getN(2);
  @$pb.TagNumber(3)
  set code(KYCIssueCode value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearCode() => $_clearField(3);

  /// 給賣家看的說明，1 到 500 字。
  @$pb.TagNumber(4)
  $core.String get message => $_getSZ(3);
  @$pb.TagNumber(4)
  set message($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMessage() => $_has(3);
  @$pb.TagNumber(4)
  void clearMessage() => $_clearField(4);
}

/// KYCDocument 是申請上的一張公司補充文件。文件可能帶個人姓名與簽名，下載要經有授權的 download_uri（只有申請的擁有者能下載），不是公開的
/// 圖片網址。
class KYCDocument extends $pb.GeneratedMessage {
  factory KYCDocument({
    $core.String? assetId,
    $core.String? downloadUri,
    $core.String? stagedToken,
  }) {
    final result = KYCDocument._();
    if (assetId != null) result.assetId = assetId;
    if (downloadUri != null) result.downloadUri = downloadUri;
    if (stagedToken != null) result.stagedToken = stagedToken;
    return result;
  }

  KYCDocument._();

  factory KYCDocument.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KYCDocument()..mergeFromBuffer(data, registry);
  factory KYCDocument.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KYCDocument()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'KYCDocument',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: KYCDocument.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'assetId')
    ..aOS(2, _omitFieldNames ? '' : 'downloadUri')
    ..aOS(3, _omitFieldNames ? '' : 'stagedToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KYCDocument clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KYCDocument copyWith(void Function(KYCDocument) updates) =>
      super.copyWith((message) => updates(message as KYCDocument))
          as KYCDocument;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use KYCDocument() / KYCDocument.new instead')
  static KYCDocument create() => KYCDocument._();
  static $pb.GeneratedMessage $_createMessage() => KYCDocument._();
  @$core.override
  KYCDocument createEmptyInstance() => KYCDocument._();
  @$core.pragma('dart2js:noInline')
  static KYCDocument getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<KYCDocument>(
          KYCDocument.$_createMessage);
  static KYCDocument? _defaultInstance;

  /// 這份申請目前的這張圖片；寫入時指定它表示保留這一張（公司文件清單裡的現有圖片要列出來才保留）。
  @$pb.TagNumber(1)
  $core.String get assetId => $_getSZ(0);
  @$pb.TagNumber(1)
  set assetId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAssetId() => $_has(0);
  @$pb.TagNumber(1)
  void clearAssetId() => $_clearField(1);

  /// 下載網址（含 asset_id）；需要登入，只有申請的擁有者能下載。
  @$pb.TagNumber(2)
  $core.String get downloadUri => $_getSZ(1);
  @$pb.TagNumber(2)
  set downloadUri($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDownloadUri() => $_has(1);
  @$pb.TagNumber(2)
  void clearDownloadUri() => $_clearField(2);

  /// 新上傳的圖片的 staged token；與 asset_id 擇一。
  @$pb.TagNumber(3)
  $core.String get stagedToken => $_getSZ(2);
  @$pb.TagNumber(3)
  set stagedToken($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasStagedToken() => $_has(2);
  @$pb.TagNumber(3)
  void clearStagedToken() => $_clearField(3);
}

/// KYCRejection 是最近一次退回的內容。
class KYCRejection extends $pb.GeneratedMessage {
  factory KYCRejection({
    $core.String? reason,
    $2.Timestamp? decideTime,
    $core.Iterable<KYCIssue>? issues,
  }) {
    final result = KYCRejection._();
    if (reason != null) result.reason = reason;
    if (decideTime != null) result.decideTime = decideTime;
    if (issues != null) result.issues.addAll(issues);
    return result;
  }

  KYCRejection._();

  factory KYCRejection.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KYCRejection()..mergeFromBuffer(data, registry);
  factory KYCRejection.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KYCRejection()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'KYCRejection',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: KYCRejection.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'reason')
    ..aOM<$2.Timestamp>(2, _omitFieldNames ? '' : 'decideTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..pPM<KYCIssue>(3, _omitFieldNames ? '' : 'issues',
        subBuilder: KYCIssue.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KYCRejection clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KYCRejection copyWith(void Function(KYCRejection) updates) =>
      super.copyWith((message) => updates(message as KYCRejection))
          as KYCRejection;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use KYCRejection() / KYCRejection.new instead')
  static KYCRejection create() => KYCRejection._();
  static $pb.GeneratedMessage $_createMessage() => KYCRejection._();
  @$core.override
  KYCRejection createEmptyInstance() => KYCRejection._();
  @$core.pragma('dart2js:noInline')
  static KYCRejection getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<KYCRejection>(
          KYCRejection.$_createMessage);
  static KYCRejection? _defaultInstance;

  /// 退回的總理由。
  @$pb.TagNumber(1)
  $core.String get reason => $_getSZ(0);
  @$pb.TagNumber(1)
  set reason($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasReason() => $_has(0);
  @$pb.TagNumber(1)
  void clearReason() => $_clearField(1);

  @$pb.TagNumber(2)
  $2.Timestamp get decideTime => $_getN(1);
  @$pb.TagNumber(2)
  set decideTime($2.Timestamp value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasDecideTime() => $_has(1);
  @$pb.TagNumber(2)
  void clearDecideTime() => $_clearField(2);
  @$pb.TagNumber(2)
  $2.Timestamp ensureDecideTime() => $_ensure(1);

  /// 退回時逐項指出的問題（不管賣家後來有沒有處理）；賣家還沒處理的是 KYCApplication.outstanding_issues。
  @$pb.TagNumber(3)
  $pb.PbList<KYCIssue> get issues => $_getList(2);
}

/// IndividualKYC 是個人賣家專屬的欄位；目前沒有欄位（平台不收身分證號，收款開通 ADR D22），設定它表示賣家型態是個人。
class IndividualKYC extends $pb.GeneratedMessage {
  factory IndividualKYC() => IndividualKYC._();

  IndividualKYC._();

  factory IndividualKYC.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      IndividualKYC()..mergeFromBuffer(data, registry);
  factory IndividualKYC.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      IndividualKYC()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'IndividualKYC',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: IndividualKYC.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  IndividualKYC clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  IndividualKYC copyWith(void Function(IndividualKYC) updates) =>
      super.copyWith((message) => updates(message as IndividualKYC))
          as IndividualKYC;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use IndividualKYC() / IndividualKYC.new instead')
  static IndividualKYC create() => IndividualKYC._();
  static $pb.GeneratedMessage $_createMessage() => IndividualKYC._();
  @$core.override
  IndividualKYC createEmptyInstance() => IndividualKYC._();
  @$core.pragma('dart2js:noInline')
  static IndividualKYC getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<IndividualKYC>(
          IndividualKYC.$_createMessage);
  static IndividualKYC? _defaultInstance;
}

/// BusinessKYC 是企業賣家專屬的欄位：公司資料。
class BusinessKYC extends $pb.GeneratedMessage {
  factory BusinessKYC({
    $core.String? companyName,
    $core.String? taxId,
    $6.Date? companyRegisterDate,
    $core.String? companyPhone,
    $core.Iterable<KYCDocument>? companyDocuments,
    $0.PostalAddress? companyAddress,
  }) {
    final result = BusinessKYC._();
    if (companyName != null) result.companyName = companyName;
    if (taxId != null) result.taxId = taxId;
    if (companyRegisterDate != null)
      result.companyRegisterDate = companyRegisterDate;
    if (companyPhone != null) result.companyPhone = companyPhone;
    if (companyDocuments != null)
      result.companyDocuments.addAll(companyDocuments);
    if (companyAddress != null) result.companyAddress = companyAddress;
    return result;
  }

  BusinessKYC._();

  factory BusinessKYC.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BusinessKYC()..mergeFromBuffer(data, registry);
  factory BusinessKYC.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BusinessKYC()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BusinessKYC',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: BusinessKYC.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'companyName')
    ..aOS(2, _omitFieldNames ? '' : 'taxId')
    ..aOM<$6.Date>(3, _omitFieldNames ? '' : 'companyRegisterDate',
        subBuilder: $6.Date.$_createMessage)
    ..aOS(4, _omitFieldNames ? '' : 'companyPhone')
    ..pPM<KYCDocument>(5, _omitFieldNames ? '' : 'companyDocuments',
        subBuilder: KYCDocument.$_createMessage)
    ..aOM<$0.PostalAddress>(6, _omitFieldNames ? '' : 'companyAddress',
        subBuilder: $0.PostalAddress.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BusinessKYC clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BusinessKYC copyWith(void Function(BusinessKYC) updates) =>
      super.copyWith((message) => updates(message as BusinessKYC))
          as BusinessKYC;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use BusinessKYC() / BusinessKYC.new instead')
  static BusinessKYC create() => BusinessKYC._();
  static $pb.GeneratedMessage $_createMessage() => BusinessKYC._();
  @$core.override
  BusinessKYC createEmptyInstance() => BusinessKYC._();
  @$core.pragma('dart2js:noInline')
  static BusinessKYC getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<BusinessKYC>(
          BusinessKYC.$_createMessage);
  static BusinessKYC? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get companyName => $_getSZ(0);
  @$pb.TagNumber(1)
  set companyName($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCompanyName() => $_has(0);
  @$pb.TagNumber(1)
  void clearCompanyName() => $_clearField(1);

  /// 8 碼統一編號，含檢查碼（2023 年起的規則）。
  @$pb.TagNumber(2)
  $core.String get taxId => $_getSZ(1);
  @$pb.TagNumber(2)
  set taxId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTaxId() => $_has(1);
  @$pb.TagNumber(2)
  void clearTaxId() => $_clearField(2);

  @$pb.TagNumber(3)
  $6.Date get companyRegisterDate => $_getN(2);
  @$pb.TagNumber(3)
  set companyRegisterDate($6.Date value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasCompanyRegisterDate() => $_has(2);
  @$pb.TagNumber(3)
  void clearCompanyRegisterDate() => $_clearField(3);
  @$pb.TagNumber(3)
  $6.Date ensureCompanyRegisterDate() => $_ensure(2);

  @$pb.TagNumber(4)
  $core.String get companyPhone => $_getSZ(3);
  @$pb.TagNumber(4)
  set companyPhone($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasCompanyPhone() => $_has(3);
  @$pb.TagNumber(4)
  void clearCompanyPhone() => $_clearField(4);

  /// 公司文件，最多 10 張，順序就是位置；列進 update_mask 時整個換成請求的清單。
  @$pb.TagNumber(5)
  $pb.PbList<KYCDocument> get companyDocuments => $_getList(4);

  /// 公司地址；列進 update_mask 時整個換成請求的地址，請求沒有 address 就是清掉。可以只填鄉鎮市區。
  @$pb.TagNumber(6)
  $0.PostalAddress get companyAddress => $_getN(5);
  @$pb.TagNumber(6)
  set companyAddress($0.PostalAddress value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasCompanyAddress() => $_has(5);
  @$pb.TagNumber(6)
  void clearCompanyAddress() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.PostalAddress ensureCompanyAddress() => $_ensure(5);
}

enum KYCApplication_Subject { individual, business, notSet }

/// KYCApplication 是店家的身分認證申請，每個店家同時最多一筆（以呼叫者為範圍，沒有申請 ID 的定址）。賣家型態是 subject 設定
/// 的是哪一支（個人 individual 或企業 business）；個人與企業共用的欄位（產品類型、網站）在最上層，各自專屬的
/// 欄位在那一支裡面。update_mask 的路徑可以下到那一支（business.tax_id），列 individual 或 business
/// 本身是那一支全部可寫的欄位，"*" 是所有最上層欄位加上設定的那一支。建立時 subject 必須設定其中一支；後來設定另一支並且
/// update_mask 列到它的欄位，就是切換型態，原本那一支專屬的欄位（企業的公司資料與公司文件）一併清掉。
/// 平台不收身分證號、銀行帳號、證件影像與個人姓名（收款開通 ADR D22、D37）；統編是市集登記資料。日期是日曆日。
/// 公司文件是狀態：company_documents 整個換成請求的清單，每個元素是現有的圖片（asset_id，保留）或新上傳的圖片（staged_token），
/// 同一張圖片不能放進兩個位置。
class KYCApplication extends $pb.GeneratedMessage {
  factory KYCApplication({
    $core.String? id,
    KYCStatus? status,
    $core.String? etag,
    $core.String? productType,
    $core.String? websiteUrl,
    IndividualKYC? individual,
    BusinessKYC? business,
    KYCRejection? lastRejection,
    $core.Iterable<KYCField>? missingFields,
    $core.Iterable<StoreField>? missingStoreFields,
    $core.Iterable<KYCIssue>? outstandingIssues,
    $2.Timestamp? submitTime,
    $2.Timestamp? decideTime,
    $2.Timestamp? createTime,
    $2.Timestamp? updateTime,
  }) {
    final result = KYCApplication._();
    if (id != null) result.id = id;
    if (status != null) result.status = status;
    if (etag != null) result.etag = etag;
    if (productType != null) result.productType = productType;
    if (websiteUrl != null) result.websiteUrl = websiteUrl;
    if (individual != null) result.individual = individual;
    if (business != null) result.business = business;
    if (lastRejection != null) result.lastRejection = lastRejection;
    if (missingFields != null) result.missingFields.addAll(missingFields);
    if (missingStoreFields != null)
      result.missingStoreFields.addAll(missingStoreFields);
    if (outstandingIssues != null)
      result.outstandingIssues.addAll(outstandingIssues);
    if (submitTime != null) result.submitTime = submitTime;
    if (decideTime != null) result.decideTime = decideTime;
    if (createTime != null) result.createTime = createTime;
    if (updateTime != null) result.updateTime = updateTime;
    return result;
  }

  KYCApplication._();

  factory KYCApplication.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KYCApplication()..mergeFromBuffer(data, registry);
  factory KYCApplication.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KYCApplication()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, KYCApplication_Subject>
      _KYCApplication_SubjectByTag = {
    6: KYCApplication_Subject.individual,
    7: KYCApplication_Subject.business,
    0: KYCApplication_Subject.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'KYCApplication',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: KYCApplication.$_createMessage)
    ..oo(0, [6, 7])
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aE<KYCStatus>(2, _omitFieldNames ? '' : 'status',
        enumValues: KYCStatus.values)
    ..aOS(3, _omitFieldNames ? '' : 'etag')
    ..aOS(4, _omitFieldNames ? '' : 'productType')
    ..aOS(5, _omitFieldNames ? '' : 'websiteUrl')
    ..aOM<IndividualKYC>(6, _omitFieldNames ? '' : 'individual',
        subBuilder: IndividualKYC.$_createMessage)
    ..aOM<BusinessKYC>(7, _omitFieldNames ? '' : 'business',
        subBuilder: BusinessKYC.$_createMessage)
    ..aOM<KYCRejection>(8, _omitFieldNames ? '' : 'lastRejection',
        subBuilder: KYCRejection.$_createMessage)
    ..pc<KYCField>(
        9, _omitFieldNames ? '' : 'missingFields', $pb.PbFieldType.KE,
        valueOf: KYCField.valueOf,
        enumValues: KYCField.values,
        defaultEnumValue: KYCField.KYC_FIELD_UNSPECIFIED)
    ..pc<StoreField>(
        10, _omitFieldNames ? '' : 'missingStoreFields', $pb.PbFieldType.KE,
        valueOf: StoreField.valueOf,
        enumValues: StoreField.values,
        defaultEnumValue: StoreField.STORE_FIELD_UNSPECIFIED)
    ..pPM<KYCIssue>(11, _omitFieldNames ? '' : 'outstandingIssues',
        subBuilder: KYCIssue.$_createMessage)
    ..aOM<$2.Timestamp>(12, _omitFieldNames ? '' : 'submitTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOM<$2.Timestamp>(13, _omitFieldNames ? '' : 'decideTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOM<$2.Timestamp>(14, _omitFieldNames ? '' : 'createTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOM<$2.Timestamp>(15, _omitFieldNames ? '' : 'updateTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KYCApplication clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KYCApplication copyWith(void Function(KYCApplication) updates) =>
      super.copyWith((message) => updates(message as KYCApplication))
          as KYCApplication;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use KYCApplication() / KYCApplication.new instead')
  static KYCApplication create() => KYCApplication._();
  static $pb.GeneratedMessage $_createMessage() => KYCApplication._();
  @$core.override
  KYCApplication createEmptyInstance() => KYCApplication._();
  @$core.pragma('dart2js:noInline')
  static KYCApplication getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<KYCApplication>(
          KYCApplication.$_createMessage);
  static KYCApplication? _defaultInstance;

  @$pb.TagNumber(6)
  @$pb.TagNumber(7)
  KYCApplication_Subject whichSubject() =>
      _KYCApplication_SubjectByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(6)
  @$pb.TagNumber(7)
  void clearSubject() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  KYCStatus get status => $_getN(1);
  @$pb.TagNumber(2)
  set status(KYCStatus value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasStatus() => $_has(1);
  @$pb.TagNumber(2)
  void clearStatus() => $_clearField(2);

  /// 建立時不帶；修改必填。
  @$pb.TagNumber(3)
  $core.String get etag => $_getSZ(2);
  @$pb.TagNumber(3)
  set etag($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasEtag() => $_has(2);
  @$pb.TagNumber(3)
  void clearEtag() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get productType => $_getSZ(3);
  @$pb.TagNumber(4)
  set productType($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasProductType() => $_has(3);
  @$pb.TagNumber(4)
  void clearProductType() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get websiteUrl => $_getSZ(4);
  @$pb.TagNumber(5)
  set websiteUrl($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasWebsiteUrl() => $_has(4);
  @$pb.TagNumber(5)
  void clearWebsiteUrl() => $_clearField(5);

  @$pb.TagNumber(6)
  IndividualKYC get individual => $_getN(5);
  @$pb.TagNumber(6)
  set individual(IndividualKYC value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasIndividual() => $_has(5);
  @$pb.TagNumber(6)
  void clearIndividual() => $_clearField(6);
  @$pb.TagNumber(6)
  IndividualKYC ensureIndividual() => $_ensure(5);

  @$pb.TagNumber(7)
  BusinessKYC get business => $_getN(6);
  @$pb.TagNumber(7)
  set business(BusinessKYC value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasBusiness() => $_has(6);
  @$pb.TagNumber(7)
  void clearBusiness() => $_clearField(7);
  @$pb.TagNumber(7)
  BusinessKYC ensureBusiness() => $_ensure(6);

  /// 最近一次退回，只在「最近一次審核紀錄是退回、賣家還沒重新送出（核准、取消之後也算）」時設，其餘時候不設；client 直接看有沒有
  /// 這個欄位決定要不要顯示總理由與「需重新送出」的提示，不必自己推導。賣家把每一項問題都處理完、還沒重新送出時它仍在。
  @$pb.TagNumber(8)
  KYCRejection get lastRejection => $_getN(7);
  @$pb.TagNumber(8)
  set lastRejection(KYCRejection value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasLastRejection() => $_has(7);
  @$pb.TagNumber(8)
  void clearLastRejection() => $_clearField(8);
  @$pb.TagNumber(8)
  KYCRejection ensureLastRejection() => $_ensure(7);

  /// 送出之前還缺的欄位（與 SubmitKYC 檢查的是同一份規則），依 KYCField 的數字順序；齊全時是空的。client 以它決定續填的
  /// 位置與哪些欄位標紅，不必自己重寫完整性規則。
  @$pb.TagNumber(9)
  $pb.PbList<KYCField> get missingFields => $_getList(8);

  /// 送出之前還缺的店家欄位（必填的是地址與客服電子信箱，與 SubmitKYC 檢查的是同一份規則），依 StoreField 的數字順序；齊全時是空的。
  /// 這些欄位用 UpdateMyStore 寫，不在申請上。
  @$pb.TagNumber(10)
  $pb.PbList<StoreField> get missingStoreFields => $_getList(9);

  /// 最近一次退回指出的問題裡賣家還沒處理的（已處理由伺服器判定：該欄位的值在退回之後被改過，或指到的文件已被移除或替換）；
  /// 重新送出、核准或取消之後是空的。client 以它標出要補的欄位與文件，不必自己推導退回是否仍然有效。
  @$pb.TagNumber(11)
  $pb.PbList<KYCIssue> get outstandingIssues => $_getList(10);

  @$pb.TagNumber(12)
  $2.Timestamp get submitTime => $_getN(11);
  @$pb.TagNumber(12)
  set submitTime($2.Timestamp value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasSubmitTime() => $_has(11);
  @$pb.TagNumber(12)
  void clearSubmitTime() => $_clearField(12);
  @$pb.TagNumber(12)
  $2.Timestamp ensureSubmitTime() => $_ensure(11);

  @$pb.TagNumber(13)
  $2.Timestamp get decideTime => $_getN(12);
  @$pb.TagNumber(13)
  set decideTime($2.Timestamp value) => $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasDecideTime() => $_has(12);
  @$pb.TagNumber(13)
  void clearDecideTime() => $_clearField(13);
  @$pb.TagNumber(13)
  $2.Timestamp ensureDecideTime() => $_ensure(12);

  @$pb.TagNumber(14)
  $2.Timestamp get createTime => $_getN(13);
  @$pb.TagNumber(14)
  set createTime($2.Timestamp value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasCreateTime() => $_has(13);
  @$pb.TagNumber(14)
  void clearCreateTime() => $_clearField(14);
  @$pb.TagNumber(14)
  $2.Timestamp ensureCreateTime() => $_ensure(13);

  @$pb.TagNumber(15)
  $2.Timestamp get updateTime => $_getN(14);
  @$pb.TagNumber(15)
  set updateTime($2.Timestamp value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasUpdateTime() => $_has(14);
  @$pb.TagNumber(15)
  void clearUpdateTime() => $_clearField(15);
  @$pb.TagNumber(15)
  $2.Timestamp ensureUpdateTime() => $_ensure(14);
}

class SaveKYCDraftRequest extends $pb.GeneratedMessage {
  factory SaveKYCDraftRequest({
    KYCApplication? application,
    $4.FieldMask? updateMask,
  }) {
    final result = SaveKYCDraftRequest._();
    if (application != null) result.application = application;
    if (updateMask != null) result.updateMask = updateMask;
    return result;
  }

  SaveKYCDraftRequest._();

  factory SaveKYCDraftRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SaveKYCDraftRequest()..mergeFromBuffer(data, registry);
  factory SaveKYCDraftRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SaveKYCDraftRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SaveKYCDraftRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SaveKYCDraftRequest.$_createMessage)
    ..aOM<KYCApplication>(1, _omitFieldNames ? '' : 'application',
        subBuilder: KYCApplication.$_createMessage)
    ..aOM<$4.FieldMask>(2, _omitFieldNames ? '' : 'updateMask',
        subBuilder: $4.FieldMask.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SaveKYCDraftRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SaveKYCDraftRequest copyWith(void Function(SaveKYCDraftRequest) updates) =>
      super.copyWith((message) => updates(message as SaveKYCDraftRequest))
          as SaveKYCDraftRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use SaveKYCDraftRequest() / SaveKYCDraftRequest.new instead')
  static SaveKYCDraftRequest create() => SaveKYCDraftRequest._();
  static $pb.GeneratedMessage $_createMessage() => SaveKYCDraftRequest._();
  @$core.override
  SaveKYCDraftRequest createEmptyInstance() => SaveKYCDraftRequest._();
  @$core.pragma('dart2js:noInline')
  static SaveKYCDraftRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SaveKYCDraftRequest>(
          SaveKYCDraftRequest.$_createMessage);
  static SaveKYCDraftRequest? _defaultInstance;

  /// 草稿；已經有申請時 etag 必填，建立時（不帶 etag）subject 必須設定其中一支。
  @$pb.TagNumber(1)
  KYCApplication get application => $_getN(0);
  @$pb.TagNumber(1)
  set application(KYCApplication value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasApplication() => $_has(0);
  @$pb.TagNumber(1)
  void clearApplication() => $_clearField(1);
  @$pb.TagNumber(1)
  KYCApplication ensureApplication() => $_ensure(0);

  /// 只改列出的欄位；沒帶時視為列出所有非零值的欄位。
  @$pb.TagNumber(2)
  $4.FieldMask get updateMask => $_getN(1);
  @$pb.TagNumber(2)
  set updateMask($4.FieldMask value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasUpdateMask() => $_has(1);
  @$pb.TagNumber(2)
  void clearUpdateMask() => $_clearField(2);
  @$pb.TagNumber(2)
  $4.FieldMask ensureUpdateMask() => $_ensure(1);
}

class SaveKYCDraftResponse extends $pb.GeneratedMessage {
  factory SaveKYCDraftResponse({
    KYCApplication? application,
  }) {
    final result = SaveKYCDraftResponse._();
    if (application != null) result.application = application;
    return result;
  }

  SaveKYCDraftResponse._();

  factory SaveKYCDraftResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SaveKYCDraftResponse()..mergeFromBuffer(data, registry);
  factory SaveKYCDraftResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SaveKYCDraftResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SaveKYCDraftResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SaveKYCDraftResponse.$_createMessage)
    ..aOM<KYCApplication>(1, _omitFieldNames ? '' : 'application',
        subBuilder: KYCApplication.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SaveKYCDraftResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SaveKYCDraftResponse copyWith(void Function(SaveKYCDraftResponse) updates) =>
      super.copyWith((message) => updates(message as SaveKYCDraftResponse))
          as SaveKYCDraftResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SaveKYCDraftResponse() / SaveKYCDraftResponse.new instead')
  static SaveKYCDraftResponse create() => SaveKYCDraftResponse._();
  static $pb.GeneratedMessage $_createMessage() => SaveKYCDraftResponse._();
  @$core.override
  SaveKYCDraftResponse createEmptyInstance() => SaveKYCDraftResponse._();
  @$core.pragma('dart2js:noInline')
  static SaveKYCDraftResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SaveKYCDraftResponse>(
          SaveKYCDraftResponse.$_createMessage);
  static SaveKYCDraftResponse? _defaultInstance;

  @$pb.TagNumber(1)
  KYCApplication get application => $_getN(0);
  @$pb.TagNumber(1)
  set application(KYCApplication value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasApplication() => $_has(0);
  @$pb.TagNumber(1)
  void clearApplication() => $_clearField(1);
  @$pb.TagNumber(1)
  KYCApplication ensureApplication() => $_ensure(0);
}

/// PaymentAccount 是賣家看到的收款帳戶。
class PaymentAccount extends $pb.GeneratedMessage {
  factory PaymentAccount({
    $5.PaymentAccountStatus? status,
    $core.bool? payoutsActive,
    $2.Timestamp? fetchTime,
  }) {
    final result = PaymentAccount._();
    if (status != null) result.status = status;
    if (payoutsActive != null) result.payoutsActive = payoutsActive;
    if (fetchTime != null) result.fetchTime = fetchTime;
    return result;
  }

  PaymentAccount._();

  factory PaymentAccount.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PaymentAccount()..mergeFromBuffer(data, registry);
  factory PaymentAccount.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PaymentAccount()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PaymentAccount',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: PaymentAccount.$_createMessage)
    ..aE<$5.PaymentAccountStatus>(1, _omitFieldNames ? '' : 'status',
        enumValues: $5.PaymentAccountStatus.values)
    ..aOB(2, _omitFieldNames ? '' : 'payoutsActive')
    ..aOM<$2.Timestamp>(3, _omitFieldNames ? '' : 'fetchTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PaymentAccount clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PaymentAccount copyWith(void Function(PaymentAccount) updates) =>
      super.copyWith((message) => updates(message as PaymentAccount))
          as PaymentAccount;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PaymentAccount() / PaymentAccount.new instead')
  static PaymentAccount create() => PaymentAccount._();
  static $pb.GeneratedMessage $_createMessage() => PaymentAccount._();
  @$core.override
  PaymentAccount createEmptyInstance() => PaymentAccount._();
  @$core.pragma('dart2js:noInline')
  static PaymentAccount getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PaymentAccount>(
          PaymentAccount.$_createMessage);
  static PaymentAccount? _defaultInstance;

  @$pb.TagNumber(1)
  $5.PaymentAccountStatus get status => $_getN(0);
  @$pb.TagNumber(1)
  set status($5.PaymentAccountStatus value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStatus() => $_has(0);
  @$pb.TagNumber(1)
  void clearStatus() => $_clearField(1);

  /// 撥款能力是否啟用。
  @$pb.TagNumber(2)
  $core.bool get payoutsActive => $_getBF(1);
  @$pb.TagNumber(2)
  set payoutsActive($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPayoutsActive() => $_has(1);
  @$pb.TagNumber(2)
  void clearPayoutsActive() => $_clearField(2);

  /// 最近一次向金流商讀取帳戶的時間；還沒讀過時不設。
  @$pb.TagNumber(3)
  $2.Timestamp get fetchTime => $_getN(2);
  @$pb.TagNumber(3)
  set fetchTime($2.Timestamp value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasFetchTime() => $_has(2);
  @$pb.TagNumber(3)
  void clearFetchTime() => $_clearField(3);
  @$pb.TagNumber(3)
  $2.Timestamp ensureFetchTime() => $_ensure(2);
}

class GetMyPaymentAccountRequest extends $pb.GeneratedMessage {
  factory GetMyPaymentAccountRequest() => GetMyPaymentAccountRequest._();

  GetMyPaymentAccountRequest._();

  factory GetMyPaymentAccountRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyPaymentAccountRequest()..mergeFromBuffer(data, registry);
  factory GetMyPaymentAccountRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyPaymentAccountRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyPaymentAccountRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyPaymentAccountRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyPaymentAccountRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyPaymentAccountRequest copyWith(
          void Function(GetMyPaymentAccountRequest) updates) =>
      super.copyWith(
              (message) => updates(message as GetMyPaymentAccountRequest))
          as GetMyPaymentAccountRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyPaymentAccountRequest() / GetMyPaymentAccountRequest.new instead')
  static GetMyPaymentAccountRequest create() => GetMyPaymentAccountRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      GetMyPaymentAccountRequest._();
  @$core.override
  GetMyPaymentAccountRequest createEmptyInstance() =>
      GetMyPaymentAccountRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyPaymentAccountRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyPaymentAccountRequest>(
          GetMyPaymentAccountRequest.$_createMessage);
  static GetMyPaymentAccountRequest? _defaultInstance;
}

class GetMyPaymentAccountResponse extends $pb.GeneratedMessage {
  factory GetMyPaymentAccountResponse({
    PaymentAccount? account,
  }) {
    final result = GetMyPaymentAccountResponse._();
    if (account != null) result.account = account;
    return result;
  }

  GetMyPaymentAccountResponse._();

  factory GetMyPaymentAccountResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyPaymentAccountResponse()..mergeFromBuffer(data, registry);
  factory GetMyPaymentAccountResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyPaymentAccountResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyPaymentAccountResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyPaymentAccountResponse.$_createMessage)
    ..aOM<PaymentAccount>(1, _omitFieldNames ? '' : 'account',
        subBuilder: PaymentAccount.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyPaymentAccountResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyPaymentAccountResponse copyWith(
          void Function(GetMyPaymentAccountResponse) updates) =>
      super.copyWith(
              (message) => updates(message as GetMyPaymentAccountResponse))
          as GetMyPaymentAccountResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyPaymentAccountResponse() / GetMyPaymentAccountResponse.new instead')
  static GetMyPaymentAccountResponse create() =>
      GetMyPaymentAccountResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      GetMyPaymentAccountResponse._();
  @$core.override
  GetMyPaymentAccountResponse createEmptyInstance() =>
      GetMyPaymentAccountResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyPaymentAccountResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyPaymentAccountResponse>(
          GetMyPaymentAccountResponse.$_createMessage);
  static GetMyPaymentAccountResponse? _defaultInstance;

  @$pb.TagNumber(1)
  PaymentAccount get account => $_getN(0);
  @$pb.TagNumber(1)
  set account(PaymentAccount value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasAccount() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccount() => $_clearField(1);
  @$pb.TagNumber(1)
  PaymentAccount ensureAccount() => $_ensure(0);
}

class CreatePaymentOnboardingSessionRequest extends $pb.GeneratedMessage {
  factory CreatePaymentOnboardingSessionRequest({
    OnboardingReturnDestination? destination,
    $core.Iterable<$5.EmbeddedOnboardingRuntime>? embeddedRuntimes,
  }) {
    final result = CreatePaymentOnboardingSessionRequest._();
    if (destination != null) result.destination = destination;
    if (embeddedRuntimes != null)
      result.embeddedRuntimes.addAll(embeddedRuntimes);
    return result;
  }

  CreatePaymentOnboardingSessionRequest._();

  factory CreatePaymentOnboardingSessionRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CreatePaymentOnboardingSessionRequest()..mergeFromBuffer(data, registry);
  factory CreatePaymentOnboardingSessionRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CreatePaymentOnboardingSessionRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CreatePaymentOnboardingSessionRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance:
          CreatePaymentOnboardingSessionRequest.$_createMessage)
    ..aE<OnboardingReturnDestination>(1, _omitFieldNames ? '' : 'destination',
        enumValues: OnboardingReturnDestination.values)
    ..pc<$5.EmbeddedOnboardingRuntime>(
        2, _omitFieldNames ? '' : 'embeddedRuntimes', $pb.PbFieldType.KE,
        valueOf: $5.EmbeddedOnboardingRuntime.valueOf,
        enumValues: $5.EmbeddedOnboardingRuntime.values,
        defaultEnumValue: $5
            .EmbeddedOnboardingRuntime.EMBEDDED_ONBOARDING_RUNTIME_UNSPECIFIED)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CreatePaymentOnboardingSessionRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CreatePaymentOnboardingSessionRequest copyWith(
          void Function(CreatePaymentOnboardingSessionRequest) updates) =>
      super.copyWith((message) =>
              updates(message as CreatePaymentOnboardingSessionRequest))
          as CreatePaymentOnboardingSessionRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CreatePaymentOnboardingSessionRequest() / CreatePaymentOnboardingSessionRequest.new instead')
  static CreatePaymentOnboardingSessionRequest create() =>
      CreatePaymentOnboardingSessionRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CreatePaymentOnboardingSessionRequest._();
  @$core.override
  CreatePaymentOnboardingSessionRequest createEmptyInstance() =>
      CreatePaymentOnboardingSessionRequest._();
  @$core.pragma('dart2js:noInline')
  static CreatePaymentOnboardingSessionRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
              CreatePaymentOnboardingSessionRequest>(
          CreatePaymentOnboardingSessionRequest.$_createMessage);
  static CreatePaymentOnboardingSessionRequest? _defaultInstance;

  /// 開通結束後回到的頁面；UNSPECIFIED 回 invalid_argument。連結過期或已使用時，賣家被送回同一目的地的重新取得入口，client 在那裡重新呼叫本方法。
  /// 回跳頁的網站語系取自請求的 Accept-Language；賣家 App 的回跳頁沒有語系前綴。
  @$pb.TagNumber(1)
  OnboardingReturnDestination get destination => $_getN(0);
  @$pb.TagNumber(1)
  set destination(OnboardingReturnDestination value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasDestination() => $_has(0);
  @$pb.TagNumber(1)
  void clearDestination() => $_clearField(1);

  /// 呼叫端能承載的內嵌執行環境；空表示不能內嵌（一律拿託管連結）。不認得的值與 UNSPECIFIED 忽略。
  @$pb.TagNumber(2)
  $pb.PbList<$5.EmbeddedOnboardingRuntime> get embeddedRuntimes => $_getList(1);
}

enum CreatePaymentOnboardingSessionResponse_Session { hosted, embedded, notSet }

class CreatePaymentOnboardingSessionResponse extends $pb.GeneratedMessage {
  factory CreatePaymentOnboardingSessionResponse({
    HostedOnboarding? hosted,
    EmbeddedOnboarding? embedded,
  }) {
    final result = CreatePaymentOnboardingSessionResponse._();
    if (hosted != null) result.hosted = hosted;
    if (embedded != null) result.embedded = embedded;
    return result;
  }

  CreatePaymentOnboardingSessionResponse._();

  factory CreatePaymentOnboardingSessionResponse.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CreatePaymentOnboardingSessionResponse()..mergeFromBuffer(data, registry);
  factory CreatePaymentOnboardingSessionResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CreatePaymentOnboardingSessionResponse()..mergeFromJson(json, registry);

  static const $core
      .Map<$core.int, CreatePaymentOnboardingSessionResponse_Session>
      _CreatePaymentOnboardingSessionResponse_SessionByTag = {
    1: CreatePaymentOnboardingSessionResponse_Session.hosted,
    2: CreatePaymentOnboardingSessionResponse_Session.embedded,
    0: CreatePaymentOnboardingSessionResponse_Session.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CreatePaymentOnboardingSessionResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance:
          CreatePaymentOnboardingSessionResponse.$_createMessage)
    ..oo(0, [1, 2])
    ..aOM<HostedOnboarding>(1, _omitFieldNames ? '' : 'hosted',
        subBuilder: HostedOnboarding.$_createMessage)
    ..aOM<EmbeddedOnboarding>(2, _omitFieldNames ? '' : 'embedded',
        subBuilder: EmbeddedOnboarding.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CreatePaymentOnboardingSessionResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CreatePaymentOnboardingSessionResponse copyWith(
          void Function(CreatePaymentOnboardingSessionResponse) updates) =>
      super.copyWith((message) =>
              updates(message as CreatePaymentOnboardingSessionResponse))
          as CreatePaymentOnboardingSessionResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CreatePaymentOnboardingSessionResponse() / CreatePaymentOnboardingSessionResponse.new instead')
  static CreatePaymentOnboardingSessionResponse create() =>
      CreatePaymentOnboardingSessionResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      CreatePaymentOnboardingSessionResponse._();
  @$core.override
  CreatePaymentOnboardingSessionResponse createEmptyInstance() =>
      CreatePaymentOnboardingSessionResponse._();
  @$core.pragma('dart2js:noInline')
  static CreatePaymentOnboardingSessionResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
              CreatePaymentOnboardingSessionResponse>(
          CreatePaymentOnboardingSessionResponse.$_createMessage);
  static CreatePaymentOnboardingSessionResponse? _defaultInstance;

  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  CreatePaymentOnboardingSessionResponse_Session whichSession() =>
      _CreatePaymentOnboardingSessionResponse_SessionByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  void clearSession() => $_clearField($_whichOneof(0));

  /// 金流商的一次性、短效連結，在瀏覽器開啟。
  @$pb.TagNumber(1)
  HostedOnboarding get hosted => $_getN(0);
  @$pb.TagNumber(1)
  set hosted(HostedOnboarding value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasHosted() => $_has(0);
  @$pb.TagNumber(1)
  void clearHosted() => $_clearField(1);
  @$pb.TagNumber(1)
  HostedOnboarding ensureHosted() => $_ensure(0);

  /// 內嵌在呼叫端裡的元件。
  @$pb.TagNumber(2)
  EmbeddedOnboarding get embedded => $_getN(1);
  @$pb.TagNumber(2)
  set embedded(EmbeddedOnboarding value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasEmbedded() => $_has(1);
  @$pb.TagNumber(2)
  void clearEmbedded() => $_clearField(2);
  @$pb.TagNumber(2)
  EmbeddedOnboarding ensureEmbedded() => $_ensure(1);
}

/// HostedOnboarding 是金流商託管的開通頁面。
class HostedOnboarding extends $pb.GeneratedMessage {
  factory HostedOnboarding({
    $core.String? url,
  }) {
    final result = HostedOnboarding._();
    if (url != null) result.url = url;
    return result;
  }

  HostedOnboarding._();

  factory HostedOnboarding.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      HostedOnboarding()..mergeFromBuffer(data, registry);
  factory HostedOnboarding.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      HostedOnboarding()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'HostedOnboarding',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: HostedOnboarding.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'url')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  HostedOnboarding clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  HostedOnboarding copyWith(void Function(HostedOnboarding) updates) =>
      super.copyWith((message) => updates(message as HostedOnboarding))
          as HostedOnboarding;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use HostedOnboarding() / HostedOnboarding.new instead')
  static HostedOnboarding create() => HostedOnboarding._();
  static $pb.GeneratedMessage $_createMessage() => HostedOnboarding._();
  @$core.override
  HostedOnboarding createEmptyInstance() => HostedOnboarding._();
  @$core.pragma('dart2js:noInline')
  static HostedOnboarding getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<HostedOnboarding>(
          HostedOnboarding.$_createMessage);
  static HostedOnboarding? _defaultInstance;

  /// 要在瀏覽器開啟的網址；一次性、短效，不記錄。
  @$pb.TagNumber(1)
  $core.String get url => $_getSZ(0);
  @$pb.TagNumber(1)
  set url($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUrl() => $_has(0);
  @$pb.TagNumber(1)
  void clearUrl() => $_clearField(1);
}

enum EmbeddedOnboarding_Provider { stripe, notSet }

/// EmbeddedOnboarding 是內嵌開通元件的初始化資料，依金流商分支。
class EmbeddedOnboarding extends $pb.GeneratedMessage {
  factory EmbeddedOnboarding({
    StripeEmbeddedOnboarding? stripe,
  }) {
    final result = EmbeddedOnboarding._();
    if (stripe != null) result.stripe = stripe;
    return result;
  }

  EmbeddedOnboarding._();

  factory EmbeddedOnboarding.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EmbeddedOnboarding()..mergeFromBuffer(data, registry);
  factory EmbeddedOnboarding.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EmbeddedOnboarding()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, EmbeddedOnboarding_Provider>
      _EmbeddedOnboarding_ProviderByTag = {
    1: EmbeddedOnboarding_Provider.stripe,
    0: EmbeddedOnboarding_Provider.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EmbeddedOnboarding',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: EmbeddedOnboarding.$_createMessage)
    ..oo(0, [1])
    ..aOM<StripeEmbeddedOnboarding>(1, _omitFieldNames ? '' : 'stripe',
        subBuilder: StripeEmbeddedOnboarding.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EmbeddedOnboarding clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EmbeddedOnboarding copyWith(void Function(EmbeddedOnboarding) updates) =>
      super.copyWith((message) => updates(message as EmbeddedOnboarding))
          as EmbeddedOnboarding;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EmbeddedOnboarding() / EmbeddedOnboarding.new instead')
  static EmbeddedOnboarding create() => EmbeddedOnboarding._();
  static $pb.GeneratedMessage $_createMessage() => EmbeddedOnboarding._();
  @$core.override
  EmbeddedOnboarding createEmptyInstance() => EmbeddedOnboarding._();
  @$core.pragma('dart2js:noInline')
  static EmbeddedOnboarding getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EmbeddedOnboarding>(
          EmbeddedOnboarding.$_createMessage);
  static EmbeddedOnboarding? _defaultInstance;

  @$pb.TagNumber(1)
  EmbeddedOnboarding_Provider whichProvider() =>
      _EmbeddedOnboarding_ProviderByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(1)
  void clearProvider() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  StripeEmbeddedOnboarding get stripe => $_getN(0);
  @$pb.TagNumber(1)
  set stripe(StripeEmbeddedOnboarding value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStripe() => $_has(0);
  @$pb.TagNumber(1)
  void clearStripe() => $_clearField(1);
  @$pb.TagNumber(1)
  StripeEmbeddedOnboarding ensureStripe() => $_ensure(0);
}

/// StripeEmbeddedOnboarding 是 Stripe Connect.js 內嵌元件的初始化資料。
class StripeEmbeddedOnboarding extends $pb.GeneratedMessage {
  factory StripeEmbeddedOnboarding({
    $core.String? clientSecret,
    $core.String? publishableKey,
  }) {
    final result = StripeEmbeddedOnboarding._();
    if (clientSecret != null) result.clientSecret = clientSecret;
    if (publishableKey != null) result.publishableKey = publishableKey;
    return result;
  }

  StripeEmbeddedOnboarding._();

  factory StripeEmbeddedOnboarding.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StripeEmbeddedOnboarding()..mergeFromBuffer(data, registry);
  factory StripeEmbeddedOnboarding.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StripeEmbeddedOnboarding()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StripeEmbeddedOnboarding',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: StripeEmbeddedOnboarding.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'clientSecret')
    ..aOS(2, _omitFieldNames ? '' : 'publishableKey')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StripeEmbeddedOnboarding clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StripeEmbeddedOnboarding copyWith(
          void Function(StripeEmbeddedOnboarding) updates) =>
      super.copyWith((message) => updates(message as StripeEmbeddedOnboarding))
          as StripeEmbeddedOnboarding;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use StripeEmbeddedOnboarding() / StripeEmbeddedOnboarding.new instead')
  static StripeEmbeddedOnboarding create() => StripeEmbeddedOnboarding._();
  static $pb.GeneratedMessage $_createMessage() => StripeEmbeddedOnboarding._();
  @$core.override
  StripeEmbeddedOnboarding createEmptyInstance() =>
      StripeEmbeddedOnboarding._();
  @$core.pragma('dart2js:noInline')
  static StripeEmbeddedOnboarding getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StripeEmbeddedOnboarding>(
          StripeEmbeddedOnboarding.$_createMessage);
  static StripeEmbeddedOnboarding? _defaultInstance;

  /// 初始化元件用的 client secret；只給這個賣家的瀏覽器，不記錄。
  @$pb.TagNumber(1)
  $core.String get clientSecret => $_getSZ(0);
  @$pb.TagNumber(1)
  set clientSecret($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasClientSecret() => $_has(0);
  @$pb.TagNumber(1)
  void clearClientSecret() => $_clearField(1);

  /// 初始化元件用的公開金鑰（不是 secret）。
  @$pb.TagNumber(2)
  $core.String get publishableKey => $_getSZ(1);
  @$pb.TagNumber(2)
  set publishableKey($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPublishableKey() => $_has(1);
  @$pb.TagNumber(2)
  void clearPublishableKey() => $_clearField(2);
}

class GetMyKYCRequest extends $pb.GeneratedMessage {
  factory GetMyKYCRequest() => GetMyKYCRequest._();

  GetMyKYCRequest._();

  factory GetMyKYCRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyKYCRequest()..mergeFromBuffer(data, registry);
  factory GetMyKYCRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyKYCRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyKYCRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyKYCRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyKYCRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyKYCRequest copyWith(void Function(GetMyKYCRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyKYCRequest))
          as GetMyKYCRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetMyKYCRequest() / GetMyKYCRequest.new instead')
  static GetMyKYCRequest create() => GetMyKYCRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetMyKYCRequest._();
  @$core.override
  GetMyKYCRequest createEmptyInstance() => GetMyKYCRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyKYCRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetMyKYCRequest>(
          GetMyKYCRequest.$_createMessage);
  static GetMyKYCRequest? _defaultInstance;
}

class GetMyKYCResponse extends $pb.GeneratedMessage {
  factory GetMyKYCResponse({
    KYCApplication? application,
  }) {
    final result = GetMyKYCResponse._();
    if (application != null) result.application = application;
    return result;
  }

  GetMyKYCResponse._();

  factory GetMyKYCResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyKYCResponse()..mergeFromBuffer(data, registry);
  factory GetMyKYCResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyKYCResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyKYCResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyKYCResponse.$_createMessage)
    ..aOM<KYCApplication>(1, _omitFieldNames ? '' : 'application',
        subBuilder: KYCApplication.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyKYCResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyKYCResponse copyWith(void Function(GetMyKYCResponse) updates) =>
      super.copyWith((message) => updates(message as GetMyKYCResponse))
          as GetMyKYCResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetMyKYCResponse() / GetMyKYCResponse.new instead')
  static GetMyKYCResponse create() => GetMyKYCResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetMyKYCResponse._();
  @$core.override
  GetMyKYCResponse createEmptyInstance() => GetMyKYCResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyKYCResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetMyKYCResponse>(
          GetMyKYCResponse.$_createMessage);
  static GetMyKYCResponse? _defaultInstance;

  @$pb.TagNumber(1)
  KYCApplication get application => $_getN(0);
  @$pb.TagNumber(1)
  set application(KYCApplication value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasApplication() => $_has(0);
  @$pb.TagNumber(1)
  void clearApplication() => $_clearField(1);
  @$pb.TagNumber(1)
  KYCApplication ensureApplication() => $_ensure(0);
}

class SubmitKYCRequest extends $pb.GeneratedMessage {
  factory SubmitKYCRequest({
    $core.String? etag,
    $core.Iterable<AgreementAcceptance>? acceptedAgreements,
  }) {
    final result = SubmitKYCRequest._();
    if (etag != null) result.etag = etag;
    if (acceptedAgreements != null)
      result.acceptedAgreements.addAll(acceptedAgreements);
    return result;
  }

  SubmitKYCRequest._();

  factory SubmitKYCRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubmitKYCRequest()..mergeFromBuffer(data, registry);
  factory SubmitKYCRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubmitKYCRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubmitKYCRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SubmitKYCRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'etag')
    ..pPM<AgreementAcceptance>(2, _omitFieldNames ? '' : 'acceptedAgreements',
        subBuilder: AgreementAcceptance.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitKYCRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitKYCRequest copyWith(void Function(SubmitKYCRequest) updates) =>
      super.copyWith((message) => updates(message as SubmitKYCRequest))
          as SubmitKYCRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SubmitKYCRequest() / SubmitKYCRequest.new instead')
  static SubmitKYCRequest create() => SubmitKYCRequest._();
  static $pb.GeneratedMessage $_createMessage() => SubmitKYCRequest._();
  @$core.override
  SubmitKYCRequest createEmptyInstance() => SubmitKYCRequest._();
  @$core.pragma('dart2js:noInline')
  static SubmitKYCRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SubmitKYCRequest>(
          SubmitKYCRequest.$_createMessage);
  static SubmitKYCRequest? _defaultInstance;

  /// 讀到的申請的 etag。
  @$pb.TagNumber(1)
  $core.String get etag => $_getSZ(0);
  @$pb.TagNumber(1)
  set etag($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEtag() => $_has(0);
  @$pb.TagNumber(1)
  void clearEtag() => $_clearField(1);

  /// 賣家確認已閱讀的 KYC_PRIVACY_NOTICE，剛好這一份。缺種類、多出不屬於這個操作的種類、同一種重複或
  /// UNSPECIFIED 回 invalid_argument（field violation 指向 accepted_agreements）；版本不是現行版本回
  /// failed_precondition，ErrorInfo.reason 是 AGREEMENT_OUTDATED，client 重讀 GetSellerAgreements，請賣家重新勾選。
  /// 同意與送出同一個 transaction；每次送出各記一組同意，綁定那次送出的審核紀錄（被退回後再送出，也各自留下一組）。
  @$pb.TagNumber(2)
  $pb.PbList<AgreementAcceptance> get acceptedAgreements => $_getList(1);
}

class SubmitKYCResponse extends $pb.GeneratedMessage {
  factory SubmitKYCResponse({
    KYCApplication? application,
  }) {
    final result = SubmitKYCResponse._();
    if (application != null) result.application = application;
    return result;
  }

  SubmitKYCResponse._();

  factory SubmitKYCResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubmitKYCResponse()..mergeFromBuffer(data, registry);
  factory SubmitKYCResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubmitKYCResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubmitKYCResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SubmitKYCResponse.$_createMessage)
    ..aOM<KYCApplication>(1, _omitFieldNames ? '' : 'application',
        subBuilder: KYCApplication.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitKYCResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitKYCResponse copyWith(void Function(SubmitKYCResponse) updates) =>
      super.copyWith((message) => updates(message as SubmitKYCResponse))
          as SubmitKYCResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SubmitKYCResponse() / SubmitKYCResponse.new instead')
  static SubmitKYCResponse create() => SubmitKYCResponse._();
  static $pb.GeneratedMessage $_createMessage() => SubmitKYCResponse._();
  @$core.override
  SubmitKYCResponse createEmptyInstance() => SubmitKYCResponse._();
  @$core.pragma('dart2js:noInline')
  static SubmitKYCResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SubmitKYCResponse>(
          SubmitKYCResponse.$_createMessage);
  static SubmitKYCResponse? _defaultInstance;

  @$pb.TagNumber(1)
  KYCApplication get application => $_getN(0);
  @$pb.TagNumber(1)
  set application(KYCApplication value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasApplication() => $_has(0);
  @$pb.TagNumber(1)
  void clearApplication() => $_clearField(1);
  @$pb.TagNumber(1)
  KYCApplication ensureApplication() => $_ensure(0);
}

class CancelKYCRequest extends $pb.GeneratedMessage {
  factory CancelKYCRequest({
    $core.String? etag,
    $core.String? reason,
  }) {
    final result = CancelKYCRequest._();
    if (etag != null) result.etag = etag;
    if (reason != null) result.reason = reason;
    return result;
  }

  CancelKYCRequest._();

  factory CancelKYCRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelKYCRequest()..mergeFromBuffer(data, registry);
  factory CancelKYCRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelKYCRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelKYCRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: CancelKYCRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'etag')
    ..aOS(2, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelKYCRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelKYCRequest copyWith(void Function(CancelKYCRequest) updates) =>
      super.copyWith((message) => updates(message as CancelKYCRequest))
          as CancelKYCRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CancelKYCRequest() / CancelKYCRequest.new instead')
  static CancelKYCRequest create() => CancelKYCRequest._();
  static $pb.GeneratedMessage $_createMessage() => CancelKYCRequest._();
  @$core.override
  CancelKYCRequest createEmptyInstance() => CancelKYCRequest._();
  @$core.pragma('dart2js:noInline')
  static CancelKYCRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CancelKYCRequest>(
          CancelKYCRequest.$_createMessage);
  static CancelKYCRequest? _defaultInstance;

  /// 讀到的申請的 etag。
  @$pb.TagNumber(1)
  $core.String get etag => $_getSZ(0);
  @$pb.TagNumber(1)
  set etag($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEtag() => $_has(0);
  @$pb.TagNumber(1)
  void clearEtag() => $_clearField(1);

  /// 取消的原因，可以不填。
  @$pb.TagNumber(2)
  $core.String get reason => $_getSZ(1);
  @$pb.TagNumber(2)
  set reason($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReason() => $_has(1);
  @$pb.TagNumber(2)
  void clearReason() => $_clearField(2);
}

class CancelKYCResponse extends $pb.GeneratedMessage {
  factory CancelKYCResponse({
    KYCApplication? application,
  }) {
    final result = CancelKYCResponse._();
    if (application != null) result.application = application;
    return result;
  }

  CancelKYCResponse._();

  factory CancelKYCResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelKYCResponse()..mergeFromBuffer(data, registry);
  factory CancelKYCResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelKYCResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelKYCResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: CancelKYCResponse.$_createMessage)
    ..aOM<KYCApplication>(1, _omitFieldNames ? '' : 'application',
        subBuilder: KYCApplication.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelKYCResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelKYCResponse copyWith(void Function(CancelKYCResponse) updates) =>
      super.copyWith((message) => updates(message as CancelKYCResponse))
          as CancelKYCResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CancelKYCResponse() / CancelKYCResponse.new instead')
  static CancelKYCResponse create() => CancelKYCResponse._();
  static $pb.GeneratedMessage $_createMessage() => CancelKYCResponse._();
  @$core.override
  CancelKYCResponse createEmptyInstance() => CancelKYCResponse._();
  @$core.pragma('dart2js:noInline')
  static CancelKYCResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CancelKYCResponse>(
          CancelKYCResponse.$_createMessage);
  static CancelKYCResponse? _defaultInstance;

  @$pb.TagNumber(1)
  KYCApplication get application => $_getN(0);
  @$pb.TagNumber(1)
  set application(KYCApplication value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasApplication() => $_has(0);
  @$pb.TagNumber(1)
  void clearApplication() => $_clearField(1);
  @$pb.TagNumber(1)
  KYCApplication ensureApplication() => $_ensure(0);
}

/// BusinessRegistration 是經濟部商業司的一筆登記資料。
class BusinessRegistration extends $pb.GeneratedMessage {
  factory BusinessRegistration({
    $core.String? taxId,
    $core.String? name,
    $core.String? address,
    $6.Date? setupDate,
    $core.String? organizationType,
    $0.PostalAddress? postalAddress,
  }) {
    final result = BusinessRegistration._();
    if (taxId != null) result.taxId = taxId;
    if (name != null) result.name = name;
    if (address != null) result.address = address;
    if (setupDate != null) result.setupDate = setupDate;
    if (organizationType != null) result.organizationType = organizationType;
    if (postalAddress != null) result.postalAddress = postalAddress;
    return result;
  }

  BusinessRegistration._();

  factory BusinessRegistration.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BusinessRegistration()..mergeFromBuffer(data, registry);
  factory BusinessRegistration.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BusinessRegistration()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BusinessRegistration',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: BusinessRegistration.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'taxId')
    ..aOS(2, _omitFieldNames ? '' : 'name')
    ..aOS(3, _omitFieldNames ? '' : 'address')
    ..aOM<$6.Date>(4, _omitFieldNames ? '' : 'setupDate',
        subBuilder: $6.Date.$_createMessage)
    ..aOS(5, _omitFieldNames ? '' : 'organizationType')
    ..aOM<$0.PostalAddress>(6, _omitFieldNames ? '' : 'postalAddress',
        subBuilder: $0.PostalAddress.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BusinessRegistration clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BusinessRegistration copyWith(void Function(BusinessRegistration) updates) =>
      super.copyWith((message) => updates(message as BusinessRegistration))
          as BusinessRegistration;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BusinessRegistration() / BusinessRegistration.new instead')
  static BusinessRegistration create() => BusinessRegistration._();
  static $pb.GeneratedMessage $_createMessage() => BusinessRegistration._();
  @$core.override
  BusinessRegistration createEmptyInstance() => BusinessRegistration._();
  @$core.pragma('dart2js:noInline')
  static BusinessRegistration getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BusinessRegistration>(
          BusinessRegistration.$_createMessage);
  static BusinessRegistration? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get taxId => $_getSZ(0);
  @$pb.TagNumber(1)
  set taxId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasTaxId() => $_has(0);
  @$pb.TagNumber(1)
  void clearTaxId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get name => $_getSZ(1);
  @$pb.TagNumber(2)
  set name($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasName() => $_has(1);
  @$pb.TagNumber(2)
  void clearName() => $_clearField(2);

  /// 登記的地址，原樣的文字。
  @$pb.TagNumber(3)
  $core.String get address => $_getSZ(2);
  @$pb.TagNumber(3)
  set address($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAddress() => $_has(2);
  @$pb.TagNumber(3)
  void clearAddress() => $_clearField(3);

  /// 設立日期；來源缺漏時不設。
  @$pb.TagNumber(4)
  $6.Date get setupDate => $_getN(3);
  @$pb.TagNumber(4)
  set setupDate($6.Date value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasSetupDate() => $_has(3);
  @$pb.TagNumber(4)
  void clearSetupDate() => $_clearField(4);
  @$pb.TagNumber(4)
  $6.Date ensureSetupDate() => $_ensure(3);

  /// 組織型態（股份有限公司、有限公司、獨資、合夥……）；判斷不出時是空字串。
  @$pb.TagNumber(5)
  $core.String get organizationType => $_getSZ(4);
  @$pb.TagNumber(5)
  set organizationType($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasOrganizationType() => $_has(4);
  @$pb.TagNumber(5)
  void clearOrganizationType() => $_clearField(5);

  /// 登記的地址開頭是現行的縣市與鄉鎮市區時，拆出來的鄉鎮市區代碼與其後的地址；拆不出來時不設，client 讓使用者自己選。
  @$pb.TagNumber(6)
  $0.PostalAddress get postalAddress => $_getN(5);
  @$pb.TagNumber(6)
  set postalAddress($0.PostalAddress value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasPostalAddress() => $_has(5);
  @$pb.TagNumber(6)
  void clearPostalAddress() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.PostalAddress ensurePostalAddress() => $_ensure(5);
}

class LookupBusinessRegistrationRequest extends $pb.GeneratedMessage {
  factory LookupBusinessRegistrationRequest({
    $core.String? taxId,
  }) {
    final result = LookupBusinessRegistrationRequest._();
    if (taxId != null) result.taxId = taxId;
    return result;
  }

  LookupBusinessRegistrationRequest._();

  factory LookupBusinessRegistrationRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LookupBusinessRegistrationRequest()..mergeFromBuffer(data, registry);
  factory LookupBusinessRegistrationRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LookupBusinessRegistrationRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LookupBusinessRegistrationRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: LookupBusinessRegistrationRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'taxId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LookupBusinessRegistrationRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LookupBusinessRegistrationRequest copyWith(
          void Function(LookupBusinessRegistrationRequest) updates) =>
      super.copyWith((message) =>
              updates(message as LookupBusinessRegistrationRequest))
          as LookupBusinessRegistrationRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use LookupBusinessRegistrationRequest() / LookupBusinessRegistrationRequest.new instead')
  static LookupBusinessRegistrationRequest create() =>
      LookupBusinessRegistrationRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      LookupBusinessRegistrationRequest._();
  @$core.override
  LookupBusinessRegistrationRequest createEmptyInstance() =>
      LookupBusinessRegistrationRequest._();
  @$core.pragma('dart2js:noInline')
  static LookupBusinessRegistrationRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LookupBusinessRegistrationRequest>(
          LookupBusinessRegistrationRequest.$_createMessage);
  static LookupBusinessRegistrationRequest? _defaultInstance;

  /// 8 碼統一編號。
  @$pb.TagNumber(1)
  $core.String get taxId => $_getSZ(0);
  @$pb.TagNumber(1)
  set taxId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasTaxId() => $_has(0);
  @$pb.TagNumber(1)
  void clearTaxId() => $_clearField(1);
}

class LookupBusinessRegistrationResponse extends $pb.GeneratedMessage {
  factory LookupBusinessRegistrationResponse({
    BusinessRegistration? registration,
  }) {
    final result = LookupBusinessRegistrationResponse._();
    if (registration != null) result.registration = registration;
    return result;
  }

  LookupBusinessRegistrationResponse._();

  factory LookupBusinessRegistrationResponse.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LookupBusinessRegistrationResponse()..mergeFromBuffer(data, registry);
  factory LookupBusinessRegistrationResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LookupBusinessRegistrationResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LookupBusinessRegistrationResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: LookupBusinessRegistrationResponse.$_createMessage)
    ..aOM<BusinessRegistration>(1, _omitFieldNames ? '' : 'registration',
        subBuilder: BusinessRegistration.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LookupBusinessRegistrationResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LookupBusinessRegistrationResponse copyWith(
          void Function(LookupBusinessRegistrationResponse) updates) =>
      super.copyWith((message) =>
              updates(message as LookupBusinessRegistrationResponse))
          as LookupBusinessRegistrationResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use LookupBusinessRegistrationResponse() / LookupBusinessRegistrationResponse.new instead')
  static LookupBusinessRegistrationResponse create() =>
      LookupBusinessRegistrationResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      LookupBusinessRegistrationResponse._();
  @$core.override
  LookupBusinessRegistrationResponse createEmptyInstance() =>
      LookupBusinessRegistrationResponse._();
  @$core.pragma('dart2js:noInline')
  static LookupBusinessRegistrationResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LookupBusinessRegistrationResponse>(
          LookupBusinessRegistrationResponse.$_createMessage);
  static LookupBusinessRegistrationResponse? _defaultInstance;

  /// 查無這個統編時不設。
  @$pb.TagNumber(1)
  BusinessRegistration get registration => $_getN(0);
  @$pb.TagNumber(1)
  set registration(BusinessRegistration value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasRegistration() => $_has(0);
  @$pb.TagNumber(1)
  void clearRegistration() => $_clearField(1);
  @$pb.TagNumber(1)
  BusinessRegistration ensureRegistration() => $_ensure(0);
}

/// ForumThreadLink 指向一則討論區留言所屬的討論串：店家加討論串 id（不透明的字串）。
class ForumThreadLink extends $pb.GeneratedMessage {
  factory ForumThreadLink({
    $core.String? storeId,
    $core.String? threadId,
  }) {
    final result = ForumThreadLink._();
    if (storeId != null) result.storeId = storeId;
    if (threadId != null) result.threadId = threadId;
    return result;
  }

  ForumThreadLink._();

  factory ForumThreadLink.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ForumThreadLink()..mergeFromBuffer(data, registry);
  factory ForumThreadLink.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ForumThreadLink()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ForumThreadLink',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ForumThreadLink.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'storeId')
    ..aOS(2, _omitFieldNames ? '' : 'threadId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ForumThreadLink clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ForumThreadLink copyWith(void Function(ForumThreadLink) updates) =>
      super.copyWith((message) => updates(message as ForumThreadLink))
          as ForumThreadLink;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ForumThreadLink() / ForumThreadLink.new instead')
  static ForumThreadLink create() => ForumThreadLink._();
  static $pb.GeneratedMessage $_createMessage() => ForumThreadLink._();
  @$core.override
  ForumThreadLink createEmptyInstance() => ForumThreadLink._();
  @$core.pragma('dart2js:noInline')
  static ForumThreadLink getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ForumThreadLink>(
          ForumThreadLink.$_createMessage);
  static ForumThreadLink? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get storeId => $_getSZ(0);
  @$pb.TagNumber(1)
  set storeId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStoreId() => $_has(0);
  @$pb.TagNumber(1)
  void clearStoreId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get threadId => $_getSZ(1);
  @$pb.TagNumber(2)
  set threadId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasThreadId() => $_has(1);
  @$pb.TagNumber(2)
  void clearThreadId() => $_clearField(2);
}

enum ContentRef_Link { postId, forumThread, notSet }

/// ContentRef 是內容下架措施的一個對象：種類加上該內容的 ID（不透明的字串）。建立內容下架時只讀 kind 與 id；後四組欄位是處分依據的內容快照
/// （措施建立時凍結，之後內容再改或刪除都不影響），只在回應輸出。
class ContentRef extends $pb.GeneratedMessage {
  factory ContentRef({
    ContentKind? kind,
    $core.String? id,
    ContentSnapshotState? snapshotState,
    $core.String? excerpt,
    $2.Timestamp? authoredTime,
    $core.String? postId,
    ForumThreadLink? forumThread,
    $core.bool? linkAvailable,
  }) {
    final result = ContentRef._();
    if (kind != null) result.kind = kind;
    if (id != null) result.id = id;
    if (snapshotState != null) result.snapshotState = snapshotState;
    if (excerpt != null) result.excerpt = excerpt;
    if (authoredTime != null) result.authoredTime = authoredTime;
    if (postId != null) result.postId = postId;
    if (forumThread != null) result.forumThread = forumThread;
    if (linkAvailable != null) result.linkAvailable = linkAvailable;
    return result;
  }

  ContentRef._();

  factory ContentRef.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ContentRef()..mergeFromBuffer(data, registry);
  factory ContentRef.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ContentRef()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, ContentRef_Link> _ContentRef_LinkByTag = {
    6: ContentRef_Link.postId,
    7: ContentRef_Link.forumThread,
    0: ContentRef_Link.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ContentRef',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ContentRef.$_createMessage)
    ..oo(0, [6, 7])
    ..aE<ContentKind>(1, _omitFieldNames ? '' : 'kind',
        enumValues: ContentKind.values)
    ..aOS(2, _omitFieldNames ? '' : 'id')
    ..aE<ContentSnapshotState>(3, _omitFieldNames ? '' : 'snapshotState',
        enumValues: ContentSnapshotState.values)
    ..aOS(4, _omitFieldNames ? '' : 'excerpt')
    ..aOM<$2.Timestamp>(5, _omitFieldNames ? '' : 'authoredTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOS(6, _omitFieldNames ? '' : 'postId')
    ..aOM<ForumThreadLink>(7, _omitFieldNames ? '' : 'forumThread',
        subBuilder: ForumThreadLink.$_createMessage)
    ..aOB(8, _omitFieldNames ? '' : 'linkAvailable')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ContentRef clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ContentRef copyWith(void Function(ContentRef) updates) =>
      super.copyWith((message) => updates(message as ContentRef)) as ContentRef;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ContentRef() / ContentRef.new instead')
  static ContentRef create() => ContentRef._();
  static $pb.GeneratedMessage $_createMessage() => ContentRef._();
  @$core.override
  ContentRef createEmptyInstance() => ContentRef._();
  @$core.pragma('dart2js:noInline')
  static ContentRef getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ContentRef>(ContentRef.$_createMessage);
  static ContentRef? _defaultInstance;

  @$pb.TagNumber(6)
  @$pb.TagNumber(7)
  ContentRef_Link whichLink() => _ContentRef_LinkByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(6)
  @$pb.TagNumber(7)
  void clearLink() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ContentKind get kind => $_getN(0);
  @$pb.TagNumber(1)
  set kind(ContentKind value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearKind() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get id => $_getSZ(1);
  @$pb.TagNumber(2)
  set id($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasId() => $_has(1);
  @$pb.TagNumber(2)
  void clearId() => $_clearField(2);

  /// 快照的狀態；不是 CAPTURED 時下面的欄位都不設。
  @$pb.TagNumber(3)
  ContentSnapshotState get snapshotState => $_getN(2);
  @$pb.TagNumber(3)
  set snapshotState(ContentSnapshotState value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasSnapshotState() => $_has(2);
  @$pb.TagNumber(3)
  void clearSnapshotState() => $_clearField(3);

  /// 本文摘要：前 120 個 Unicode 字元，超過時加「…」，未超過是原文。後台另見 Measure.content_bodies 的全文。
  @$pb.TagNumber(4)
  $core.String get excerpt => $_getSZ(3);
  @$pb.TagNumber(4)
  set excerpt($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasExcerpt() => $_has(3);
  @$pb.TagNumber(4)
  void clearExcerpt() => $_clearField(4);

  /// 作者發文的時間。
  @$pb.TagNumber(5)
  $2.Timestamp get authoredTime => $_getN(4);
  @$pb.TagNumber(5)
  set authoredTime($2.Timestamp value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasAuthoredTime() => $_has(4);
  @$pb.TagNumber(5)
  void clearAuthoredTime() => $_clearField(5);
  @$pb.TagNumber(5)
  $2.Timestamp ensureAuthoredTime() => $_ensure(4);

  @$pb.TagNumber(6)
  $core.String get postId => $_getSZ(5);
  @$pb.TagNumber(6)
  set postId($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasPostId() => $_has(5);
  @$pb.TagNumber(6)
  void clearPostId() => $_clearField(6);

  @$pb.TagNumber(7)
  ForumThreadLink get forumThread => $_getN(6);
  @$pb.TagNumber(7)
  set forumThread(ForumThreadLink value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasForumThread() => $_has(6);
  @$pb.TagNumber(7)
  void clearForumThread() => $_clearField(7);
  @$pb.TagNumber(7)
  ForumThreadLink ensureForumThread() => $_ensure(6);

  /// 連結目標此刻還在（貼文沒有刪除、討論串的起始留言沒有刪除）；為 false 時 client 不顯示連結。讀取時才算，快照本身不隨目標刪除而變；沒有連結目標時為 false。
  @$pb.TagNumber(8)
  $core.bool get linkAvailable => $_getBF(7);
  @$pb.TagNumber(8)
  set linkAvailable($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(8)
  $core.bool hasLinkAvailable() => $_has(7);
  @$pb.TagNumber(8)
  void clearLinkAvailable() => $_clearField(8);
}

/// RemediationUnavailability 是賣家此刻不能對措施請求解除的一個原因。與 RequestRemediation 的前置檢查是同一個規則，message 與該方法被拒絕時錯誤的
/// LocalizedMessage 是同一份文字（同一個 Go 函式）。
class RemediationUnavailability extends $pb.GeneratedMessage {
  factory RemediationUnavailability({
    RemediationUnavailableReason? reason,
    $3.LocalizedMessage? message,
  }) {
    final result = RemediationUnavailability._();
    if (reason != null) result.reason = reason;
    if (message != null) result.message = message;
    return result;
  }

  RemediationUnavailability._();

  factory RemediationUnavailability.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemediationUnavailability()..mergeFromBuffer(data, registry);
  factory RemediationUnavailability.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemediationUnavailability()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemediationUnavailability',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: RemediationUnavailability.$_createMessage)
    ..aE<RemediationUnavailableReason>(1, _omitFieldNames ? '' : 'reason',
        enumValues: RemediationUnavailableReason.values)
    ..aOM<$3.LocalizedMessage>(2, _omitFieldNames ? '' : 'message',
        subBuilder: $3.LocalizedMessage.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemediationUnavailability clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemediationUnavailability copyWith(
          void Function(RemediationUnavailability) updates) =>
      super.copyWith((message) => updates(message as RemediationUnavailability))
          as RemediationUnavailability;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemediationUnavailability() / RemediationUnavailability.new instead')
  static RemediationUnavailability create() => RemediationUnavailability._();
  static $pb.GeneratedMessage $_createMessage() =>
      RemediationUnavailability._();
  @$core.override
  RemediationUnavailability createEmptyInstance() =>
      RemediationUnavailability._();
  @$core.pragma('dart2js:noInline')
  static RemediationUnavailability getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemediationUnavailability>(
          RemediationUnavailability.$_createMessage);
  static RemediationUnavailability? _defaultInstance;

  /// 原因，給 client 依原因分支用（例如沒有解除請求入口時不顯示）。伺服器一律設，不會是 UNSPECIFIED。
  @$pb.TagNumber(1)
  RemediationUnavailableReason get reason => $_getN(0);
  @$pb.TagNumber(1)
  set reason(RemediationUnavailableReason value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasReason() => $_has(0);
  @$pb.TagNumber(1)
  void clearReason() => $_clearField(1);

  /// 給使用者看的完整一句話（locale 是實際用的語系），有主詞、不含 client 的畫面或選單名稱；client 直接顯示，不另建原因對照表，沒有 message 時才顯示通用文字。
  @$pb.TagNumber(2)
  $3.LocalizedMessage get message => $_getN(1);
  @$pb.TagNumber(2)
  set message($3.LocalizedMessage value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasMessage() => $_has(1);
  @$pb.TagNumber(2)
  void clearMessage() => $_clearField(2);
  @$pb.TagNumber(2)
  $3.LocalizedMessage ensureMessage() => $_ensure(1);
}

/// AppealUnavailability 是賣家此刻不能對措施提出申覆的一個原因。與 SubmitAppeal 的前置檢查是同一個規則，message 與該方法被拒絕時錯誤的
/// LocalizedMessage 是同一份文字（同一個 Go 函式）。
class AppealUnavailability extends $pb.GeneratedMessage {
  factory AppealUnavailability({
    AppealUnavailableReason? reason,
    $3.LocalizedMessage? message,
  }) {
    final result = AppealUnavailability._();
    if (reason != null) result.reason = reason;
    if (message != null) result.message = message;
    return result;
  }

  AppealUnavailability._();

  factory AppealUnavailability.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AppealUnavailability()..mergeFromBuffer(data, registry);
  factory AppealUnavailability.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AppealUnavailability()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AppealUnavailability',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: AppealUnavailability.$_createMessage)
    ..aE<AppealUnavailableReason>(1, _omitFieldNames ? '' : 'reason',
        enumValues: AppealUnavailableReason.values)
    ..aOM<$3.LocalizedMessage>(2, _omitFieldNames ? '' : 'message',
        subBuilder: $3.LocalizedMessage.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AppealUnavailability clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AppealUnavailability copyWith(void Function(AppealUnavailability) updates) =>
      super.copyWith((message) => updates(message as AppealUnavailability))
          as AppealUnavailability;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AppealUnavailability() / AppealUnavailability.new instead')
  static AppealUnavailability create() => AppealUnavailability._();
  static $pb.GeneratedMessage $_createMessage() => AppealUnavailability._();
  @$core.override
  AppealUnavailability createEmptyInstance() => AppealUnavailability._();
  @$core.pragma('dart2js:noInline')
  static AppealUnavailability getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AppealUnavailability>(
          AppealUnavailability.$_createMessage);
  static AppealUnavailability? _defaultInstance;

  /// 原因，給 client 依原因分支用。伺服器一律設，不會是 UNSPECIFIED。
  @$pb.TagNumber(1)
  AppealUnavailableReason get reason => $_getN(0);
  @$pb.TagNumber(1)
  set reason(AppealUnavailableReason value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasReason() => $_has(0);
  @$pb.TagNumber(1)
  void clearReason() => $_clearField(1);

  /// 給使用者看的完整一句話（locale 是實際用的語系），有主詞、不含 client 的畫面或選單名稱；client 直接顯示，不另建原因對照表，沒有 message 時才顯示通用文字。
  @$pb.TagNumber(2)
  $3.LocalizedMessage get message => $_getN(1);
  @$pb.TagNumber(2)
  set message($3.LocalizedMessage value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasMessage() => $_has(1);
  @$pb.TagNumber(2)
  void clearMessage() => $_clearField(2);
  @$pb.TagNumber(2)
  $3.LocalizedMessage ensureMessage() => $_ensure(1);
}

/// MeasureFinding 是措施依據的認定（違規）。
class MeasureFinding extends $pb.GeneratedMessage {
  factory MeasureFinding({
    $core.String? id,
    $10.PolicyCategory? category,
    ViolationSeverity? severity,
    $2.Timestamp? createTime,
  }) {
    final result = MeasureFinding._();
    if (id != null) result.id = id;
    if (category != null) result.category = category;
    if (severity != null) result.severity = severity;
    if (createTime != null) result.createTime = createTime;
    return result;
  }

  MeasureFinding._();

  factory MeasureFinding.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MeasureFinding()..mergeFromBuffer(data, registry);
  factory MeasureFinding.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MeasureFinding()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MeasureFinding',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: MeasureFinding.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aE<$10.PolicyCategory>(2, _omitFieldNames ? '' : 'category',
        enumValues: $10.PolicyCategory.values)
    ..aE<ViolationSeverity>(3, _omitFieldNames ? '' : 'severity',
        enumValues: ViolationSeverity.values)
    ..aOM<$2.Timestamp>(4, _omitFieldNames ? '' : 'createTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MeasureFinding clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MeasureFinding copyWith(void Function(MeasureFinding) updates) =>
      super.copyWith((message) => updates(message as MeasureFinding))
          as MeasureFinding;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MeasureFinding() / MeasureFinding.new instead')
  static MeasureFinding create() => MeasureFinding._();
  static $pb.GeneratedMessage $_createMessage() => MeasureFinding._();
  @$core.override
  MeasureFinding createEmptyInstance() => MeasureFinding._();
  @$core.pragma('dart2js:noInline')
  static MeasureFinding getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MeasureFinding>(
          MeasureFinding.$_createMessage);
  static MeasureFinding? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  /// 認定的類別：政策分類中平台判定與認定可用的值（不含 OTHER）。
  @$pb.TagNumber(2)
  $10.PolicyCategory get category => $_getN(1);
  @$pb.TagNumber(2)
  set category($10.PolicyCategory value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasCategory() => $_has(1);
  @$pb.TagNumber(2)
  void clearCategory() => $_clearField(2);

  @$pb.TagNumber(3)
  ViolationSeverity get severity => $_getN(2);
  @$pb.TagNumber(3)
  set severity(ViolationSeverity value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasSeverity() => $_has(2);
  @$pb.TagNumber(3)
  void clearSeverity() => $_clearField(3);

  @$pb.TagNumber(4)
  $2.Timestamp get createTime => $_getN(3);
  @$pb.TagNumber(4)
  set createTime($2.Timestamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasCreateTime() => $_has(3);
  @$pb.TagNumber(4)
  void clearCreateTime() => $_clearField(4);
  @$pb.TagNumber(4)
  $2.Timestamp ensureCreateTime() => $_ensure(3);
}

/// MeasurePeriod 是措施的期間。時間到了不改變這些時間欄位（也不改變措施的 etag），此刻是否仍生效看 Measure.state。
class MeasurePeriod extends $pb.GeneratedMessage {
  factory MeasurePeriod({
    $2.Timestamp? startTime,
    $2.Timestamp? endTime,
  }) {
    final result = MeasurePeriod._();
    if (startTime != null) result.startTime = startTime;
    if (endTime != null) result.endTime = endTime;
    return result;
  }

  MeasurePeriod._();

  factory MeasurePeriod.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MeasurePeriod()..mergeFromBuffer(data, registry);
  factory MeasurePeriod.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MeasurePeriod()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MeasurePeriod',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: MeasurePeriod.$_createMessage)
    ..aOM<$2.Timestamp>(1, _omitFieldNames ? '' : 'startTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOM<$2.Timestamp>(2, _omitFieldNames ? '' : 'endTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MeasurePeriod clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MeasurePeriod copyWith(void Function(MeasurePeriod) updates) =>
      super.copyWith((message) => updates(message as MeasurePeriod))
          as MeasurePeriod;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MeasurePeriod() / MeasurePeriod.new instead')
  static MeasurePeriod create() => MeasurePeriod._();
  static $pb.GeneratedMessage $_createMessage() => MeasurePeriod._();
  @$core.override
  MeasurePeriod createEmptyInstance() => MeasurePeriod._();
  @$core.pragma('dart2js:noInline')
  static MeasurePeriod getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MeasurePeriod>(
          MeasurePeriod.$_createMessage);
  static MeasurePeriod? _defaultInstance;

  /// 措施開始的時間：停權與立即生效的終止是建立的時間，預告終止（NOTICE）是建立後 30 日，不可變；警告不設。
  @$pb.TagNumber(1)
  $2.Timestamp get startTime => $_getN(0);
  @$pb.TagNumber(1)
  set startTime($2.Timestamp value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStartTime() => $_has(0);
  @$pb.TagNumber(1)
  void clearStartTime() => $_clearField(1);
  @$pb.TagNumber(1)
  $2.Timestamp ensureStartTime() => $_ensure(0);

  /// 預定結束的時間；沒有固定期間（由平台定期複審）時不設。管理員可以調整它。終止合作沒有預定結束時間：只在預告終止（NOTICE）的店家關閉時，
  /// 由系統寫入關店的時間（此時 end_time 可能早於 start_time，state 是 ENDED）。
  @$pb.TagNumber(2)
  $2.Timestamp get endTime => $_getN(1);
  @$pb.TagNumber(2)
  set endTime($2.Timestamp value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasEndTime() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndTime() => $_clearField(2);
  @$pb.TagNumber(2)
  $2.Timestamp ensureEndTime() => $_ensure(1);
}

/// MeasureRequest 是措施上賣家的請求（申覆或解除請求，看 kind）。全部欄位由伺服器推導：措施已不在生效中而仍待處理的解除請求，
/// state 是 CLOSED、close_cause 是 ENDED、decide_time 是措施的結束時間，與系統結案之後的值相同。
class MeasureRequest extends $pb.GeneratedMessage {
  factory MeasureRequest({
    $core.String? id,
    MeasureRequestState? state,
    $core.String? reason,
    $2.Timestamp? submitTime,
    $core.String? decisionReason,
    $2.Timestamp? decideTime,
    MeasureRequestCloseCause? closeCause,
    MeasureRequestKind? kind,
  }) {
    final result = MeasureRequest._();
    if (id != null) result.id = id;
    if (state != null) result.state = state;
    if (reason != null) result.reason = reason;
    if (submitTime != null) result.submitTime = submitTime;
    if (decisionReason != null) result.decisionReason = decisionReason;
    if (decideTime != null) result.decideTime = decideTime;
    if (closeCause != null) result.closeCause = closeCause;
    if (kind != null) result.kind = kind;
    return result;
  }

  MeasureRequest._();

  factory MeasureRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MeasureRequest()..mergeFromBuffer(data, registry);
  factory MeasureRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MeasureRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MeasureRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: MeasureRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aE<MeasureRequestState>(2, _omitFieldNames ? '' : 'state',
        enumValues: MeasureRequestState.values)
    ..aOS(3, _omitFieldNames ? '' : 'reason')
    ..aOM<$2.Timestamp>(4, _omitFieldNames ? '' : 'submitTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOS(5, _omitFieldNames ? '' : 'decisionReason')
    ..aOM<$2.Timestamp>(6, _omitFieldNames ? '' : 'decideTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aE<MeasureRequestCloseCause>(7, _omitFieldNames ? '' : 'closeCause',
        enumValues: MeasureRequestCloseCause.values)
    ..aE<MeasureRequestKind>(8, _omitFieldNames ? '' : 'kind',
        enumValues: MeasureRequestKind.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MeasureRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MeasureRequest copyWith(void Function(MeasureRequest) updates) =>
      super.copyWith((message) => updates(message as MeasureRequest))
          as MeasureRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MeasureRequest() / MeasureRequest.new instead')
  static MeasureRequest create() => MeasureRequest._();
  static $pb.GeneratedMessage $_createMessage() => MeasureRequest._();
  @$core.override
  MeasureRequest createEmptyInstance() => MeasureRequest._();
  @$core.pragma('dart2js:noInline')
  static MeasureRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MeasureRequest>(
          MeasureRequest.$_createMessage);
  static MeasureRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  MeasureRequestState get state => $_getN(1);
  @$pb.TagNumber(2)
  set state(MeasureRequestState value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasState() => $_has(1);
  @$pb.TagNumber(2)
  void clearState() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get reason => $_getSZ(2);
  @$pb.TagNumber(3)
  set reason($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasReason() => $_has(2);
  @$pb.TagNumber(3)
  void clearReason() => $_clearField(3);

  @$pb.TagNumber(4)
  $2.Timestamp get submitTime => $_getN(3);
  @$pb.TagNumber(4)
  set submitTime($2.Timestamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasSubmitTime() => $_has(3);
  @$pb.TagNumber(4)
  void clearSubmitTime() => $_clearField(4);
  @$pb.TagNumber(4)
  $2.Timestamp ensureSubmitTime() => $_ensure(3);

  /// 裁定的理由（接受與駁回都有）；待處理或結案時是空字串。
  @$pb.TagNumber(5)
  $core.String get decisionReason => $_getSZ(4);
  @$pb.TagNumber(5)
  set decisionReason($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasDecisionReason() => $_has(4);
  @$pb.TagNumber(5)
  void clearDecisionReason() => $_clearField(5);

  /// 裁定或結案的時間；待處理時不設。
  @$pb.TagNumber(6)
  $2.Timestamp get decideTime => $_getN(5);
  @$pb.TagNumber(6)
  set decideTime($2.Timestamp value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasDecideTime() => $_has(5);
  @$pb.TagNumber(6)
  void clearDecideTime() => $_clearField(6);
  @$pb.TagNumber(6)
  $2.Timestamp ensureDecideTime() => $_ensure(5);

  /// 結案的原因；只有 state 是 CLOSED 時設，其他是 UNSPECIFIED。
  @$pb.TagNumber(7)
  MeasureRequestCloseCause get closeCause => $_getN(6);
  @$pb.TagNumber(7)
  set closeCause(MeasureRequestCloseCause value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasCloseCause() => $_has(6);
  @$pb.TagNumber(7)
  void clearCloseCause() => $_clearField(7);

  @$pb.TagNumber(8)
  MeasureRequestKind get kind => $_getN(7);
  @$pb.TagNumber(8)
  set kind(MeasureRequestKind value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasKind() => $_has(7);
  @$pb.TagNumber(8)
  void clearKind() => $_clearField(8);
}

/// Measure 是賣家看到的措施。平台內部的註記不在這裡，賣家只看 statement。
class Measure extends $pb.GeneratedMessage {
  factory Measure({
    $core.String? id,
    MeasureKind? kind,
    MeasureBasis? basis,
    $core.Iterable<MeasureFinding>? findings,
    RiskGround? riskGround,
    $core.String? statement,
    MeasureState? state,
    MeasurePeriod? period,
    $2.Timestamp? createTime,
    $core.String? etag,
    $core.bool? canAppeal,
    RevokeReason? revokeReason,
    $core.bool? canRequestRemediation,
    $2.Timestamp? nextRemediationTime,
    $7.Duration? rejectionCooldown,
    $core.Iterable<MeasureRequest>? requests,
    $core.Iterable<RemediationUnavailability>? remediationUnavailabilities,
    TerminationGround? terminationGround,
    $2.Timestamp? appealDeadlineTime,
    $core.Iterable<AppealUnavailability>? appealUnavailabilities,
    $core.Iterable<ContentRef>? contents,
  }) {
    final result = Measure._();
    if (id != null) result.id = id;
    if (kind != null) result.kind = kind;
    if (basis != null) result.basis = basis;
    if (findings != null) result.findings.addAll(findings);
    if (riskGround != null) result.riskGround = riskGround;
    if (statement != null) result.statement = statement;
    if (state != null) result.state = state;
    if (period != null) result.period = period;
    if (createTime != null) result.createTime = createTime;
    if (etag != null) result.etag = etag;
    if (canAppeal != null) result.canAppeal = canAppeal;
    if (revokeReason != null) result.revokeReason = revokeReason;
    if (canRequestRemediation != null)
      result.canRequestRemediation = canRequestRemediation;
    if (nextRemediationTime != null)
      result.nextRemediationTime = nextRemediationTime;
    if (rejectionCooldown != null) result.rejectionCooldown = rejectionCooldown;
    if (requests != null) result.requests.addAll(requests);
    if (remediationUnavailabilities != null)
      result.remediationUnavailabilities.addAll(remediationUnavailabilities);
    if (terminationGround != null) result.terminationGround = terminationGround;
    if (appealDeadlineTime != null)
      result.appealDeadlineTime = appealDeadlineTime;
    if (appealUnavailabilities != null)
      result.appealUnavailabilities.addAll(appealUnavailabilities);
    if (contents != null) result.contents.addAll(contents);
    return result;
  }

  Measure._();

  factory Measure.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Measure()..mergeFromBuffer(data, registry);
  factory Measure.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Measure()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Measure',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: Measure.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aE<MeasureKind>(2, _omitFieldNames ? '' : 'kind',
        enumValues: MeasureKind.values)
    ..aE<MeasureBasis>(3, _omitFieldNames ? '' : 'basis',
        enumValues: MeasureBasis.values)
    ..pPM<MeasureFinding>(4, _omitFieldNames ? '' : 'findings',
        subBuilder: MeasureFinding.$_createMessage)
    ..aE<RiskGround>(5, _omitFieldNames ? '' : 'riskGround',
        enumValues: RiskGround.values)
    ..aOS(6, _omitFieldNames ? '' : 'statement')
    ..aE<MeasureState>(7, _omitFieldNames ? '' : 'state',
        enumValues: MeasureState.values)
    ..aOM<MeasurePeriod>(8, _omitFieldNames ? '' : 'period',
        subBuilder: MeasurePeriod.$_createMessage)
    ..aOM<$2.Timestamp>(9, _omitFieldNames ? '' : 'createTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOS(10, _omitFieldNames ? '' : 'etag')
    ..aOB(11, _omitFieldNames ? '' : 'canAppeal')
    ..aE<RevokeReason>(12, _omitFieldNames ? '' : 'revokeReason',
        enumValues: RevokeReason.values)
    ..aOB(13, _omitFieldNames ? '' : 'canRequestRemediation')
    ..aOM<$2.Timestamp>(14, _omitFieldNames ? '' : 'nextRemediationTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOM<$7.Duration>(15, _omitFieldNames ? '' : 'rejectionCooldown',
        subBuilder: $7.Duration.$_createMessage)
    ..pPM<MeasureRequest>(16, _omitFieldNames ? '' : 'requests',
        subBuilder: MeasureRequest.$_createMessage)
    ..pPM<RemediationUnavailability>(
        17, _omitFieldNames ? '' : 'remediationUnavailabilities',
        subBuilder: RemediationUnavailability.$_createMessage)
    ..aE<TerminationGround>(18, _omitFieldNames ? '' : 'terminationGround',
        enumValues: TerminationGround.values)
    ..aOM<$2.Timestamp>(19, _omitFieldNames ? '' : 'appealDeadlineTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..pPM<AppealUnavailability>(
        20, _omitFieldNames ? '' : 'appealUnavailabilities',
        subBuilder: AppealUnavailability.$_createMessage)
    ..pPM<ContentRef>(21, _omitFieldNames ? '' : 'contents',
        subBuilder: ContentRef.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Measure clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Measure copyWith(void Function(Measure) updates) =>
      super.copyWith((message) => updates(message as Measure)) as Measure;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Measure() / Measure.new instead')
  static Measure create() => Measure._();
  static $pb.GeneratedMessage $_createMessage() => Measure._();
  @$core.override
  Measure createEmptyInstance() => Measure._();
  @$core.pragma('dart2js:noInline')
  static Measure getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Measure>(Measure.$_createMessage);
  static Measure? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  MeasureKind get kind => $_getN(1);
  @$pb.TagNumber(2)
  set kind(MeasureKind value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearKind() => $_clearField(2);

  @$pb.TagNumber(3)
  MeasureBasis get basis => $_getN(2);
  @$pb.TagNumber(3)
  set basis(MeasureBasis value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasBasis() => $_has(2);
  @$pb.TagNumber(3)
  void clearBasis() => $_clearField(3);

  /// VIOLATION 依據的認定；第一筆是主要依據（建立時由規則決定：有新的認定是新的認定，否則是最嚴重、同嚴重度最新建立的引用認定），其餘依建立時間。
  /// RISK 依據沒有。
  @$pb.TagNumber(4)
  $pb.PbList<MeasureFinding> get findings => $_getList(3);

  /// RISK 依據的風險類型；VIOLATION 依據是 UNSPECIFIED。
  @$pb.TagNumber(5)
  RiskGround get riskGround => $_getN(4);
  @$pb.TagNumber(5)
  set riskGround(RiskGround value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasRiskGround() => $_has(4);
  @$pb.TagNumber(5)
  void clearRiskGround() => $_clearField(5);

  /// 平台給賣家的理由（目前那一版）。
  @$pb.TagNumber(6)
  $core.String get statement => $_getSZ(5);
  @$pb.TagNumber(6)
  set statement($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasStatement() => $_has(5);
  @$pb.TagNumber(6)
  void clearStatement() => $_clearField(6);

  @$pb.TagNumber(7)
  MeasureState get state => $_getN(6);
  @$pb.TagNumber(7)
  set state(MeasureState value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasState() => $_has(6);
  @$pb.TagNumber(7)
  void clearState() => $_clearField(7);

  /// 警告沒有期間，不設。
  @$pb.TagNumber(8)
  MeasurePeriod get period => $_getN(7);
  @$pb.TagNumber(8)
  set period(MeasurePeriod value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasPeriod() => $_has(7);
  @$pb.TagNumber(8)
  void clearPeriod() => $_clearField(8);
  @$pb.TagNumber(8)
  MeasurePeriod ensurePeriod() => $_ensure(7);

  @$pb.TagNumber(9)
  $2.Timestamp get createTime => $_getN(8);
  @$pb.TagNumber(9)
  set createTime($2.Timestamp value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasCreateTime() => $_has(8);
  @$pb.TagNumber(9)
  void clearCreateTime() => $_clearField(9);
  @$pb.TagNumber(9)
  $2.Timestamp ensureCreateTime() => $_ensure(8);

  /// 提出申覆時帶的版本；由賣家看得到的版本產生，平台寫內部註記、調整複審期限都不改變它。
  @$pb.TagNumber(10)
  $core.String get etag => $_getSZ(9);
  @$pb.TagNumber(10)
  set etag($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasEtag() => $_has(9);
  @$pb.TagNumber(10)
  void clearEtag() => $_clearField(10);

  /// 賣家此刻能不能對這筆措施提出申覆：措施未撤銷、還沒申覆過、沒有待處理的請求（措施已結束而仍待處理的解除請求不算，它的 state 已是
  /// CLOSED）、終止合作還在申覆期限內。由伺服器判斷，與 SubmitAppeal 的前置檢查是同一個規則（appeal_unavailabilities 為空），client 不用自己從
  /// state 與 requests 推導。已結束的措施也可以申覆；預定生效（SCHEDULED）的措施可以申覆。
  @$pb.TagNumber(11)
  $core.bool get canAppeal => $_getBF(10);
  @$pb.TagNumber(11)
  set canAppeal($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(11)
  $core.bool hasCanAppeal() => $_has(10);
  @$pb.TagNumber(11)
  void clearCanAppeal() => $_clearField(11);

  /// 已撤銷時的原因；FINDING_REVOKED 表示依據的認定被撤銷。沒有撤銷時是 UNSPECIFIED。
  @$pb.TagNumber(12)
  RevokeReason get revokeReason => $_getN(11);
  @$pb.TagNumber(12)
  set revokeReason(RevokeReason value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasRevokeReason() => $_has(11);
  @$pb.TagNumber(12)
  void clearRevokeReason() => $_clearField(12);

  /// 賣家此刻能不能請求解除：RISK 依據、措施生效中、沒有待處理的請求（申覆或解除請求）、不在冷卻期。由伺服器判斷，與
  /// RequestRemediation 的前置檢查是同一個規則，client 不用自己推導；不能用時的原因看 remediation_unavailabilities（可以用時
  /// 是空的）。
  @$pb.TagNumber(13)
  $core.bool get canRequestRemediation => $_getBF(12);
  @$pb.TagNumber(13)
  set canRequestRemediation($core.bool value) => $_setBool(12, value);
  @$pb.TagNumber(13)
  $core.bool hasCanRequestRemediation() => $_has(12);
  @$pb.TagNumber(13)
  void clearCanRequestRemediation() => $_clearField(13);

  /// 冷卻期的結束時間；只在 RISK 依據、措施生效中而且在冷卻期內設（此刻起不得提出解除請求，到這個時間可以再提出），其餘不設。
  @$pb.TagNumber(14)
  $2.Timestamp get nextRemediationTime => $_getN(13);
  @$pb.TagNumber(14)
  set nextRemediationTime($2.Timestamp value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasNextRemediationTime() => $_has(13);
  @$pb.TagNumber(14)
  void clearNextRemediationTime() => $_clearField(14);
  @$pb.TagNumber(14)
  $2.Timestamp ensureNextRemediationTime() => $_ensure(13);

  /// 這筆措施的下一個請求若被駁回，會開始的冷卻期長度；只在 RISK 依據、措施生效中時才可能設，不設表示不會有冷卻。給送出前的警告用（「若本次經駁回，將於這段期間內不得
  /// 再提出」），client 不用自己從駁回次數推導。冷卻規則由伺服器決定（條款第 17.4 條）。
  @$pb.TagNumber(15)
  $7.Duration get rejectionCooldown => $_getN(14);
  @$pb.TagNumber(15)
  set rejectionCooldown($7.Duration value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasRejectionCooldown() => $_has(14);
  @$pb.TagNumber(15)
  void clearRejectionCooldown() => $_clearField(15);
  @$pb.TagNumber(15)
  $7.Duration ensureRejectionCooldown() => $_ensure(14);

  /// 措施上賣家的請求（申覆與解除請求，看 MeasureRequest.kind），新到舊；沒有請求過時是空的。每一筆的 state 由伺服器推導（見
  /// MeasureRequest）；同時至多一筆 PENDING，所以「目前的請求」是第一筆不是 CLOSED 的。
  @$pb.TagNumber(16)
  $pb.PbList<MeasureRequest> get requests => $_getList(15);

  /// 不能請求解除的原因，依優先序排列（依據不是 RISK、不在生效中、待處理的請求、冷卻期）；結構性的原因在前，第一個的 reason 是 NOT_RISK 或 NOT_ACTIVE 表示這筆措施沒有解除請求入口（client 不顯示入口）；其餘的原因 client 顯示第一個的 message。
  /// can_request_remediation 是 true 時是空的，反之不為空，兩者來自同一個規則。冷卻期結束的時間另見 next_remediation_time，message 已帶好格式化的時間。
  @$pb.TagNumber(17)
  $pb.PbList<RemediationUnavailability> get remediationUnavailabilities =>
      $_getList(16);

  /// 終止合作（kind 是 TERMINATION）的事由；其他種類是 UNSPECIFIED。
  @$pb.TagNumber(18)
  TerminationGround get terminationGround => $_getN(17);
  @$pb.TagNumber(18)
  set terminationGround(TerminationGround value) => $_setField(18, value);
  @$pb.TagNumber(18)
  $core.bool hasTerminationGround() => $_has(17);
  @$pb.TagNumber(18)
  void clearTerminationGround() => $_clearField(18);

  /// 終止合作的申覆期限：生效（period.start_time）後 184 天（任何連續六個曆月的最大長度，不短於條款的「六個月」）；期限內（含預告期間）可以申覆，
  /// 之後 can_appeal 是 false、appeal_unavailabilities 含 APPEAL_WINDOW_ENDED，已在期限內提出的申覆照常裁定。其他種類不設。
  @$pb.TagNumber(19)
  $2.Timestamp get appealDeadlineTime => $_getN(18);
  @$pb.TagNumber(19)
  set appealDeadlineTime($2.Timestamp value) => $_setField(19, value);
  @$pb.TagNumber(19)
  $core.bool hasAppealDeadlineTime() => $_has(18);
  @$pb.TagNumber(19)
  void clearAppealDeadlineTime() => $_clearField(19);
  @$pb.TagNumber(19)
  $2.Timestamp ensureAppealDeadlineTime() => $_ensure(18);

  /// 不能申覆的原因，依優先序排列（已撤銷、已申覆過、申覆期限已過、有審核中的請求）；can_appeal 是 true 時是空的，反之不為空，兩者來自同一個
  /// 規則（與 SubmitAppeal 的前置檢查相同），client 顯示第一個的 message，不自己推導。
  @$pb.TagNumber(20)
  $pb.PbList<AppealUnavailability> get appealUnavailabilities => $_getList(19);

  /// 內容下架（kind 是 CONTENT_TAKEDOWN）的對象，依種類、id 排序，賣家據此知道被下架的是哪些內容、申覆什麼；其他種類沒有。建立後不能改。
  @$pb.TagNumber(21)
  $pb.PbList<ContentRef> get contents => $_getList(20);
}

class ListMyMeasuresRequest extends $pb.GeneratedMessage {
  factory ListMyMeasuresRequest({
    $core.int? pageSize,
    $core.String? pageToken,
    MeasureState? state,
  }) {
    final result = ListMyMeasuresRequest._();
    if (pageSize != null) result.pageSize = pageSize;
    if (pageToken != null) result.pageToken = pageToken;
    if (state != null) result.state = state;
    return result;
  }

  ListMyMeasuresRequest._();

  factory ListMyMeasuresRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyMeasuresRequest()..mergeFromBuffer(data, registry);
  factory ListMyMeasuresRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyMeasuresRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMyMeasuresRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListMyMeasuresRequest.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'pageSize')
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..aE<MeasureState>(3, _omitFieldNames ? '' : 'state',
        enumValues: MeasureState.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyMeasuresRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyMeasuresRequest copyWith(
          void Function(ListMyMeasuresRequest) updates) =>
      super.copyWith((message) => updates(message as ListMyMeasuresRequest))
          as ListMyMeasuresRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListMyMeasuresRequest() / ListMyMeasuresRequest.new instead')
  static ListMyMeasuresRequest create() => ListMyMeasuresRequest._();
  static $pb.GeneratedMessage $_createMessage() => ListMyMeasuresRequest._();
  @$core.override
  ListMyMeasuresRequest createEmptyInstance() => ListMyMeasuresRequest._();
  @$core.pragma('dart2js:noInline')
  static ListMyMeasuresRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMyMeasuresRequest>(
          ListMyMeasuresRequest.$_createMessage);
  static ListMyMeasuresRequest? _defaultInstance;

  /// 預設 20，上限 100。
  @$pb.TagNumber(1)
  $core.int get pageSize => $_getIZ(0);
  @$pb.TagNumber(1)
  set pageSize($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPageSize() => $_has(0);
  @$pb.TagNumber(1)
  void clearPageSize() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get pageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set pageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearPageToken() => $_clearField(2);

  /// 只列此刻是這個狀態的措施；UNSPECIFIED 不篩。
  @$pb.TagNumber(3)
  MeasureState get state => $_getN(2);
  @$pb.TagNumber(3)
  set state(MeasureState value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasState() => $_has(2);
  @$pb.TagNumber(3)
  void clearState() => $_clearField(3);
}

class ListMyMeasuresResponse extends $pb.GeneratedMessage {
  factory ListMyMeasuresResponse({
    $core.Iterable<Measure>? measures,
    $core.String? nextPageToken,
  }) {
    final result = ListMyMeasuresResponse._();
    if (measures != null) result.measures.addAll(measures);
    if (nextPageToken != null) result.nextPageToken = nextPageToken;
    return result;
  }

  ListMyMeasuresResponse._();

  factory ListMyMeasuresResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyMeasuresResponse()..mergeFromBuffer(data, registry);
  factory ListMyMeasuresResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyMeasuresResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMyMeasuresResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListMyMeasuresResponse.$_createMessage)
    ..pPM<Measure>(1, _omitFieldNames ? '' : 'measures',
        subBuilder: Measure.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'nextPageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyMeasuresResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyMeasuresResponse copyWith(
          void Function(ListMyMeasuresResponse) updates) =>
      super.copyWith((message) => updates(message as ListMyMeasuresResponse))
          as ListMyMeasuresResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListMyMeasuresResponse() / ListMyMeasuresResponse.new instead')
  static ListMyMeasuresResponse create() => ListMyMeasuresResponse._();
  static $pb.GeneratedMessage $_createMessage() => ListMyMeasuresResponse._();
  @$core.override
  ListMyMeasuresResponse createEmptyInstance() => ListMyMeasuresResponse._();
  @$core.pragma('dart2js:noInline')
  static ListMyMeasuresResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMyMeasuresResponse>(
          ListMyMeasuresResponse.$_createMessage);
  static ListMyMeasuresResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<Measure> get measures => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get nextPageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextPageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNextPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextPageToken() => $_clearField(2);
}

class GetMyMeasureRequest extends $pb.GeneratedMessage {
  factory GetMyMeasureRequest({
    $core.String? measureId,
  }) {
    final result = GetMyMeasureRequest._();
    if (measureId != null) result.measureId = measureId;
    return result;
  }

  GetMyMeasureRequest._();

  factory GetMyMeasureRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyMeasureRequest()..mergeFromBuffer(data, registry);
  factory GetMyMeasureRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyMeasureRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyMeasureRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyMeasureRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'measureId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyMeasureRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyMeasureRequest copyWith(void Function(GetMyMeasureRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyMeasureRequest))
          as GetMyMeasureRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use GetMyMeasureRequest() / GetMyMeasureRequest.new instead')
  static GetMyMeasureRequest create() => GetMyMeasureRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetMyMeasureRequest._();
  @$core.override
  GetMyMeasureRequest createEmptyInstance() => GetMyMeasureRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyMeasureRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyMeasureRequest>(
          GetMyMeasureRequest.$_createMessage);
  static GetMyMeasureRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get measureId => $_getSZ(0);
  @$pb.TagNumber(1)
  set measureId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasMeasureId() => $_has(0);
  @$pb.TagNumber(1)
  void clearMeasureId() => $_clearField(1);
}

class GetMyMeasureResponse extends $pb.GeneratedMessage {
  factory GetMyMeasureResponse({
    Measure? measure,
  }) {
    final result = GetMyMeasureResponse._();
    if (measure != null) result.measure = measure;
    return result;
  }

  GetMyMeasureResponse._();

  factory GetMyMeasureResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyMeasureResponse()..mergeFromBuffer(data, registry);
  factory GetMyMeasureResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyMeasureResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyMeasureResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyMeasureResponse.$_createMessage)
    ..aOM<Measure>(1, _omitFieldNames ? '' : 'measure',
        subBuilder: Measure.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyMeasureResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyMeasureResponse copyWith(void Function(GetMyMeasureResponse) updates) =>
      super.copyWith((message) => updates(message as GetMyMeasureResponse))
          as GetMyMeasureResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyMeasureResponse() / GetMyMeasureResponse.new instead')
  static GetMyMeasureResponse create() => GetMyMeasureResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetMyMeasureResponse._();
  @$core.override
  GetMyMeasureResponse createEmptyInstance() => GetMyMeasureResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyMeasureResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyMeasureResponse>(
          GetMyMeasureResponse.$_createMessage);
  static GetMyMeasureResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Measure get measure => $_getN(0);
  @$pb.TagNumber(1)
  set measure(Measure value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasMeasure() => $_has(0);
  @$pb.TagNumber(1)
  void clearMeasure() => $_clearField(1);
  @$pb.TagNumber(1)
  Measure ensureMeasure() => $_ensure(0);
}

class SubmitAppealRequest extends $pb.GeneratedMessage {
  factory SubmitAppealRequest({
    $core.String? measureId,
    $core.String? reason,
    $core.Iterable<$core.String>? evidenceStagedTokens,
    $core.String? etag,
  }) {
    final result = SubmitAppealRequest._();
    if (measureId != null) result.measureId = measureId;
    if (reason != null) result.reason = reason;
    if (evidenceStagedTokens != null)
      result.evidenceStagedTokens.addAll(evidenceStagedTokens);
    if (etag != null) result.etag = etag;
    return result;
  }

  SubmitAppealRequest._();

  factory SubmitAppealRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubmitAppealRequest()..mergeFromBuffer(data, registry);
  factory SubmitAppealRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubmitAppealRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubmitAppealRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SubmitAppealRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'measureId')
    ..aOS(2, _omitFieldNames ? '' : 'reason')
    ..pPS(3, _omitFieldNames ? '' : 'evidenceStagedTokens')
    ..aOS(4, _omitFieldNames ? '' : 'etag')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitAppealRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitAppealRequest copyWith(void Function(SubmitAppealRequest) updates) =>
      super.copyWith((message) => updates(message as SubmitAppealRequest))
          as SubmitAppealRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use SubmitAppealRequest() / SubmitAppealRequest.new instead')
  static SubmitAppealRequest create() => SubmitAppealRequest._();
  static $pb.GeneratedMessage $_createMessage() => SubmitAppealRequest._();
  @$core.override
  SubmitAppealRequest createEmptyInstance() => SubmitAppealRequest._();
  @$core.pragma('dart2js:noInline')
  static SubmitAppealRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SubmitAppealRequest>(
          SubmitAppealRequest.$_createMessage);
  static SubmitAppealRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get measureId => $_getSZ(0);
  @$pb.TagNumber(1)
  set measureId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasMeasureId() => $_has(0);
  @$pb.TagNumber(1)
  void clearMeasureId() => $_clearField(1);

  /// 申覆理由，最多 2000 字。
  @$pb.TagNumber(2)
  $core.String get reason => $_getSZ(1);
  @$pb.TagNumber(2)
  set reason($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReason() => $_has(1);
  @$pb.TagNumber(2)
  void clearReason() => $_clearField(2);

  /// 佐證圖片的 staged token，最多 5 張。
  @$pb.TagNumber(3)
  $pb.PbList<$core.String> get evidenceStagedTokens => $_getList(2);

  /// 讀到的措施的 etag。
  @$pb.TagNumber(4)
  $core.String get etag => $_getSZ(3);
  @$pb.TagNumber(4)
  set etag($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasEtag() => $_has(3);
  @$pb.TagNumber(4)
  void clearEtag() => $_clearField(4);
}

class SubmitAppealResponse extends $pb.GeneratedMessage {
  factory SubmitAppealResponse({
    Measure? measure,
  }) {
    final result = SubmitAppealResponse._();
    if (measure != null) result.measure = measure;
    return result;
  }

  SubmitAppealResponse._();

  factory SubmitAppealResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubmitAppealResponse()..mergeFromBuffer(data, registry);
  factory SubmitAppealResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SubmitAppealResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubmitAppealResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: SubmitAppealResponse.$_createMessage)
    ..aOM<Measure>(1, _omitFieldNames ? '' : 'measure',
        subBuilder: Measure.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitAppealResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitAppealResponse copyWith(void Function(SubmitAppealResponse) updates) =>
      super.copyWith((message) => updates(message as SubmitAppealResponse))
          as SubmitAppealResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SubmitAppealResponse() / SubmitAppealResponse.new instead')
  static SubmitAppealResponse create() => SubmitAppealResponse._();
  static $pb.GeneratedMessage $_createMessage() => SubmitAppealResponse._();
  @$core.override
  SubmitAppealResponse createEmptyInstance() => SubmitAppealResponse._();
  @$core.pragma('dart2js:noInline')
  static SubmitAppealResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SubmitAppealResponse>(
          SubmitAppealResponse.$_createMessage);
  static SubmitAppealResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Measure get measure => $_getN(0);
  @$pb.TagNumber(1)
  set measure(Measure value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasMeasure() => $_has(0);
  @$pb.TagNumber(1)
  void clearMeasure() => $_clearField(1);
  @$pb.TagNumber(1)
  Measure ensureMeasure() => $_ensure(0);
}

class RequestRemediationRequest extends $pb.GeneratedMessage {
  factory RequestRemediationRequest({
    $core.String? measureId,
    $core.String? reason,
    $core.Iterable<$core.String>? evidenceStagedTokens,
    $core.String? etag,
  }) {
    final result = RequestRemediationRequest._();
    if (measureId != null) result.measureId = measureId;
    if (reason != null) result.reason = reason;
    if (evidenceStagedTokens != null)
      result.evidenceStagedTokens.addAll(evidenceStagedTokens);
    if (etag != null) result.etag = etag;
    return result;
  }

  RequestRemediationRequest._();

  factory RequestRemediationRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RequestRemediationRequest()..mergeFromBuffer(data, registry);
  factory RequestRemediationRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RequestRemediationRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RequestRemediationRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: RequestRemediationRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'measureId')
    ..aOS(2, _omitFieldNames ? '' : 'reason')
    ..pPS(3, _omitFieldNames ? '' : 'evidenceStagedTokens')
    ..aOS(4, _omitFieldNames ? '' : 'etag')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RequestRemediationRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RequestRemediationRequest copyWith(
          void Function(RequestRemediationRequest) updates) =>
      super.copyWith((message) => updates(message as RequestRemediationRequest))
          as RequestRemediationRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RequestRemediationRequest() / RequestRemediationRequest.new instead')
  static RequestRemediationRequest create() => RequestRemediationRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      RequestRemediationRequest._();
  @$core.override
  RequestRemediationRequest createEmptyInstance() =>
      RequestRemediationRequest._();
  @$core.pragma('dart2js:noInline')
  static RequestRemediationRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RequestRemediationRequest>(
          RequestRemediationRequest.$_createMessage);
  static RequestRemediationRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get measureId => $_getSZ(0);
  @$pb.TagNumber(1)
  set measureId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasMeasureId() => $_has(0);
  @$pb.TagNumber(1)
  void clearMeasureId() => $_clearField(1);

  /// 解除請求的說明，最多 2000 字。
  @$pb.TagNumber(2)
  $core.String get reason => $_getSZ(1);
  @$pb.TagNumber(2)
  set reason($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReason() => $_has(1);
  @$pb.TagNumber(2)
  void clearReason() => $_clearField(2);

  /// 佐證圖片的 staged token，最多 5 張。
  @$pb.TagNumber(3)
  $pb.PbList<$core.String> get evidenceStagedTokens => $_getList(2);

  /// 讀到的措施的 etag。
  @$pb.TagNumber(4)
  $core.String get etag => $_getSZ(3);
  @$pb.TagNumber(4)
  set etag($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasEtag() => $_has(3);
  @$pb.TagNumber(4)
  void clearEtag() => $_clearField(4);
}

class RequestRemediationResponse extends $pb.GeneratedMessage {
  factory RequestRemediationResponse({
    Measure? measure,
  }) {
    final result = RequestRemediationResponse._();
    if (measure != null) result.measure = measure;
    return result;
  }

  RequestRemediationResponse._();

  factory RequestRemediationResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RequestRemediationResponse()..mergeFromBuffer(data, registry);
  factory RequestRemediationResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RequestRemediationResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RequestRemediationResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: RequestRemediationResponse.$_createMessage)
    ..aOM<Measure>(1, _omitFieldNames ? '' : 'measure',
        subBuilder: Measure.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RequestRemediationResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RequestRemediationResponse copyWith(
          void Function(RequestRemediationResponse) updates) =>
      super.copyWith(
              (message) => updates(message as RequestRemediationResponse))
          as RequestRemediationResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RequestRemediationResponse() / RequestRemediationResponse.new instead')
  static RequestRemediationResponse create() => RequestRemediationResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RequestRemediationResponse._();
  @$core.override
  RequestRemediationResponse createEmptyInstance() =>
      RequestRemediationResponse._();
  @$core.pragma('dart2js:noInline')
  static RequestRemediationResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RequestRemediationResponse>(
          RequestRemediationResponse.$_createMessage);
  static RequestRemediationResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Measure get measure => $_getN(0);
  @$pb.TagNumber(1)
  set measure(Measure value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasMeasure() => $_has(0);
  @$pb.TagNumber(1)
  void clearMeasure() => $_clearField(1);
  @$pb.TagNumber(1)
  Measure ensureMeasure() => $_ensure(0);
}

/// Inquiry 是賣家看到的詢問：平台對案件的賣家的一次要求，有期限、一則回覆、可撤回。只帶管理員轉述的說明，不含案件、通報原文、佐證與管理員身分。
class Inquiry extends $pb.GeneratedMessage {
  factory Inquiry({
    $core.String? id,
    InquiryKind? kind,
    $core.String? message,
    $2.Timestamp? createTime,
    InquiryState? state,
    $8.Deadline? replyDeadline,
    InquiryReply? reply,
    $2.Timestamp? withdrawTime,
    $core.bool? canReply,
    $core.int? replyAttachmentMax,
  }) {
    final result = Inquiry._();
    if (id != null) result.id = id;
    if (kind != null) result.kind = kind;
    if (message != null) result.message = message;
    if (createTime != null) result.createTime = createTime;
    if (state != null) result.state = state;
    if (replyDeadline != null) result.replyDeadline = replyDeadline;
    if (reply != null) result.reply = reply;
    if (withdrawTime != null) result.withdrawTime = withdrawTime;
    if (canReply != null) result.canReply = canReply;
    if (replyAttachmentMax != null)
      result.replyAttachmentMax = replyAttachmentMax;
    return result;
  }

  Inquiry._();

  factory Inquiry.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Inquiry()..mergeFromBuffer(data, registry);
  factory Inquiry.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Inquiry()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Inquiry',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: Inquiry.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aE<InquiryKind>(2, _omitFieldNames ? '' : 'kind',
        enumValues: InquiryKind.values)
    ..aOS(3, _omitFieldNames ? '' : 'message')
    ..aOM<$2.Timestamp>(4, _omitFieldNames ? '' : 'createTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aE<InquiryState>(5, _omitFieldNames ? '' : 'state',
        enumValues: InquiryState.values)
    ..aOM<$8.Deadline>(6, _omitFieldNames ? '' : 'replyDeadline',
        subBuilder: $8.Deadline.$_createMessage)
    ..aOM<InquiryReply>(7, _omitFieldNames ? '' : 'reply',
        subBuilder: InquiryReply.$_createMessage)
    ..aOM<$2.Timestamp>(8, _omitFieldNames ? '' : 'withdrawTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aOB(9, _omitFieldNames ? '' : 'canReply')
    ..aI(10, _omitFieldNames ? '' : 'replyAttachmentMax')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Inquiry clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Inquiry copyWith(void Function(Inquiry) updates) =>
      super.copyWith((message) => updates(message as Inquiry)) as Inquiry;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Inquiry() / Inquiry.new instead')
  static Inquiry create() => Inquiry._();
  static $pb.GeneratedMessage $_createMessage() => Inquiry._();
  @$core.override
  Inquiry createEmptyInstance() => Inquiry._();
  @$core.pragma('dart2js:noInline')
  static Inquiry getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Inquiry>(Inquiry.$_createMessage);
  static Inquiry? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  InquiryKind get kind => $_getN(1);
  @$pb.TagNumber(2)
  set kind(InquiryKind value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearKind() => $_clearField(2);

  /// 平台給賣家的說明。
  @$pb.TagNumber(3)
  $core.String get message => $_getSZ(2);
  @$pb.TagNumber(3)
  set message($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasMessage() => $_has(2);
  @$pb.TagNumber(3)
  void clearMessage() => $_clearField(3);

  @$pb.TagNumber(4)
  $2.Timestamp get createTime => $_getN(3);
  @$pb.TagNumber(4)
  set createTime($2.Timestamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasCreateTime() => $_has(3);
  @$pb.TagNumber(4)
  void clearCreateTime() => $_clearField(4);
  @$pb.TagNumber(4)
  $2.Timestamp ensureCreateTime() => $_ensure(3);

  @$pb.TagNumber(5)
  InquiryState get state => $_getN(4);
  @$pb.TagNumber(5)
  set state(InquiryState value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasState() => $_has(4);
  @$pb.TagNumber(5)
  void clearState() => $_clearField(5);

  /// 回覆期限，只在 OPEN 時設（義務還在時才輸出）：開始時間是 create_time，期限是建立時存下的。逾期後仍可回覆。
  @$pb.TagNumber(6)
  $8.Deadline get replyDeadline => $_getN(5);
  @$pb.TagNumber(6)
  set replyDeadline($8.Deadline value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasReplyDeadline() => $_has(5);
  @$pb.TagNumber(6)
  void clearReplyDeadline() => $_clearField(6);
  @$pb.TagNumber(6)
  $8.Deadline ensureReplyDeadline() => $_ensure(5);

  /// 只在 REPLIED 時設。
  @$pb.TagNumber(7)
  InquiryReply get reply => $_getN(6);
  @$pb.TagNumber(7)
  set reply(InquiryReply value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasReply() => $_has(6);
  @$pb.TagNumber(7)
  void clearReply() => $_clearField(7);
  @$pb.TagNumber(7)
  InquiryReply ensureReply() => $_ensure(6);

  /// 只在 WITHDRAWN 時設。
  @$pb.TagNumber(8)
  $2.Timestamp get withdrawTime => $_getN(7);
  @$pb.TagNumber(8)
  set withdrawTime($2.Timestamp value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasWithdrawTime() => $_has(7);
  @$pb.TagNumber(8)
  void clearWithdrawTime() => $_clearField(8);
  @$pb.TagNumber(8)
  $2.Timestamp ensureWithdrawTime() => $_ensure(7);

  /// 賣家此刻能不能回覆（state 是 OPEN）；由伺服器判斷，與 ReplyToInquiry 的前置檢查是同一個規則，client 不自己從 state 推導。
  @$pb.TagNumber(9)
  $core.bool get canReply => $_getBF(8);
  @$pb.TagNumber(9)
  set canReply($core.bool value) => $_setBool(8, value);
  @$pb.TagNumber(9)
  $core.bool hasCanReply() => $_has(8);
  @$pb.TagNumber(9)
  void clearCanReply() => $_clearField(9);

  /// 回覆時最多可以帶的附件數（伺服器的上限，ReplyToInquiry 的 evidence_staged_tokens 超過就回 invalid_argument）；client 以它在上傳之前擋下超過的檔。
  @$pb.TagNumber(10)
  $core.int get replyAttachmentMax => $_getIZ(9);
  @$pb.TagNumber(10)
  set replyAttachmentMax($core.int value) => $_setSignedInt32(9, value);
  @$pb.TagNumber(10)
  $core.bool hasReplyAttachmentMax() => $_has(9);
  @$pb.TagNumber(10)
  void clearReplyAttachmentMax() => $_clearField(10);
}

/// InquiryReply 是詢問的回覆：賣家在賣家中心回覆的，或管理員記下系統外收到的（電話、電子信箱等）。
class InquiryReply extends $pb.GeneratedMessage {
  factory InquiryReply({
    $core.String? body,
    InquiryReplyChannel? channel,
    $2.Timestamp? receiveTime,
    $core.int? attachmentCount,
  }) {
    final result = InquiryReply._();
    if (body != null) result.body = body;
    if (channel != null) result.channel = channel;
    if (receiveTime != null) result.receiveTime = receiveTime;
    if (attachmentCount != null) result.attachmentCount = attachmentCount;
    return result;
  }

  InquiryReply._();

  factory InquiryReply.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      InquiryReply()..mergeFromBuffer(data, registry);
  factory InquiryReply.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      InquiryReply()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'InquiryReply',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: InquiryReply.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'body')
    ..aE<InquiryReplyChannel>(2, _omitFieldNames ? '' : 'channel',
        enumValues: InquiryReplyChannel.values)
    ..aOM<$2.Timestamp>(3, _omitFieldNames ? '' : 'receiveTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..aI(4, _omitFieldNames ? '' : 'attachmentCount')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  InquiryReply clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  InquiryReply copyWith(void Function(InquiryReply) updates) =>
      super.copyWith((message) => updates(message as InquiryReply))
          as InquiryReply;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use InquiryReply() / InquiryReply.new instead')
  static InquiryReply create() => InquiryReply._();
  static $pb.GeneratedMessage $_createMessage() => InquiryReply._();
  @$core.override
  InquiryReply createEmptyInstance() => InquiryReply._();
  @$core.pragma('dart2js:noInline')
  static InquiryReply getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<InquiryReply>(
          InquiryReply.$_createMessage);
  static InquiryReply? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get body => $_getSZ(0);
  @$pb.TagNumber(1)
  set body($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasBody() => $_has(0);
  @$pb.TagNumber(1)
  void clearBody() => $_clearField(1);

  @$pb.TagNumber(2)
  InquiryReplyChannel get channel => $_getN(1);
  @$pb.TagNumber(2)
  set channel(InquiryReplyChannel value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasChannel() => $_has(1);
  @$pb.TagNumber(2)
  void clearChannel() => $_clearField(2);

  /// 收到的時間；賣家在賣家中心回覆時是送出的時間。
  @$pb.TagNumber(3)
  $2.Timestamp get receiveTime => $_getN(2);
  @$pb.TagNumber(3)
  set receiveTime($2.Timestamp value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasReceiveTime() => $_has(2);
  @$pb.TagNumber(3)
  void clearReceiveTime() => $_clearField(3);
  @$pb.TagNumber(3)
  $2.Timestamp ensureReceiveTime() => $_ensure(2);

  /// 附件數量；附件是機敏檔，賣家不讀回。
  @$pb.TagNumber(4)
  $core.int get attachmentCount => $_getIZ(3);
  @$pb.TagNumber(4)
  set attachmentCount($core.int value) => $_setSignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAttachmentCount() => $_has(3);
  @$pb.TagNumber(4)
  void clearAttachmentCount() => $_clearField(4);
}

class ListMyInquiriesRequest extends $pb.GeneratedMessage {
  factory ListMyInquiriesRequest({
    $core.int? pageSize,
    $core.String? pageToken,
    InquiryState? state,
  }) {
    final result = ListMyInquiriesRequest._();
    if (pageSize != null) result.pageSize = pageSize;
    if (pageToken != null) result.pageToken = pageToken;
    if (state != null) result.state = state;
    return result;
  }

  ListMyInquiriesRequest._();

  factory ListMyInquiriesRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyInquiriesRequest()..mergeFromBuffer(data, registry);
  factory ListMyInquiriesRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyInquiriesRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMyInquiriesRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListMyInquiriesRequest.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'pageSize')
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..aE<InquiryState>(3, _omitFieldNames ? '' : 'state',
        enumValues: InquiryState.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyInquiriesRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyInquiriesRequest copyWith(
          void Function(ListMyInquiriesRequest) updates) =>
      super.copyWith((message) => updates(message as ListMyInquiriesRequest))
          as ListMyInquiriesRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListMyInquiriesRequest() / ListMyInquiriesRequest.new instead')
  static ListMyInquiriesRequest create() => ListMyInquiriesRequest._();
  static $pb.GeneratedMessage $_createMessage() => ListMyInquiriesRequest._();
  @$core.override
  ListMyInquiriesRequest createEmptyInstance() => ListMyInquiriesRequest._();
  @$core.pragma('dart2js:noInline')
  static ListMyInquiriesRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMyInquiriesRequest>(
          ListMyInquiriesRequest.$_createMessage);
  static ListMyInquiriesRequest? _defaultInstance;

  /// 預設 50，上限 100。
  @$pb.TagNumber(1)
  $core.int get pageSize => $_getIZ(0);
  @$pb.TagNumber(1)
  set pageSize($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPageSize() => $_has(0);
  @$pb.TagNumber(1)
  void clearPageSize() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get pageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set pageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearPageToken() => $_clearField(2);

  /// 只列此刻是這個狀態的詢問；UNSPECIFIED 不篩。
  @$pb.TagNumber(3)
  InquiryState get state => $_getN(2);
  @$pb.TagNumber(3)
  set state(InquiryState value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasState() => $_has(2);
  @$pb.TagNumber(3)
  void clearState() => $_clearField(3);
}

class ListMyInquiriesResponse extends $pb.GeneratedMessage {
  factory ListMyInquiriesResponse({
    $core.Iterable<Inquiry>? inquiries,
    $core.String? nextPageToken,
    $core.int? pendingReplyCount,
  }) {
    final result = ListMyInquiriesResponse._();
    if (inquiries != null) result.inquiries.addAll(inquiries);
    if (nextPageToken != null) result.nextPageToken = nextPageToken;
    if (pendingReplyCount != null) result.pendingReplyCount = pendingReplyCount;
    return result;
  }

  ListMyInquiriesResponse._();

  factory ListMyInquiriesResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyInquiriesResponse()..mergeFromBuffer(data, registry);
  factory ListMyInquiriesResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListMyInquiriesResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListMyInquiriesResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListMyInquiriesResponse.$_createMessage)
    ..pPM<Inquiry>(1, _omitFieldNames ? '' : 'inquiries',
        subBuilder: Inquiry.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'nextPageToken')
    ..aI(3, _omitFieldNames ? '' : 'pendingReplyCount')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyInquiriesResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListMyInquiriesResponse copyWith(
          void Function(ListMyInquiriesResponse) updates) =>
      super.copyWith((message) => updates(message as ListMyInquiriesResponse))
          as ListMyInquiriesResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListMyInquiriesResponse() / ListMyInquiriesResponse.new instead')
  static ListMyInquiriesResponse create() => ListMyInquiriesResponse._();
  static $pb.GeneratedMessage $_createMessage() => ListMyInquiriesResponse._();
  @$core.override
  ListMyInquiriesResponse createEmptyInstance() => ListMyInquiriesResponse._();
  @$core.pragma('dart2js:noInline')
  static ListMyInquiriesResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListMyInquiriesResponse>(
          ListMyInquiriesResponse.$_createMessage);
  static ListMyInquiriesResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<Inquiry> get inquiries => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get nextPageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextPageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNextPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextPageToken() => $_clearField(2);

  /// 帳號全部店家上待回覆（OPEN，逾期仍算）的詢問數，不受篩選與分頁影響。
  @$pb.TagNumber(3)
  $core.int get pendingReplyCount => $_getIZ(2);
  @$pb.TagNumber(3)
  set pendingReplyCount($core.int value) => $_setSignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPendingReplyCount() => $_has(2);
  @$pb.TagNumber(3)
  void clearPendingReplyCount() => $_clearField(3);
}

class GetMyInquiryRequest extends $pb.GeneratedMessage {
  factory GetMyInquiryRequest({
    $core.String? inquiryId,
  }) {
    final result = GetMyInquiryRequest._();
    if (inquiryId != null) result.inquiryId = inquiryId;
    return result;
  }

  GetMyInquiryRequest._();

  factory GetMyInquiryRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyInquiryRequest()..mergeFromBuffer(data, registry);
  factory GetMyInquiryRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyInquiryRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyInquiryRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyInquiryRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'inquiryId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyInquiryRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyInquiryRequest copyWith(void Function(GetMyInquiryRequest) updates) =>
      super.copyWith((message) => updates(message as GetMyInquiryRequest))
          as GetMyInquiryRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use GetMyInquiryRequest() / GetMyInquiryRequest.new instead')
  static GetMyInquiryRequest create() => GetMyInquiryRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetMyInquiryRequest._();
  @$core.override
  GetMyInquiryRequest createEmptyInstance() => GetMyInquiryRequest._();
  @$core.pragma('dart2js:noInline')
  static GetMyInquiryRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyInquiryRequest>(
          GetMyInquiryRequest.$_createMessage);
  static GetMyInquiryRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get inquiryId => $_getSZ(0);
  @$pb.TagNumber(1)
  set inquiryId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasInquiryId() => $_has(0);
  @$pb.TagNumber(1)
  void clearInquiryId() => $_clearField(1);
}

class GetMyInquiryResponse extends $pb.GeneratedMessage {
  factory GetMyInquiryResponse({
    Inquiry? inquiry,
  }) {
    final result = GetMyInquiryResponse._();
    if (inquiry != null) result.inquiry = inquiry;
    return result;
  }

  GetMyInquiryResponse._();

  factory GetMyInquiryResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyInquiryResponse()..mergeFromBuffer(data, registry);
  factory GetMyInquiryResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMyInquiryResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMyInquiryResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetMyInquiryResponse.$_createMessage)
    ..aOM<Inquiry>(1, _omitFieldNames ? '' : 'inquiry',
        subBuilder: Inquiry.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyInquiryResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMyInquiryResponse copyWith(void Function(GetMyInquiryResponse) updates) =>
      super.copyWith((message) => updates(message as GetMyInquiryResponse))
          as GetMyInquiryResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetMyInquiryResponse() / GetMyInquiryResponse.new instead')
  static GetMyInquiryResponse create() => GetMyInquiryResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetMyInquiryResponse._();
  @$core.override
  GetMyInquiryResponse createEmptyInstance() => GetMyInquiryResponse._();
  @$core.pragma('dart2js:noInline')
  static GetMyInquiryResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetMyInquiryResponse>(
          GetMyInquiryResponse.$_createMessage);
  static GetMyInquiryResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Inquiry get inquiry => $_getN(0);
  @$pb.TagNumber(1)
  set inquiry(Inquiry value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasInquiry() => $_has(0);
  @$pb.TagNumber(1)
  void clearInquiry() => $_clearField(1);
  @$pb.TagNumber(1)
  Inquiry ensureInquiry() => $_ensure(0);
}

class ReplyToInquiryRequest extends $pb.GeneratedMessage {
  factory ReplyToInquiryRequest({
    $core.String? inquiryId,
    $core.String? body,
    $core.Iterable<$core.String>? evidenceStagedTokens,
  }) {
    final result = ReplyToInquiryRequest._();
    if (inquiryId != null) result.inquiryId = inquiryId;
    if (body != null) result.body = body;
    if (evidenceStagedTokens != null)
      result.evidenceStagedTokens.addAll(evidenceStagedTokens);
    return result;
  }

  ReplyToInquiryRequest._();

  factory ReplyToInquiryRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReplyToInquiryRequest()..mergeFromBuffer(data, registry);
  factory ReplyToInquiryRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReplyToInquiryRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReplyToInquiryRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ReplyToInquiryRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'inquiryId')
    ..aOS(2, _omitFieldNames ? '' : 'body')
    ..pPS(3, _omitFieldNames ? '' : 'evidenceStagedTokens')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReplyToInquiryRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReplyToInquiryRequest copyWith(
          void Function(ReplyToInquiryRequest) updates) =>
      super.copyWith((message) => updates(message as ReplyToInquiryRequest))
          as ReplyToInquiryRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ReplyToInquiryRequest() / ReplyToInquiryRequest.new instead')
  static ReplyToInquiryRequest create() => ReplyToInquiryRequest._();
  static $pb.GeneratedMessage $_createMessage() => ReplyToInquiryRequest._();
  @$core.override
  ReplyToInquiryRequest createEmptyInstance() => ReplyToInquiryRequest._();
  @$core.pragma('dart2js:noInline')
  static ReplyToInquiryRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReplyToInquiryRequest>(
          ReplyToInquiryRequest.$_createMessage);
  static ReplyToInquiryRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get inquiryId => $_getSZ(0);
  @$pb.TagNumber(1)
  set inquiryId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasInquiryId() => $_has(0);
  @$pb.TagNumber(1)
  void clearInquiryId() => $_clearField(1);

  /// 回覆內容，1 到 4000 字。
  @$pb.TagNumber(2)
  $core.String get body => $_getSZ(1);
  @$pb.TagNumber(2)
  set body($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasBody() => $_has(1);
  @$pb.TagNumber(2)
  void clearBody() => $_clearField(2);

  /// 附件的 staged token（機敏上傳），最多 5 份。
  @$pb.TagNumber(3)
  $pb.PbList<$core.String> get evidenceStagedTokens => $_getList(2);
}

class ReplyToInquiryResponse extends $pb.GeneratedMessage {
  factory ReplyToInquiryResponse({
    Inquiry? inquiry,
  }) {
    final result = ReplyToInquiryResponse._();
    if (inquiry != null) result.inquiry = inquiry;
    return result;
  }

  ReplyToInquiryResponse._();

  factory ReplyToInquiryResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReplyToInquiryResponse()..mergeFromBuffer(data, registry);
  factory ReplyToInquiryResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReplyToInquiryResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReplyToInquiryResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ReplyToInquiryResponse.$_createMessage)
    ..aOM<Inquiry>(1, _omitFieldNames ? '' : 'inquiry',
        subBuilder: Inquiry.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReplyToInquiryResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReplyToInquiryResponse copyWith(
          void Function(ReplyToInquiryResponse) updates) =>
      super.copyWith((message) => updates(message as ReplyToInquiryResponse))
          as ReplyToInquiryResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ReplyToInquiryResponse() / ReplyToInquiryResponse.new instead')
  static ReplyToInquiryResponse create() => ReplyToInquiryResponse._();
  static $pb.GeneratedMessage $_createMessage() => ReplyToInquiryResponse._();
  @$core.override
  ReplyToInquiryResponse createEmptyInstance() => ReplyToInquiryResponse._();
  @$core.pragma('dart2js:noInline')
  static ReplyToInquiryResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReplyToInquiryResponse>(
          ReplyToInquiryResponse.$_createMessage);
  static ReplyToInquiryResponse? _defaultInstance;

  @$pb.TagNumber(1)
  Inquiry get inquiry => $_getN(0);
  @$pb.TagNumber(1)
  set inquiry(Inquiry value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasInquiry() => $_has(0);
  @$pb.TagNumber(1)
  void clearInquiry() => $_clearField(1);
  @$pb.TagNumber(1)
  Inquiry ensureInquiry() => $_ensure(0);
}

/// PublicStore 是店面頁上的店家資料。逐欄列出前台需要的欄位：沒有聯絡電話、詳細地址與任何版本欄位。
class PublicStore extends $pb.GeneratedMessage {
  factory PublicStore({
    $core.String? id,
    $core.String? storeCode,
    $core.String? storeName,
    $core.String? description,
    $core.String? townCode,
    $core.String? prize,
    $core.String? websiteUrl,
    $1.Image? logo,
    $1.Image? coverImage,
    $2.Timestamp? updateTime,
  }) {
    final result = PublicStore._();
    if (id != null) result.id = id;
    if (storeCode != null) result.storeCode = storeCode;
    if (storeName != null) result.storeName = storeName;
    if (description != null) result.description = description;
    if (townCode != null) result.townCode = townCode;
    if (prize != null) result.prize = prize;
    if (websiteUrl != null) result.websiteUrl = websiteUrl;
    if (logo != null) result.logo = logo;
    if (coverImage != null) result.coverImage = coverImage;
    if (updateTime != null) result.updateTime = updateTime;
    return result;
  }

  PublicStore._();

  factory PublicStore.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PublicStore()..mergeFromBuffer(data, registry);
  factory PublicStore.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PublicStore()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PublicStore',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: PublicStore.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'storeCode')
    ..aOS(3, _omitFieldNames ? '' : 'storeName')
    ..aOS(4, _omitFieldNames ? '' : 'description')
    ..aOS(5, _omitFieldNames ? '' : 'townCode')
    ..aOS(6, _omitFieldNames ? '' : 'prize')
    ..aOS(7, _omitFieldNames ? '' : 'websiteUrl')
    ..aOM<$1.Image>(8, _omitFieldNames ? '' : 'logo',
        subBuilder: $1.Image.$_createMessage)
    ..aOM<$1.Image>(9, _omitFieldNames ? '' : 'coverImage',
        subBuilder: $1.Image.$_createMessage)
    ..aOM<$2.Timestamp>(10, _omitFieldNames ? '' : 'updateTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PublicStore clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PublicStore copyWith(void Function(PublicStore) updates) =>
      super.copyWith((message) => updates(message as PublicStore))
          as PublicStore;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PublicStore() / PublicStore.new instead')
  static PublicStore create() => PublicStore._();
  static $pb.GeneratedMessage $_createMessage() => PublicStore._();
  @$core.override
  PublicStore createEmptyInstance() => PublicStore._();
  @$core.pragma('dart2js:noInline')
  static PublicStore getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PublicStore>(
          PublicStore.$_createMessage);
  static PublicStore? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  /// 店家網址的路徑段。
  @$pb.TagNumber(2)
  $core.String get storeCode => $_getSZ(1);
  @$pb.TagNumber(2)
  set storeCode($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasStoreCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearStoreCode() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get storeName => $_getSZ(2);
  @$pb.TagNumber(3)
  set storeName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasStoreName() => $_has(2);
  @$pb.TagNumber(3)
  void clearStoreName() => $_clearField(3);

  /// 空字串表示沒有填。
  @$pb.TagNumber(4)
  $core.String get description => $_getSZ(3);
  @$pb.TagNumber(4)
  set description($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDescription() => $_has(3);
  @$pb.TagNumber(4)
  void clearDescription() => $_clearField(4);

  /// 內政部的 8 碼鄉鎮市區代碼（縣市是前 5 碼）；空字串表示沒有填。
  @$pb.TagNumber(5)
  $core.String get townCode => $_getSZ(4);
  @$pb.TagNumber(5)
  set townCode($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasTownCode() => $_has(4);
  @$pb.TagNumber(5)
  void clearTownCode() => $_clearField(5);

  /// 得獎紀錄；空字串表示沒有填。
  @$pb.TagNumber(6)
  $core.String get prize => $_getSZ(5);
  @$pb.TagNumber(6)
  set prize($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasPrize() => $_has(5);
  @$pb.TagNumber(6)
  void clearPrize() => $_clearField(6);

  /// 官網；空字串表示沒有填。
  @$pb.TagNumber(7)
  $core.String get websiteUrl => $_getSZ(6);
  @$pb.TagNumber(7)
  set websiteUrl($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasWebsiteUrl() => $_has(6);
  @$pb.TagNumber(7)
  void clearWebsiteUrl() => $_clearField(7);

  /// 沒有設定時不設。
  @$pb.TagNumber(8)
  $1.Image get logo => $_getN(7);
  @$pb.TagNumber(8)
  set logo($1.Image value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasLogo() => $_has(7);
  @$pb.TagNumber(8)
  void clearLogo() => $_clearField(8);
  @$pb.TagNumber(8)
  $1.Image ensureLogo() => $_ensure(7);

  /// 沒有設定時不設。
  @$pb.TagNumber(9)
  $1.Image get coverImage => $_getN(8);
  @$pb.TagNumber(9)
  set coverImage($1.Image value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasCoverImage() => $_has(8);
  @$pb.TagNumber(9)
  void clearCoverImage() => $_clearField(9);
  @$pb.TagNumber(9)
  $1.Image ensureCoverImage() => $_ensure(8);

  /// 這家店的公開資料最後更新的時間，給 sitemap 的 lastmod：取店家資料的最後修改時間、第一次可公開曝光的時間與最後一次可曝光狀態翻轉
  /// 的時間中最晚的一個，所以不會早於上架日，停權結束後重新曝光也會前進，
  /// 全量重新公告重發同一個狀態則不會。店家的非公開欄位（例如聯絡資料）改變也會讓它前進，因此偶爾比公開內容的實際變更晚。
  @$pb.TagNumber(10)
  $2.Timestamp get updateTime => $_getN(9);
  @$pb.TagNumber(10)
  set updateTime($2.Timestamp value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasUpdateTime() => $_has(9);
  @$pb.TagNumber(10)
  void clearUpdateTime() => $_clearField(10);
  @$pb.TagNumber(10)
  $2.Timestamp ensureUpdateTime() => $_ensure(9);
}

/// StoreStats 是店面頁的統計。每個欄位都只在讀得到時才設：粉絲與評價各自來自別的模組，讀取失敗不是零。
class StoreStats extends $pb.GeneratedMessage {
  factory StoreStats({
    $core.int? followerCount,
    $core.int? reviewCount,
    $core.double? ratingAverage,
  }) {
    final result = StoreStats._();
    if (followerCount != null) result.followerCount = followerCount;
    if (reviewCount != null) result.reviewCount = reviewCount;
    if (ratingAverage != null) result.ratingAverage = ratingAverage;
    return result;
  }

  StoreStats._();

  factory StoreStats.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StoreStats()..mergeFromBuffer(data, registry);
  factory StoreStats.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      StoreStats()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StoreStats',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: StoreStats.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'followerCount')
    ..aI(2, _omitFieldNames ? '' : 'reviewCount')
    ..aD(3, _omitFieldNames ? '' : 'ratingAverage',
        fieldType: $pb.PbFieldType.OF)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StoreStats clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StoreStats copyWith(void Function(StoreStats) updates) =>
      super.copyWith((message) => updates(message as StoreStats)) as StoreStats;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use StoreStats() / StoreStats.new instead')
  static StoreStats create() => StoreStats._();
  static $pb.GeneratedMessage $_createMessage() => StoreStats._();
  @$core.override
  StoreStats createEmptyInstance() => StoreStats._();
  @$core.pragma('dart2js:noInline')
  static StoreStats getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StoreStats>(StoreStats.$_createMessage);
  static StoreStats? _defaultInstance;

  /// 粉絲數；0 是確實沒有粉絲，讀取失敗時不設。
  @$pb.TagNumber(1)
  $core.int get followerCount => $_getIZ(0);
  @$pb.TagNumber(1)
  set followerCount($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasFollowerCount() => $_has(0);
  @$pb.TagNumber(1)
  void clearFollowerCount() => $_clearField(1);

  /// 評價數；0 是確實沒有評價，讀取失敗時不設。
  @$pb.TagNumber(2)
  $core.int get reviewCount => $_getIZ(1);
  @$pb.TagNumber(2)
  set reviewCount($core.int value) => $_setSignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReviewCount() => $_has(1);
  @$pb.TagNumber(2)
  void clearReviewCount() => $_clearField(2);

  /// 平均評分，1 到 5；沒有評價或讀取失敗時不設。
  @$pb.TagNumber(3)
  $core.double get ratingAverage => $_getN(2);
  @$pb.TagNumber(3)
  set ratingAverage($core.double value) => $_setFloat(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRatingAverage() => $_has(2);
  @$pb.TagNumber(3)
  void clearRatingAverage() => $_clearField(3);
}

class GetStoreRequest extends $pb.GeneratedMessage {
  factory GetStoreRequest({
    $core.String? storeCode,
  }) {
    final result = GetStoreRequest._();
    if (storeCode != null) result.storeCode = storeCode;
    return result;
  }

  GetStoreRequest._();

  factory GetStoreRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetStoreRequest()..mergeFromBuffer(data, registry);
  factory GetStoreRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetStoreRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetStoreRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetStoreRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'storeCode')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetStoreRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetStoreRequest copyWith(void Function(GetStoreRequest) updates) =>
      super.copyWith((message) => updates(message as GetStoreRequest))
          as GetStoreRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetStoreRequest() / GetStoreRequest.new instead')
  static GetStoreRequest create() => GetStoreRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetStoreRequest._();
  @$core.override
  GetStoreRequest createEmptyInstance() => GetStoreRequest._();
  @$core.pragma('dart2js:noInline')
  static GetStoreRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetStoreRequest>(
          GetStoreRequest.$_createMessage);
  static GetStoreRequest? _defaultInstance;

  /// 店家的 store_code，不是 id。
  @$pb.TagNumber(1)
  $core.String get storeCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set storeCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStoreCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearStoreCode() => $_clearField(1);
}

class GetStoreResponse extends $pb.GeneratedMessage {
  factory GetStoreResponse({
    PublicStore? store,
    StoreStats? stats,
  }) {
    final result = GetStoreResponse._();
    if (store != null) result.store = store;
    if (stats != null) result.stats = stats;
    return result;
  }

  GetStoreResponse._();

  factory GetStoreResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetStoreResponse()..mergeFromBuffer(data, registry);
  factory GetStoreResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetStoreResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetStoreResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetStoreResponse.$_createMessage)
    ..aOM<PublicStore>(1, _omitFieldNames ? '' : 'store',
        subBuilder: PublicStore.$_createMessage)
    ..aOM<StoreStats>(2, _omitFieldNames ? '' : 'stats',
        subBuilder: StoreStats.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetStoreResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetStoreResponse copyWith(void Function(GetStoreResponse) updates) =>
      super.copyWith((message) => updates(message as GetStoreResponse))
          as GetStoreResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetStoreResponse() / GetStoreResponse.new instead')
  static GetStoreResponse create() => GetStoreResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetStoreResponse._();
  @$core.override
  GetStoreResponse createEmptyInstance() => GetStoreResponse._();
  @$core.pragma('dart2js:noInline')
  static GetStoreResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetStoreResponse>(
          GetStoreResponse.$_createMessage);
  static GetStoreResponse? _defaultInstance;

  @$pb.TagNumber(1)
  PublicStore get store => $_getN(0);
  @$pb.TagNumber(1)
  set store(PublicStore value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStore() => $_has(0);
  @$pb.TagNumber(1)
  void clearStore() => $_clearField(1);
  @$pb.TagNumber(1)
  PublicStore ensureStore() => $_ensure(0);

  @$pb.TagNumber(2)
  StoreStats get stats => $_getN(1);
  @$pb.TagNumber(2)
  set stats(StoreStats value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasStats() => $_has(1);
  @$pb.TagNumber(2)
  void clearStats() => $_clearField(2);
  @$pb.TagNumber(2)
  StoreStats ensureStats() => $_ensure(1);
}

class ListStoresRequest extends $pb.GeneratedMessage {
  factory ListStoresRequest({
    $core.int? pageSize,
    $core.String? pageToken,
  }) {
    final result = ListStoresRequest._();
    if (pageSize != null) result.pageSize = pageSize;
    if (pageToken != null) result.pageToken = pageToken;
    return result;
  }

  ListStoresRequest._();

  factory ListStoresRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListStoresRequest()..mergeFromBuffer(data, registry);
  factory ListStoresRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListStoresRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListStoresRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListStoresRequest.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'pageSize')
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListStoresRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListStoresRequest copyWith(void Function(ListStoresRequest) updates) =>
      super.copyWith((message) => updates(message as ListStoresRequest))
          as ListStoresRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ListStoresRequest() / ListStoresRequest.new instead')
  static ListStoresRequest create() => ListStoresRequest._();
  static $pb.GeneratedMessage $_createMessage() => ListStoresRequest._();
  @$core.override
  ListStoresRequest createEmptyInstance() => ListStoresRequest._();
  @$core.pragma('dart2js:noInline')
  static ListStoresRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ListStoresRequest>(
          ListStoresRequest.$_createMessage);
  static ListStoresRequest? _defaultInstance;

  /// 每頁幾家，預設 100，上限 1000；超過以上限計，負數回 invalid_argument。
  @$pb.TagNumber(1)
  $core.int get pageSize => $_getIZ(0);
  @$pb.TagNumber(1)
  set pageSize($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPageSize() => $_has(0);
  @$pb.TagNumber(1)
  void clearPageSize() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get pageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set pageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearPageToken() => $_clearField(2);
}

class ListStoresResponse extends $pb.GeneratedMessage {
  factory ListStoresResponse({
    $core.Iterable<PublicStore>? stores,
    $core.String? nextPageToken,
  }) {
    final result = ListStoresResponse._();
    if (stores != null) result.stores.addAll(stores);
    if (nextPageToken != null) result.nextPageToken = nextPageToken;
    return result;
  }

  ListStoresResponse._();

  factory ListStoresResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListStoresResponse()..mergeFromBuffer(data, registry);
  factory ListStoresResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListStoresResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListStoresResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListStoresResponse.$_createMessage)
    ..pPM<PublicStore>(1, _omitFieldNames ? '' : 'stores',
        subBuilder: PublicStore.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'nextPageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListStoresResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListStoresResponse copyWith(void Function(ListStoresResponse) updates) =>
      super.copyWith((message) => updates(message as ListStoresResponse))
          as ListStoresResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ListStoresResponse() / ListStoresResponse.new instead')
  static ListStoresResponse create() => ListStoresResponse._();
  static $pb.GeneratedMessage $_createMessage() => ListStoresResponse._();
  @$core.override
  ListStoresResponse createEmptyInstance() => ListStoresResponse._();
  @$core.pragma('dart2js:noInline')
  static ListStoresResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListStoresResponse>(
          ListStoresResponse.$_createMessage);
  static ListStoresResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<PublicStore> get stores => $_getList(0);

  /// 空字串表示最後一頁。
  @$pb.TagNumber(2)
  $core.String get nextPageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextPageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNextPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextPageToken() => $_clearField(2);
}

class BatchGetStoresRequest extends $pb.GeneratedMessage {
  factory BatchGetStoresRequest({
    $core.Iterable<$core.String>? ids,
  }) {
    final result = BatchGetStoresRequest._();
    if (ids != null) result.ids.addAll(ids);
    return result;
  }

  BatchGetStoresRequest._();

  factory BatchGetStoresRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BatchGetStoresRequest()..mergeFromBuffer(data, registry);
  factory BatchGetStoresRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BatchGetStoresRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BatchGetStoresRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: BatchGetStoresRequest.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'ids')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BatchGetStoresRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BatchGetStoresRequest copyWith(
          void Function(BatchGetStoresRequest) updates) =>
      super.copyWith((message) => updates(message as BatchGetStoresRequest))
          as BatchGetStoresRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BatchGetStoresRequest() / BatchGetStoresRequest.new instead')
  static BatchGetStoresRequest create() => BatchGetStoresRequest._();
  static $pb.GeneratedMessage $_createMessage() => BatchGetStoresRequest._();
  @$core.override
  BatchGetStoresRequest createEmptyInstance() => BatchGetStoresRequest._();
  @$core.pragma('dart2js:noInline')
  static BatchGetStoresRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BatchGetStoresRequest>(
          BatchGetStoresRequest.$_createMessage);
  static BatchGetStoresRequest? _defaultInstance;

  /// 店家 id，1 到 100 個。
  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get ids => $_getList(0);
}

class BatchGetStoresResponse extends $pb.GeneratedMessage {
  factory BatchGetStoresResponse({
    $core.Iterable<$9.StoreCard>? stores,
  }) {
    final result = BatchGetStoresResponse._();
    if (stores != null) result.stores.addAll(stores);
    return result;
  }

  BatchGetStoresResponse._();

  factory BatchGetStoresResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BatchGetStoresResponse()..mergeFromBuffer(data, registry);
  factory BatchGetStoresResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BatchGetStoresResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BatchGetStoresResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: BatchGetStoresResponse.$_createMessage)
    ..pPM<$9.StoreCard>(1, _omitFieldNames ? '' : 'stores',
        subBuilder: $9.StoreCard.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BatchGetStoresResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BatchGetStoresResponse copyWith(
          void Function(BatchGetStoresResponse) updates) =>
      super.copyWith((message) => updates(message as BatchGetStoresResponse))
          as BatchGetStoresResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BatchGetStoresResponse() / BatchGetStoresResponse.new instead')
  static BatchGetStoresResponse create() => BatchGetStoresResponse._();
  static $pb.GeneratedMessage $_createMessage() => BatchGetStoresResponse._();
  @$core.override
  BatchGetStoresResponse createEmptyInstance() => BatchGetStoresResponse._();
  @$core.pragma('dart2js:noInline')
  static BatchGetStoresResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BatchGetStoresResponse>(
          BatchGetStoresResponse.$_createMessage);
  static BatchGetStoresResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$9.StoreCard> get stores => $_getList(0);
}

class GetSellerAgreementsRequest extends $pb.GeneratedMessage {
  factory GetSellerAgreementsRequest() => GetSellerAgreementsRequest._();

  GetSellerAgreementsRequest._();

  factory GetSellerAgreementsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSellerAgreementsRequest()..mergeFromBuffer(data, registry);
  factory GetSellerAgreementsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSellerAgreementsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetSellerAgreementsRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetSellerAgreementsRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSellerAgreementsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSellerAgreementsRequest copyWith(
          void Function(GetSellerAgreementsRequest) updates) =>
      super.copyWith(
              (message) => updates(message as GetSellerAgreementsRequest))
          as GetSellerAgreementsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetSellerAgreementsRequest() / GetSellerAgreementsRequest.new instead')
  static GetSellerAgreementsRequest create() => GetSellerAgreementsRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      GetSellerAgreementsRequest._();
  @$core.override
  GetSellerAgreementsRequest createEmptyInstance() =>
      GetSellerAgreementsRequest._();
  @$core.pragma('dart2js:noInline')
  static GetSellerAgreementsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetSellerAgreementsRequest>(
          GetSellerAgreementsRequest.$_createMessage);
  static GetSellerAgreementsRequest? _defaultInstance;
}

class GetSellerAgreementsResponse extends $pb.GeneratedMessage {
  factory GetSellerAgreementsResponse({
    $core.Iterable<SellerAgreement>? agreements,
  }) {
    final result = GetSellerAgreementsResponse._();
    if (agreements != null) result.agreements.addAll(agreements);
    return result;
  }

  GetSellerAgreementsResponse._();

  factory GetSellerAgreementsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSellerAgreementsResponse()..mergeFromBuffer(data, registry);
  factory GetSellerAgreementsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetSellerAgreementsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetSellerAgreementsResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: GetSellerAgreementsResponse.$_createMessage)
    ..pPM<SellerAgreement>(1, _omitFieldNames ? '' : 'agreements',
        subBuilder: SellerAgreement.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSellerAgreementsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetSellerAgreementsResponse copyWith(
          void Function(GetSellerAgreementsResponse) updates) =>
      super.copyWith(
              (message) => updates(message as GetSellerAgreementsResponse))
          as GetSellerAgreementsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetSellerAgreementsResponse() / GetSellerAgreementsResponse.new instead')
  static GetSellerAgreementsResponse create() =>
      GetSellerAgreementsResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      GetSellerAgreementsResponse._();
  @$core.override
  GetSellerAgreementsResponse createEmptyInstance() =>
      GetSellerAgreementsResponse._();
  @$core.pragma('dart2js:noInline')
  static GetSellerAgreementsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetSellerAgreementsResponse>(
          GetSellerAgreementsResponse.$_createMessage);
  static GetSellerAgreementsResponse? _defaultInstance;

  /// 全部文件的現行版本，依 AgreementKind 的數字順序。
  @$pb.TagNumber(1)
  $pb.PbList<SellerAgreement> get agreements => $_getList(0);
}

class RecordProductViewRequest extends $pb.GeneratedMessage {
  factory RecordProductViewRequest({
    $core.String? productId,
  }) {
    final result = RecordProductViewRequest._();
    if (productId != null) result.productId = productId;
    return result;
  }

  RecordProductViewRequest._();

  factory RecordProductViewRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RecordProductViewRequest()..mergeFromBuffer(data, registry);
  factory RecordProductViewRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RecordProductViewRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RecordProductViewRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: RecordProductViewRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'productId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RecordProductViewRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RecordProductViewRequest copyWith(
          void Function(RecordProductViewRequest) updates) =>
      super.copyWith((message) => updates(message as RecordProductViewRequest))
          as RecordProductViewRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RecordProductViewRequest() / RecordProductViewRequest.new instead')
  static RecordProductViewRequest create() => RecordProductViewRequest._();
  static $pb.GeneratedMessage $_createMessage() => RecordProductViewRequest._();
  @$core.override
  RecordProductViewRequest createEmptyInstance() =>
      RecordProductViewRequest._();
  @$core.pragma('dart2js:noInline')
  static RecordProductViewRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RecordProductViewRequest>(
          RecordProductViewRequest.$_createMessage);
  static RecordProductViewRequest? _defaultInstance;

  /// 被瀏覽的商品 id。
  @$pb.TagNumber(1)
  $core.String get productId => $_getSZ(0);
  @$pb.TagNumber(1)
  set productId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasProductId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProductId() => $_clearField(1);
}

class RecordProductViewResponse extends $pb.GeneratedMessage {
  factory RecordProductViewResponse() => RecordProductViewResponse._();

  RecordProductViewResponse._();

  factory RecordProductViewResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RecordProductViewResponse()..mergeFromBuffer(data, registry);
  factory RecordProductViewResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RecordProductViewResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RecordProductViewResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: RecordProductViewResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RecordProductViewResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RecordProductViewResponse copyWith(
          void Function(RecordProductViewResponse) updates) =>
      super.copyWith((message) => updates(message as RecordProductViewResponse))
          as RecordProductViewResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RecordProductViewResponse() / RecordProductViewResponse.new instead')
  static RecordProductViewResponse create() => RecordProductViewResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RecordProductViewResponse._();
  @$core.override
  RecordProductViewResponse createEmptyInstance() =>
      RecordProductViewResponse._();
  @$core.pragma('dart2js:noInline')
  static RecordProductViewResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RecordProductViewResponse>(
          RecordProductViewResponse.$_createMessage);
  static RecordProductViewResponse? _defaultInstance;
}

enum BlockBuyerRequest_Source {
  commentId,
  forumEntryId,
  reviewId,
  messageId,
  notSet
}

class BlockBuyerRequest extends $pb.GeneratedMessage {
  factory BlockBuyerRequest({
    $core.String? commentId,
    $core.String? forumEntryId,
    $core.String? reviewId,
    $core.String? messageId,
  }) {
    final result = BlockBuyerRequest._();
    if (commentId != null) result.commentId = commentId;
    if (forumEntryId != null) result.forumEntryId = forumEntryId;
    if (reviewId != null) result.reviewId = reviewId;
    if (messageId != null) result.messageId = messageId;
    return result;
  }

  BlockBuyerRequest._();

  factory BlockBuyerRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BlockBuyerRequest()..mergeFromBuffer(data, registry);
  factory BlockBuyerRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BlockBuyerRequest()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, BlockBuyerRequest_Source>
      _BlockBuyerRequest_SourceByTag = {
    1: BlockBuyerRequest_Source.commentId,
    2: BlockBuyerRequest_Source.forumEntryId,
    3: BlockBuyerRequest_Source.reviewId,
    4: BlockBuyerRequest_Source.messageId,
    0: BlockBuyerRequest_Source.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BlockBuyerRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: BlockBuyerRequest.$_createMessage)
    ..oo(0, [1, 2, 3, 4])
    ..aOS(1, _omitFieldNames ? '' : 'commentId')
    ..aOS(2, _omitFieldNames ? '' : 'forumEntryId')
    ..aOS(3, _omitFieldNames ? '' : 'reviewId')
    ..aOS(4, _omitFieldNames ? '' : 'messageId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BlockBuyerRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BlockBuyerRequest copyWith(void Function(BlockBuyerRequest) updates) =>
      super.copyWith((message) => updates(message as BlockBuyerRequest))
          as BlockBuyerRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use BlockBuyerRequest() / BlockBuyerRequest.new instead')
  static BlockBuyerRequest create() => BlockBuyerRequest._();
  static $pb.GeneratedMessage $_createMessage() => BlockBuyerRequest._();
  @$core.override
  BlockBuyerRequest createEmptyInstance() => BlockBuyerRequest._();
  @$core.pragma('dart2js:noInline')
  static BlockBuyerRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<BlockBuyerRequest>(
          BlockBuyerRequest.$_createMessage);
  static BlockBuyerRequest? _defaultInstance;

  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  BlockBuyerRequest_Source whichSource() =>
      _BlockBuyerRequest_SourceByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  void clearSource() => $_clearField($_whichOneof(0));

  /// 留言 ID。
  @$pb.TagNumber(1)
  $core.String get commentId => $_getSZ(0);
  @$pb.TagNumber(1)
  set commentId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCommentId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCommentId() => $_clearField(1);

  /// 討論區留言 ID。
  @$pb.TagNumber(2)
  $core.String get forumEntryId => $_getSZ(1);
  @$pb.TagNumber(2)
  set forumEntryId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasForumEntryId() => $_has(1);
  @$pb.TagNumber(2)
  void clearForumEntryId() => $_clearField(2);

  /// 評價 ID：封鎖寫這則評價的買家（要是呼叫者此刻的店的評價）。
  @$pb.TagNumber(3)
  $core.String get reviewId => $_getSZ(2);
  @$pb.TagNumber(3)
  set reviewId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasReviewId() => $_has(2);
  @$pb.TagNumber(3)
  void clearReviewId() => $_clearField(3);

  /// 聊天訊息 ID：封鎖這則訊息所屬對話的買家（呼叫者此刻的店要是該對話的店家；不是回 not_found，與訊息不存在相同）。訊息已隱藏或抹除仍可當參照。
  @$pb.TagNumber(4)
  $core.String get messageId => $_getSZ(3);
  @$pb.TagNumber(4)
  set messageId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMessageId() => $_has(3);
  @$pb.TagNumber(4)
  void clearMessageId() => $_clearField(4);
}

class BlockBuyerResponse extends $pb.GeneratedMessage {
  factory BlockBuyerResponse({
    $core.bool? changed,
  }) {
    final result = BlockBuyerResponse._();
    if (changed != null) result.changed = changed;
    return result;
  }

  BlockBuyerResponse._();

  factory BlockBuyerResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BlockBuyerResponse()..mergeFromBuffer(data, registry);
  factory BlockBuyerResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BlockBuyerResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BlockBuyerResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: BlockBuyerResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'changed')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BlockBuyerResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BlockBuyerResponse copyWith(void Function(BlockBuyerResponse) updates) =>
      super.copyWith((message) => updates(message as BlockBuyerResponse))
          as BlockBuyerResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use BlockBuyerResponse() / BlockBuyerResponse.new instead')
  static BlockBuyerResponse create() => BlockBuyerResponse._();
  static $pb.GeneratedMessage $_createMessage() => BlockBuyerResponse._();
  @$core.override
  BlockBuyerResponse createEmptyInstance() => BlockBuyerResponse._();
  @$core.pragma('dart2js:noInline')
  static BlockBuyerResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BlockBuyerResponse>(
          BlockBuyerResponse.$_createMessage);
  static BlockBuyerResponse? _defaultInstance;

  /// 封鎖的狀態是否因這次呼叫而改變；本來就封鎖時為 false。
  @$pb.TagNumber(1)
  $core.bool get changed => $_getBF(0);
  @$pb.TagNumber(1)
  set changed($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasChanged() => $_has(0);
  @$pb.TagNumber(1)
  void clearChanged() => $_clearField(1);
}

class UnblockBuyerRequest extends $pb.GeneratedMessage {
  factory UnblockBuyerRequest({
    $core.String? buyerId,
  }) {
    final result = UnblockBuyerRequest._();
    if (buyerId != null) result.buyerId = buyerId;
    return result;
  }

  UnblockBuyerRequest._();

  factory UnblockBuyerRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UnblockBuyerRequest()..mergeFromBuffer(data, registry);
  factory UnblockBuyerRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UnblockBuyerRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UnblockBuyerRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: UnblockBuyerRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'buyerId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UnblockBuyerRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UnblockBuyerRequest copyWith(void Function(UnblockBuyerRequest) updates) =>
      super.copyWith((message) => updates(message as UnblockBuyerRequest))
          as UnblockBuyerRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use UnblockBuyerRequest() / UnblockBuyerRequest.new instead')
  static UnblockBuyerRequest create() => UnblockBuyerRequest._();
  static $pb.GeneratedMessage $_createMessage() => UnblockBuyerRequest._();
  @$core.override
  UnblockBuyerRequest createEmptyInstance() => UnblockBuyerRequest._();
  @$core.pragma('dart2js:noInline')
  static UnblockBuyerRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UnblockBuyerRequest>(
          UnblockBuyerRequest.$_createMessage);
  static UnblockBuyerRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get buyerId => $_getSZ(0);
  @$pb.TagNumber(1)
  set buyerId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasBuyerId() => $_has(0);
  @$pb.TagNumber(1)
  void clearBuyerId() => $_clearField(1);
}

class UnblockBuyerResponse extends $pb.GeneratedMessage {
  factory UnblockBuyerResponse({
    $core.bool? changed,
  }) {
    final result = UnblockBuyerResponse._();
    if (changed != null) result.changed = changed;
    return result;
  }

  UnblockBuyerResponse._();

  factory UnblockBuyerResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UnblockBuyerResponse()..mergeFromBuffer(data, registry);
  factory UnblockBuyerResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UnblockBuyerResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UnblockBuyerResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: UnblockBuyerResponse.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'changed')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UnblockBuyerResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UnblockBuyerResponse copyWith(void Function(UnblockBuyerResponse) updates) =>
      super.copyWith((message) => updates(message as UnblockBuyerResponse))
          as UnblockBuyerResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use UnblockBuyerResponse() / UnblockBuyerResponse.new instead')
  static UnblockBuyerResponse create() => UnblockBuyerResponse._();
  static $pb.GeneratedMessage $_createMessage() => UnblockBuyerResponse._();
  @$core.override
  UnblockBuyerResponse createEmptyInstance() => UnblockBuyerResponse._();
  @$core.pragma('dart2js:noInline')
  static UnblockBuyerResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UnblockBuyerResponse>(
          UnblockBuyerResponse.$_createMessage);
  static UnblockBuyerResponse? _defaultInstance;

  /// 解除是否改變了狀態；本來就沒有封鎖時為 false。
  @$pb.TagNumber(1)
  $core.bool get changed => $_getBF(0);
  @$pb.TagNumber(1)
  set changed($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasChanged() => $_has(0);
  @$pb.TagNumber(1)
  void clearChanged() => $_clearField(1);
}

class ListBlockedBuyersRequest extends $pb.GeneratedMessage {
  factory ListBlockedBuyersRequest({
    $core.int? pageSize,
    $core.String? pageToken,
  }) {
    final result = ListBlockedBuyersRequest._();
    if (pageSize != null) result.pageSize = pageSize;
    if (pageToken != null) result.pageToken = pageToken;
    return result;
  }

  ListBlockedBuyersRequest._();

  factory ListBlockedBuyersRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListBlockedBuyersRequest()..mergeFromBuffer(data, registry);
  factory ListBlockedBuyersRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListBlockedBuyersRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListBlockedBuyersRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListBlockedBuyersRequest.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'pageSize')
    ..aOS(2, _omitFieldNames ? '' : 'pageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListBlockedBuyersRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListBlockedBuyersRequest copyWith(
          void Function(ListBlockedBuyersRequest) updates) =>
      super.copyWith((message) => updates(message as ListBlockedBuyersRequest))
          as ListBlockedBuyersRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListBlockedBuyersRequest() / ListBlockedBuyersRequest.new instead')
  static ListBlockedBuyersRequest create() => ListBlockedBuyersRequest._();
  static $pb.GeneratedMessage $_createMessage() => ListBlockedBuyersRequest._();
  @$core.override
  ListBlockedBuyersRequest createEmptyInstance() =>
      ListBlockedBuyersRequest._();
  @$core.pragma('dart2js:noInline')
  static ListBlockedBuyersRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListBlockedBuyersRequest>(
          ListBlockedBuyersRequest.$_createMessage);
  static ListBlockedBuyersRequest? _defaultInstance;

  /// 預設 20，上限 100。
  @$pb.TagNumber(1)
  $core.int get pageSize => $_getIZ(0);
  @$pb.TagNumber(1)
  set pageSize($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPageSize() => $_has(0);
  @$pb.TagNumber(1)
  void clearPageSize() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get pageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set pageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearPageToken() => $_clearField(2);
}

class ListBlockedBuyersResponse extends $pb.GeneratedMessage {
  factory ListBlockedBuyersResponse({
    $core.Iterable<BlockedBuyer>? blockedBuyers,
    $core.String? nextPageToken,
  }) {
    final result = ListBlockedBuyersResponse._();
    if (blockedBuyers != null) result.blockedBuyers.addAll(blockedBuyers);
    if (nextPageToken != null) result.nextPageToken = nextPageToken;
    return result;
  }

  ListBlockedBuyersResponse._();

  factory ListBlockedBuyersResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListBlockedBuyersResponse()..mergeFromBuffer(data, registry);
  factory ListBlockedBuyersResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListBlockedBuyersResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListBlockedBuyersResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: ListBlockedBuyersResponse.$_createMessage)
    ..pPM<BlockedBuyer>(1, _omitFieldNames ? '' : 'blockedBuyers',
        subBuilder: BlockedBuyer.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'nextPageToken')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListBlockedBuyersResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListBlockedBuyersResponse copyWith(
          void Function(ListBlockedBuyersResponse) updates) =>
      super.copyWith((message) => updates(message as ListBlockedBuyersResponse))
          as ListBlockedBuyersResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListBlockedBuyersResponse() / ListBlockedBuyersResponse.new instead')
  static ListBlockedBuyersResponse create() => ListBlockedBuyersResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ListBlockedBuyersResponse._();
  @$core.override
  ListBlockedBuyersResponse createEmptyInstance() =>
      ListBlockedBuyersResponse._();
  @$core.pragma('dart2js:noInline')
  static ListBlockedBuyersResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListBlockedBuyersResponse>(
          ListBlockedBuyersResponse.$_createMessage);
  static ListBlockedBuyersResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<BlockedBuyer> get blockedBuyers => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get nextPageToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextPageToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNextPageToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextPageToken() => $_clearField(2);
}

/// BlockedBuyer 是店家封鎖的買家。
class BlockedBuyer extends $pb.GeneratedMessage {
  factory BlockedBuyer({
    BuyerCard? buyer,
    $2.Timestamp? createTime,
  }) {
    final result = BlockedBuyer._();
    if (buyer != null) result.buyer = buyer;
    if (createTime != null) result.createTime = createTime;
    return result;
  }

  BlockedBuyer._();

  factory BlockedBuyer.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BlockedBuyer()..mergeFromBuffer(data, registry);
  factory BlockedBuyer.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BlockedBuyer()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BlockedBuyer',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'hawkr.seller.v1alpha1'),
      createEmptyInstance: BlockedBuyer.$_createMessage)
    ..aOM<BuyerCard>(1, _omitFieldNames ? '' : 'buyer',
        subBuilder: BuyerCard.$_createMessage)
    ..aOM<$2.Timestamp>(2, _omitFieldNames ? '' : 'createTime',
        subBuilder: $2.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BlockedBuyer clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BlockedBuyer copyWith(void Function(BlockedBuyer) updates) =>
      super.copyWith((message) => updates(message as BlockedBuyer))
          as BlockedBuyer;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use BlockedBuyer() / BlockedBuyer.new instead')
  static BlockedBuyer create() => BlockedBuyer._();
  static $pb.GeneratedMessage $_createMessage() => BlockedBuyer._();
  @$core.override
  BlockedBuyer createEmptyInstance() => BlockedBuyer._();
  @$core.pragma('dart2js:noInline')
  static BlockedBuyer getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<BlockedBuyer>(
          BlockedBuyer.$_createMessage);
  static BlockedBuyer? _defaultInstance;

  @$pb.TagNumber(1)
  BuyerCard get buyer => $_getN(0);
  @$pb.TagNumber(1)
  set buyer(BuyerCard value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasBuyer() => $_has(0);
  @$pb.TagNumber(1)
  void clearBuyer() => $_clearField(1);
  @$pb.TagNumber(1)
  BuyerCard ensureBuyer() => $_ensure(0);

  @$pb.TagNumber(2)
  $2.Timestamp get createTime => $_getN(1);
  @$pb.TagNumber(2)
  set createTime($2.Timestamp value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasCreateTime() => $_has(1);
  @$pb.TagNumber(2)
  void clearCreateTime() => $_clearField(2);
  @$pb.TagNumber(2)
  $2.Timestamp ensureCreateTime() => $_ensure(1);
}

/// SellerAppService 是登入的帳號的方法。除了 ApplyStore 與措施、申覆的方法之外，都以呼叫者目前的店家操作，店家是
/// 呼叫者的現任店家，不接受指定；沒有店家時回 not_found。措施與申覆（ListMyMeasures、GetMyMeasure、SubmitAppeal）
/// 以帳號為範圍：措施的效果以帳號為單位，所有店家都已關閉的帳號照樣受處分、必須還能申覆，所以這三個方法不要求賣家角色
/// 或店家。每個方法需要的賣家能力（SellerCapability）宣告在 internal/httpapi/seller，賣家停權時不在白名單內的方法回
/// permission_denied，ErrorInfo.reason 是 SELLER_SUSPENDED；其他前置條件沒有滿足（例如身分認證未核准、店家正在隨帳號刪除）
/// 回 failed_precondition，ErrorInfo.reason 是 SELLER_REQUIREMENT_MISSING，metadata 帶缺的條件。
class SellerAppServiceApi {
  final $pb.RpcClient _client;

  SellerAppServiceApi(this._client);

  /// ApplyStore 申請開店：建立店家並授予賣家角色。前置條件依優先序檢查，第一個不符的決定回應：有生效中的終止合作回
  /// failed_precondition 與 STORE_OPENING_TERMINATED（解除停權也開不了店）；其次帳號停權中回 failed_precondition 與
  /// STORE_OPENING_SUSPENDED；其次帳號正在刪除回 failed_precondition（沒有 reason）；最後帳號已經有店家才回 already_exists。
  /// 所以被終止、停權或正在刪除的帳號即使還有店家，回的也不是 already_exists；任何一個欄位不合法都不會建立店家。官網、logo 與封面開店後以 UpdateMyStore 設定。
  $async.Future<ApplyStoreResponse> applyStore(
          $pb.ClientContext? ctx, ApplyStoreRequest request) =>
      _client.invoke<ApplyStoreResponse>(
          ctx, 'SellerAppService', 'ApplyStore', request, ApplyStoreResponse());

  /// GetMyStoreOpening 回答呼叫者的帳號此刻能不能申請開店，以及不能的原因（依優先序）。開店入口在送出表單之前讀它，不必等 ApplyStore 失敗才知道。
  /// 與 ApplyStore 的前置條件是同一份規則（伺服器推導）：can_apply_store 為 true 時 ApplyStore 不會被前置條件擋下；ApplyStore 的 ErrorReason
  /// （STORE_OPENING_SUSPENDED、STORE_OPENING_TERMINATED）仍是兩次呼叫之間狀態改變時的後備。不要求賣家角色，帳號還沒有店家也可以呼叫。
  $async.Future<GetMyStoreOpeningResponse> getMyStoreOpening(
          $pb.ClientContext? ctx, GetMyStoreOpeningRequest request) =>
      _client.invoke<GetMyStoreOpeningResponse>(ctx, 'SellerAppService',
          'GetMyStoreOpening', request, GetMyStoreOpeningResponse());

  /// GetMyStore 回傳呼叫者的店家，連同停權與每個能力的狀態（含缺的條件）。停權與等待刪除的店家照樣回傳。
  $async.Future<GetMyStoreResponse> getMyStore(
          $pb.ClientContext? ctx, GetMyStoreRequest request) =>
      _client.invoke<GetMyStoreResponse>(
          ctx, 'SellerAppService', 'GetMyStore', request, GetMyStoreResponse());

  /// GetMyOnboarding 回傳呼叫者店家的開通任務：依序的必要任務（商店資料、平台審核、收款帳戶、運費設定）與開通閘門 complete。運費設定不影響閘門。任務的狀態、下一步與文字
  /// 都由伺服器推導（client 只呈現，不組合 GetMyKYC、GetMyPaymentAccount、GetMyStore 推導）。平台審核、收款帳戶與運費設定各自讀取自己的來源：單一來源讀不到
  /// 只讓該項是 UNKNOWN，方法本身不因此失敗。只讀本地的狀態，不呼叫金流商；要最新的收款帳戶狀態先呼叫 RefreshMyPaymentAccount 再讀。
  /// 需要賣家能力 CAP_ACCOUNT_SELF_READ：停權的店家照樣可以讀（client 以 GetMyStore 的停權狀態導向公告頁），已關閉的店家回 not_found。
  $async.Future<GetMyOnboardingResponse> getMyOnboarding(
          $pb.ClientContext? ctx, GetMyOnboardingRequest request) =>
      _client.invoke<GetMyOnboardingResponse>(ctx, 'SellerAppService',
          'GetMyOnboarding', request, GetMyOnboardingResponse());

  /// RefreshMyPaymentAccount 同步向金流商重讀呼叫者店家的收款帳戶並更新快取（之後讀 GetMyOnboarding）。client 自動呼叫：進入認證頁、從金流商的開通頁面回來、App 回到前景時，賣家沒有手動重新整理的按鈕。
  /// 同一帳戶上次讀取在 10 秒內就不呼叫金流商：快取已經涵蓋那次讀取就直接成功；那次讀取失敗或還在進行中就回 resource_exhausted，
  /// 帶 google.rpc.RetryInfo（窗的剩餘時間，至少 1 秒），client 照它重試，不會把失敗當成成功。還沒有外部帳戶時什麼都不做、回成功；
  /// 沒有設定收款開通回 failed_precondition。金流商暫時讀不到回 unavailable（client 可以重試）；金流商沒有這個帳戶回 failed_precondition。
  /// 需要賣家能力 CAP_STOREFRONT_WRITE（會呼叫金流商，是店面設定的一部分）：停權與等待刪除的店家回 permission_denied（SELLER_SUSPENDED）與 failed_precondition。
  /// 重複呼叫與一次的結果相同，所以是 IDEMPOTENT，可以自動重試。
  $async.Future<RefreshMyPaymentAccountResponse> refreshMyPaymentAccount(
          $pb.ClientContext? ctx, RefreshMyPaymentAccountRequest request) =>
      _client.invoke<RefreshMyPaymentAccountResponse>(
          ctx,
          'SellerAppService',
          'RefreshMyPaymentAccount',
          request,
          RefreshMyPaymentAccountResponse());

  /// UpdateMyStore 修改店家資料的欄位（update_mask），含 logo 與封面（logo_staged_token、
  /// cover_staged_token）。換圖與文字欄位在同一個版本條件下一起寫入，任何一項失敗都不會寫入；沒有任何欄位改變時
  /// 不寫入，etag 不變。
  $async.Future<UpdateMyStoreResponse> updateMyStore(
          $pb.ClientContext? ctx, UpdateMyStoreRequest request) =>
      _client.invoke<UpdateMyStoreResponse>(ctx, 'SellerAppService',
          'UpdateMyStore', request, UpdateMyStoreResponse());

  /// CompleteMyStoreOnboarding 標記新手引導完成；已經完成時不改變任何東西（etag 仍要相符）。
  $async.Future<CompleteMyStoreOnboardingResponse> completeMyStoreOnboarding(
          $pb.ClientContext? ctx, CompleteMyStoreOnboardingRequest request) =>
      _client.invoke<CompleteMyStoreOnboardingResponse>(
          ctx,
          'SellerAppService',
          'CompleteMyStoreOnboarding',
          request,
          CompleteMyStoreOnboardingResponse());

  /// GetMyShippingFee 回傳呼叫者店家的運費設定；還沒設定時回 not_found。
  /// 需要賣家能力 CAP_ACCOUNT_SELF_READ：停權的店家照樣可以讀。
  $async.Future<GetMyShippingFeeResponse> getMyShippingFee(
          $pb.ClientContext? ctx, GetMyShippingFeeRequest request) =>
      _client.invoke<GetMyShippingFeeResponse>(ctx, 'SellerAppService',
          'GetMyShippingFee', request, GetMyShippingFeeResponse());

  /// SaveMyShippingFee 建立或覆寫呼叫者店家的運費設定。設定是店家的單例資源（沒有 Create，也沒有 ID）：店家還沒有設定時，
  /// 不帶 etag 的呼叫建立它；已經有設定時 etag 必填，沒帶 etag 回 already_exists、與目前的版本不符回 aborted，兩者的
  /// ErrorInfo.reason 都是 VERSION_CONFLICT（client 的處理相同：保留輸入、顯示最新版本）。設定只有三個欄位且互相搭配（門檻
  /// 要大於 0 才有意義），所以整組覆寫、沒有 update_mask；內容與目前相同時不寫入，etag 不變。任何一欄不合法都不會寫入，
  /// 欄位錯誤逐欄位列在 BadRequest。不帶配送方式：出貨只有賣家自寄。
  /// 需要賣家能力 CAP_STOREFRONT_WRITE：停權與等待刪除的店家不能寫入。
  $async.Future<SaveMyShippingFeeResponse> saveMyShippingFee(
          $pb.ClientContext? ctx, SaveMyShippingFeeRequest request) =>
      _client.invoke<SaveMyShippingFeeResponse>(ctx, 'SellerAppService',
          'SaveMyShippingFee', request, SaveMyShippingFeeResponse());

  /// ListMyFollowers 列出追蹤呼叫者店家的買家，新到舊。
  $async.Future<ListMyFollowersResponse> listMyFollowers(
          $pb.ClientContext? ctx, ListMyFollowersRequest request) =>
      _client.invoke<ListMyFollowersResponse>(ctx, 'SellerAppService',
          'ListMyFollowers', request, ListMyFollowersResponse());

  /// GetMyDashboard 回傳呼叫者店家的首頁儀表板：最近 7 個完整的台北日曆日（不含今天）與前一個 7 日的銷售、粉絲、商品
  /// 瀏覽，加上訂單狀態的目前快照。數字都是原始值，不計算成長率（client 自己比較 current 與 previous）。四個區塊來自
  /// 不同的模組，各自讀取、各自逾時：讀不到的區塊不設，不會是 0，其他區塊照樣回傳，方法本身不因為單一區塊失敗而失敗。
  /// 需要行銷經營的能力（CAP_MARKETING），所以停權或等待刪除的店家回 permission_denied（SELLER_SUSPENDED）或
  /// failed_precondition。
  $async.Future<GetMyDashboardResponse> getMyDashboard(
          $pb.ClientContext? ctx, GetMyDashboardRequest request) =>
      _client.invoke<GetMyDashboardResponse>(ctx, 'SellerAppService',
          'GetMyDashboard', request, GetMyDashboardResponse());

  /// CloseMyStore 關閉店家（帳號與買家身分留著，賣家角色移除）。店家有未結訂單時回 failed_precondition；
  /// 停權中也可以關店；正在隨帳號刪除的店家由刪除流程關閉，回 failed_precondition。
  $async.Future<CloseMyStoreResponse> closeMyStore(
          $pb.ClientContext? ctx, CloseMyStoreRequest request) =>
      _client.invoke<CloseMyStoreResponse>(ctx, 'SellerAppService',
          'CloseMyStore', request, CloseMyStoreResponse());

  /// SaveKYCDraft 部分更新呼叫者店家的 KYC 草稿（update_mask）。申請是店家的單例資源（沒有 Create，也沒有申請 ID）：
  /// 店家還沒有申請時，不帶 etag 的呼叫建立它（subject 必須設定其中一支）；已經有申請時 etag 必填，沒帶 etag 回
  /// already_exists、與目前的版本不符回 aborted，兩者的 ErrorInfo.reason 都是 VERSION_CONFLICT（client 的處理相同：
  /// 保留輸入、顯示最新版本）。被退回的申請在這裡回到草稿重新編輯。全部欄位先驗證才寫入，任何一欄不合法都不會寫入。
  /// 送出（SubmitKYC）才檢查必填欄位與證件是否齊全。只有草稿與被退回的申請能儲存；審核中與已核准的回 failed_precondition。
  $async.Future<SaveKYCDraftResponse> saveKYCDraft(
          $pb.ClientContext? ctx, SaveKYCDraftRequest request) =>
      _client.invoke<SaveKYCDraftResponse>(ctx, 'SellerAppService',
          'SaveKYCDraft', request, SaveKYCDraftResponse());

  /// GetMyKYC 回傳呼叫者店家目前的 KYC 申請。還沒有申請（或申請已取消）
  /// 時回 not_found。
  $async.Future<GetMyKYCResponse> getMyKYC(
          $pb.ClientContext? ctx, GetMyKYCRequest request) =>
      _client.invoke<GetMyKYCResponse>(
          ctx, 'SellerAppService', 'GetMyKYC', request, GetMyKYCResponse());

  /// SubmitKYC 送出申請給管理員審核。草稿與被退回的申請都能直接送出，
  /// 不必先儲存；審核中與已核准的申請回 failed_precondition。必填欄位與證件齊全、身分沒有命中別的帳號生效中的處分。缺少的欄位回
  /// invalid_argument，BadRequest 的每個 field 是 KYCApplication 的欄位路徑（business.tax_id、business.company_documents……，與 KYCField 一對一）。申請本身齊全之後，
  /// 店家的必填資料（地址、客服電子信箱）還有缺漏時回 failed_precondition（店家的狀態不在請求裡），
  /// client 讀 GetMyKYC 的 missing_store_fields 取得缺哪些，以 UpdateMyStore 補齊。帳號沒有聯絡信箱（IdentityAppService.GetContactEmail 沒有回信箱）時回
  /// failed_precondition 與 ErrorReason CONTACT_EMAIL_REQUIRED，client 引導在 IdentityAppService.SetContactEmail 填一個再重送。 身分比對沒有通過時回
  /// failed_precondition，訊息固定，不透露是哪個欄位或哪個帳號。每個帳號每小時最多送出 5 次，超過回
  /// resource_exhausted（帶 RetryInfo）。
  $async.Future<SubmitKYCResponse> submitKYC(
          $pb.ClientContext? ctx, SubmitKYCRequest request) =>
      _client.invoke<SubmitKYCResponse>(
          ctx, 'SellerAppService', 'SubmitKYC', request, SubmitKYCResponse());

  /// CancelKYC 取消草稿或審核中的申請；取消之後可以重新建立。
  $async.Future<CancelKYCResponse> cancelKYC(
          $pb.ClientContext? ctx, CancelKYCRequest request) =>
      _client.invoke<CancelKYCResponse>(
          ctx, 'SellerAppService', 'CancelKYC', request, CancelKYCResponse());

  /// GetMyPaymentAccount 回傳呼叫者店家的收款帳戶：中立的狀態（PaymentAccountStatus）、撥款能力是否啟用、最近一次讀取的時間。
  /// 店家還沒有收款帳戶（平台審核還沒核准，或沒有設定收款開通）時回 not_found。
  $async.Future<GetMyPaymentAccountResponse> getMyPaymentAccount(
          $pb.ClientContext? ctx, GetMyPaymentAccountRequest request) =>
      _client.invoke<GetMyPaymentAccountResponse>(ctx, 'SellerAppService',
          'GetMyPaymentAccount', request, GetMyPaymentAccountResponse());

  /// ListMyEarnings 列出呼叫者店家的入帳帳本，新到舊：平台轉給店家的款項（TRANSFER）、退款時收回的款項（REVERSAL，負數）與補差額（TOP_UP）。
  /// 一列對應一張訂單的一次轉入、收回或補差額，不含付款、退款本身與撥款到銀行（撥款由金流商處理，不在帳本內）。order_no 篩單一訂單
  /// （別家店的訂單編號沒有列，回空清單）；from_time（含）與 to_time（不含）篩列的記錄時間，任何一個不設就是不限。from_time 不早於 to_time 回 invalid_argument。
  /// 需要賣家能力 CAP_ACCOUNT_SELF_READ：停權的店家照樣可以讀。
  $async.Future<ListMyEarningsResponse> listMyEarnings(
          $pb.ClientContext? ctx, ListMyEarningsRequest request) =>
      _client.invoke<ListMyEarningsResponse>(ctx, 'SellerAppService',
          'ListMyEarnings', request, ListMyEarningsResponse());

  /// GetMyOrderEarnings 回傳呼叫者店家一張訂單的入帳列（新到舊，一張訂單的列數很少，不分頁）與已完成列的淨額，給訂單詳情頁。
  /// 訂單不是呼叫者店家的、或沒有付款，一律回 not_found（不洩漏存在與否）；訂單有付款但還沒有任何列時回空清單與淨額 0。
  /// 需要賣家能力 CAP_ACCOUNT_SELF_READ：停權的店家照樣可以讀。
  $async.Future<GetMyOrderEarningsResponse> getMyOrderEarnings(
          $pb.ClientContext? ctx, GetMyOrderEarningsRequest request) =>
      _client.invoke<GetMyOrderEarningsResponse>(ctx, 'SellerAppService',
          'GetMyOrderEarnings', request, GetMyOrderEarningsResponse());

  /// CreatePaymentOnboardingSession 為呼叫者店家的收款帳戶產生開通 session。回應是兩種互斥的 session 之一：託管連結（hosted，金流商的一次性、
  /// 短效連結，賣家開瀏覽器完成後回到 destination 與請求語系（Accept-Language）決定的頁面；連結過期時回到同一目的地的重新取得入口），或內嵌元件
  /// （embedded，初始化元件用的憑證）。只有帳戶的收款方式是平台收件、金流商支援、而且 embedded_runtimes 含對應的執行環境時才回內嵌，其餘一律回託管連結。
  /// 外部帳戶還沒有建立（狀態是 NOT_CREATED）、帳戶已被停用（DISABLED）或沒有設定收款開通時回 failed_precondition。每次呼叫都產生新的 session，不冪等。
  $async.Future<CreatePaymentOnboardingSessionResponse>
      createPaymentOnboardingSession($pb.ClientContext? ctx,
              CreatePaymentOnboardingSessionRequest request) =>
          _client.invoke<CreatePaymentOnboardingSessionResponse>(
              ctx,
              'SellerAppService',
              'CreatePaymentOnboardingSession',
              request,
              CreatePaymentOnboardingSessionResponse());

  /// LookupBusinessRegistration 以統一編號查經濟部商業司的公開登記資料，給 KYC 表單帶入公司資料。查無這個統編不是錯誤：
  /// 回應沒有 registration；資料來源暫時無法使用回 unavailable，畫面退回手動填寫。每個帳號每分鐘最多查 10 次，超過回
  /// resource_exhausted（帶 RetryInfo）。
  $async.Future<LookupBusinessRegistrationResponse> lookupBusinessRegistration(
          $pb.ClientContext? ctx, LookupBusinessRegistrationRequest request) =>
      _client.invoke<LookupBusinessRegistrationResponse>(
          ctx,
          'SellerAppService',
          'LookupBusinessRegistration',
          request,
          LookupBusinessRegistrationResponse());

  /// ListMyMeasures 列出呼叫者帳號所有店家上的措施（警告與停權），新到舊。以帳號為範圍，不要求賣家角色。state 篩選措施此刻的
  /// 狀態（例如 ACTIVE 是生效中的停權，給停權公告用）；UNSPECIFIED 不篩。
  $async.Future<ListMyMeasuresResponse> listMyMeasures(
          $pb.ClientContext? ctx, ListMyMeasuresRequest request) =>
      _client.invoke<ListMyMeasuresResponse>(ctx, 'SellerAppService',
          'ListMyMeasures', request, ListMyMeasuresResponse());

  /// GetMyMeasure 回傳呼叫者帳號的一筆措施。不屬於這個帳號的措施與不存在的措施都回 not_found。
  $async.Future<GetMyMeasureResponse> getMyMeasure(
          $pb.ClientContext? ctx, GetMyMeasureRequest request) =>
      _client.invoke<GetMyMeasureResponse>(ctx, 'SellerAppService',
          'GetMyMeasure', request, GetMyMeasureResponse());

  /// SubmitAppeal 對自己的措施提出申覆，每筆措施一次。etag 必填（措施的內容在申覆之前被管理員改過時，賣家要看到新的內容再決定）。
  /// etag 不符（管理員在讀取之後改過內容）回 aborted（VERSION_CONFLICT），不寫入。提出申覆不改變 etag，所以申覆已經生效後
  /// 再送一次（包含重送同一個請求）回 failed_precondition，不寫入；措施已經撤銷時也回 failed_precondition。已結束的措施也
  /// 可以申覆；措施已結束而仍有待處理的解除請求時，解除請求在同一個 transaction 以 CLOSED（ENDED）結案後再提出申覆。終止合作到 Measure.appeal_deadline_time
  /// 為止可以申覆（含預告期間，措施還是 SCHEDULED 時），期限已過回 failed_precondition（Measure.appeal_unavailabilities 含
  /// APPEAL_WINDOW_ENDED）。不要求賣家角色。
  $async.Future<SubmitAppealResponse> submitAppeal(
          $pb.ClientContext? ctx, SubmitAppealRequest request) =>
      _client.invoke<SubmitAppealResponse>(ctx, 'SellerAppService',
          'SubmitAppeal', request, SubmitAppealResponse());

  /// RequestRemediation 對依據風險類型（RISK，含條款第 17.5 條的外部要求）的措施，在風險消除或外部要求解除後檢具事證請求解除
  /// （條款第 17.4 條）。可以重複提出，但同一措施同時只能有一筆待處理的請求（申覆與解除請求合計），累計被駁回的請求多了會有冷卻期
  /// （Measure.next_remediation_time）；VIOLATION 依據的措施沒有這個入口。etag 必填，規則同 SubmitAppeal：不符回 aborted
  /// （VERSION_CONFLICT）；提出請求不改變 etag，所以請求已經生效後再送一次（包含重送同一個請求）回 failed_precondition，不寫入。
  /// 措施不是生效中、不是 RISK 依據、在冷卻期內、已有待處理的請求，或已撤銷時回 failed_precondition。不要求賣家角色。
  $async.Future<RequestRemediationResponse> requestRemediation(
          $pb.ClientContext? ctx, RequestRemediationRequest request) =>
      _client.invoke<RequestRemediationResponse>(ctx, 'SellerAppService',
          'RequestRemediation', request, RequestRemediationResponse());

  /// ListMyInquiries 列出平台對呼叫者帳號所有店家發的詢問（案件上的提供紀錄或請說明），新到舊，含等回覆、已回覆（含管理員記下的系統外回覆）與已撤回（唯讀）。
  /// 以帳號為範圍，不要求賣家角色或店家營運中：店家關閉後詢問開放中仍可回覆。state 篩選此刻的狀態；UNSPECIFIED 不篩。pending_reply_count 是帳號待回覆
  /// （OPEN，逾期仍算）的總數，不受篩選與分頁影響，給導覽列徽章用（要只取數字時 page_size 取 1）。詢問只帶管理員轉述的說明，不含通報原文、佐證與檢舉人。
  $async.Future<ListMyInquiriesResponse> listMyInquiries(
          $pb.ClientContext? ctx, ListMyInquiriesRequest request) =>
      _client.invoke<ListMyInquiriesResponse>(ctx, 'SellerAppService',
          'ListMyInquiries', request, ListMyInquiriesResponse());

  /// GetMyInquiry 回傳呼叫者帳號的一筆詢問。不屬於這個帳號的詢問與不存在的詢問都回 not_found。
  $async.Future<GetMyInquiryResponse> getMyInquiry(
          $pb.ClientContext? ctx, GetMyInquiryRequest request) =>
      _client.invoke<GetMyInquiryResponse>(ctx, 'SellerAppService',
          'GetMyInquiry', request, GetMyInquiryResponse());

  /// ReplyToInquiry 回覆自己店家的詢問（內容加最多 5 份附件），回覆之後詢問結束；一則詢問一次回覆，要補資料由平台另發詢問。已回覆（含管理員記下的）與
  /// 已撤回回 failed_precondition，重送同一個請求也一樣（不寫入）。逾期後仍可回覆，直到撤回或案件結案。不屬於這個帳號的詢問回 not_found。
  /// 附件是機敏檔（先以機敏上傳取得 staged token），回覆之後賣家不讀回已上傳的附件，只看得到數量。不要求賣家角色。
  $async.Future<ReplyToInquiryResponse> replyToInquiry(
          $pb.ClientContext? ctx, ReplyToInquiryRequest request) =>
      _client.invoke<ReplyToInquiryResponse>(ctx, 'SellerAppService',
          'ReplyToInquiry', request, ReplyToInquiryResponse());

  /// BlockBuyer 以呼叫者店家的身分封鎖一位買家：該買家不能在這家店留言、討論區發言與按讚，仍看得到店家的公開內容。買家以留言或討論區留言的
  /// 參照指定，參照要在呼叫者店家的內容裡讀得到，否則回 not_found；作者不是買家（是店家）回 invalid_argument；作者是店主本人的買家身分回
  /// invalid_argument。已經封鎖時也成功，changed 為 false。賣家能力 CAP_CONTENT_CONTRACT（封鎖是保護動作，停權時仍可做）。
  $async.Future<BlockBuyerResponse> blockBuyer(
          $pb.ClientContext? ctx, BlockBuyerRequest request) =>
      _client.invoke<BlockBuyerResponse>(
          ctx, 'SellerAppService', 'BlockBuyer', request, BlockBuyerResponse());

  /// UnblockBuyer 解除呼叫者店家對買家的封鎖；沒有封鎖時也成功，changed 為 false。賣家能力 CAP_CONTENT_CONTRACT。
  $async.Future<UnblockBuyerResponse> unblockBuyer(
          $pb.ClientContext? ctx, UnblockBuyerRequest request) =>
      _client.invoke<UnblockBuyerResponse>(ctx, 'SellerAppService',
          'UnblockBuyer', request, UnblockBuyerResponse());

  /// ListBlockedBuyers 列出呼叫者店家封鎖的買家，新到舊。賣家能力 CAP_CONTENT_CONTRACT。
  $async.Future<ListBlockedBuyersResponse> listBlockedBuyers(
          $pb.ClientContext? ctx, ListBlockedBuyersRequest request) =>
      _client.invoke<ListBlockedBuyersResponse>(ctx, 'SellerAppService',
          'ListBlockedBuyers', request, ListBlockedBuyersResponse());
}

/// SellerPublicService 是任何人都能讀的店家資料，不需要登入（ADR 2026-10-03-public-store-identity-and-visibility）。
/// 公開的店家以 store_code 識別、以 id 參照：店面頁網址用 store_code（亂數、不可列舉），各處的店家卡片用 id；
/// 兩個方法都只接受自己的鍵，不接受另一個。
class SellerPublicServiceApi {
  final $pb.RpcClient _client;

  SellerPublicServiceApi(this._client);

  /// GetStore 以 store_code 讀取一家店的店面，連同粉絲數與評價統計。只回可以公開曝光的店家（營運中、沒有停權、身分認證
  /// 通過、店名與 logo 與所在地齊全）；店家不存在與不公開都回 not_found，兩者的回應相同。賣家預覽自己還沒公開的店面讀
  /// SellerAppService.GetMyStore。粉絲數與評價統計來自別的模組：讀取失敗時 stats 的對應欄位不設，不會是 0（見 StoreStats），
  /// 店面本身照樣回傳。
  $async.Future<GetStoreResponse> getStore(
          $pb.ClientContext? ctx, GetStoreRequest request) =>
      _client.invoke<GetStoreResponse>(
          ctx, 'SellerPublicService', 'GetStore', request, GetStoreResponse());

  /// ListStores 列出可以公開曝光的店家，依 id 由小到大，給 sitemap 與之後的店家目錄使用。清單依最後一次公告的可曝光狀態
  /// 產生，每一頁再以 GetStore 的規則複核：店家剛變得可曝光，要等公告之後才出現；公告落後現況而此刻不可曝光的店不會列出。
  /// 一頁可以少於 page_size（甚至是空的），結束只看 next_page_token 是不是空字串，不可用「少於 page_size」判斷；翻頁途中
  /// 新增或失去可曝光的店不會讓已讀過的店重複出現。沒有可曝光的店時回空清單。
  $async.Future<ListStoresResponse> listStores(
          $pb.ClientContext? ctx, ListStoresRequest request) =>
      _client.invoke<ListStoresResponse>(ctx, 'SellerPublicService',
          'ListStores', request, ListStoresResponse());

  /// BatchGetStores 以 id 批次讀取店家卡片，給收藏、追蹤、聊天、訂單、貼文這類只需要店名與 logo 的地方。曾經公開過的
  /// 店家都回傳，包括停權與已關閉的（status 區分，個資清除之後 name 不設）；不存在與從沒公開過的店家不在回應裡。
  /// 回應依請求的順序，重複的 id 只回一次。一次最多 100 個 id。這是刻意的部分結果（不是 AIP-231 的整批失敗）：找不到與
  /// 從沒公開過的 id 直接略過，不回錯誤，client 以回應裡有沒有該 id 判斷（ADR 2026-10-03-public-store-identity-and-visibility）。
  $async.Future<BatchGetStoresResponse> batchGetStores(
          $pb.ClientContext? ctx, BatchGetStoresRequest request) =>
      _client.invoke<BatchGetStoresResponse>(ctx, 'SellerPublicService',
          'BatchGetStores', request, BatchGetStoresResponse());

  /// GetSellerAgreements 讀取賣家入駐時要同意的文件的現行版本與網址，全部種類都回，依 AgreementKind 的數字順序。內容是公開的，
  /// 開店前就要能讀，所以不需要登入。client 把這裡的版本顯示給賣家勾選，再原樣帶回 ApplyStore 與 SubmitKYC 的
  /// accepted_agreements。
  $async.Future<GetSellerAgreementsResponse> getSellerAgreements(
          $pb.ClientContext? ctx, GetSellerAgreementsRequest request) =>
      _client.invoke<GetSellerAgreementsResponse>(ctx, 'SellerPublicService',
          'GetSellerAgreements', request, GetSellerAgreementsResponse());

  /// RecordProductView 記錄一次商品頁的瀏覽，只計訪客：登入的買家由買家的瀏覽紀錄計入，登入的呼叫者收到成功的回應但
  /// 不計數（不會重複計算，也不必讓 client 判斷登入狀態）。商品所屬的店家由背景程序解析，不存在的商品不回錯。
  /// 每個來源 IP 每分鐘最多 120 次，超過回 resource_exhausted（帶 RetryInfo）。
  $async.Future<RecordProductViewResponse> recordProductView(
          $pb.ClientContext? ctx, RecordProductViewRequest request) =>
      _client.invoke<RecordProductViewResponse>(ctx, 'SellerPublicService',
          'RecordProductView', request, RecordProductViewResponse());
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
