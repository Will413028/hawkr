// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class AppLocalizationsEn extends AppLocalizations {
  AppLocalizationsEn([String locale = 'en']) : super(locale);

  @override
  String get shippingFeeSettingsTitle => 'Shipping fee settings';

  @override
  String get shippingFeeSettingsEntryDescription =>
      'Set the per-order fee, free shipping threshold, and handling time.';

  @override
  String get shippingFeeSettingsFlatFee => 'Flat fee per order';

  @override
  String get shippingFeeSettingsThreshold =>
      'Free shipping threshold (optional)';

  @override
  String get shippingFeeSettingsCurrency => 'NT\$';

  @override
  String get shippingFeeSettingsThresholdHelp =>
      'Shipping is free when the item subtotal reaches the threshold. Not available when the fee is 0.';

  @override
  String get shippingFeeSettingsHandlingDays => 'Handling time';

  @override
  String get shippingFeeSettingsHandlingDaysHelp =>
      'Ship within this many days after payment';

  @override
  String shippingFeeSettingsDays(int days) {
    return '$days days';
  }

  @override
  String get shippingFeeSettingsSave => 'Save';

  @override
  String get shippingFeeSettingsLoadFailed =>
      'Could not load shipping fee settings';

  @override
  String get shippingFeeSettingsRetry => 'Reload';

  @override
  String get shippingFeeSettingsVersionConflict =>
      'Shipping fee settings were updated on another device. Compare the latest settings before saving again.';

  @override
  String shippingFeeSettingsLatestWithThreshold(
    String flatFee,
    String threshold,
    int days,
  ) {
    return 'Latest: NT\$$flatFee / free shipping at NT\$$threshold / $days days';
  }

  @override
  String shippingFeeSettingsLatestWithoutThreshold(String flatFee, int days) {
    return 'Latest: NT\$$flatFee / $days days';
  }

  @override
  String get shippingFeeSettingsLatestUnconfigured =>
      'Latest: no shipping fee is configured';

  @override
  String get languageName => 'English';

  @override
  String get timeAgoJustNow => 'Just now';

  @override
  String timeAgoMinutes(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count minutes ago',
      one: '1 minute ago',
    );
    return '$_temp0';
  }

  @override
  String timeAgoHours(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count hours ago',
      one: '1 hour ago',
    );
    return '$_temp0';
  }

  @override
  String timeAgoDays(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count days ago',
      one: '1 day ago',
    );
    return '$_temp0';
  }

  @override
  String timeAgoMonthDay(int month, int day) {
    return '$month/$day';
  }

  @override
  String timeAgoFullDate(int year, int month, int day) {
    return '$year/$month/$day';
  }

  @override
  String get taipeiTimeLabel => 'Taipei time';

  @override
  String get commonRetry => 'Retry';

  @override
  String get commonReload => 'Reload';

  @override
  String get commonLoadMore => 'Load more';

  @override
  String get chatLoadMoreFailedRetry => 'Could not load more. Tap to retry';

  @override
  String get chatBuyerFallbackName => 'Customer';

  @override
  String get chatSendFailedResend => 'Failed to send. Tap to resend';

  @override
  String get chatSending => 'Sending…';

  @override
  String get chatReadPrefix => 'Read ';

  @override
  String get chatLoadFailedTitle => 'Cannot load messages right now';

  @override
  String get chatLoadFailedDescription =>
      'Check your connection and try again.';

  @override
  String get customerOrdersTitle => 'Customer orders';

  @override
  String get customerOrdersEmpty => 'No orders yet';

  @override
  String get customerBuyerFallbackName => 'Buyer';

  @override
  String get couponPickFromCustomers => 'Choose from customers';

  @override
  String get couponPickFromCustomersHint =>
      'Pick the members for this issue from your customer list';

  @override
  String get couponMaxDiscountRequired => 'Enter the maximum discount amount';

  @override
  String get couponMaxDiscountWholeNumber =>
      'The maximum discount must be a whole number';

  @override
  String get couponMaxDiscountPositive =>
      'The maximum discount must be at least NT\$1';

  @override
  String get couponPercentDiscountExample => 'For example: 10';

  @override
  String get couponPercentMustBeOneToNinetyNine =>
      'Discount percentage must be between 1% and 99%';

  @override
  String get reportMessageTitle => 'Report message';

  @override
  String get customerPickerTitle => 'Select customers';

  @override
  String get customerPickerEmpty => 'No customers to select';

  @override
  String customerPickerAdd(int count) {
    return 'Add to list ($count)';
  }

  @override
  String get quoteResponseTypeHelp =>
      'Both response types need the full pricing basis and amounts; accepting the non-price terms is not a shortcut to skip amounts.';

  @override
  String get quoteSpecNoteTitle => 'Specification note (optional)';

  @override
  String get quoteSpecNoteHelp =>
      'Only you can fill this in, up to 1000 characters.';

  @override
  String get quoteSpecNoteLabel => 'Specification note';

  @override
  String get quoteSpecNoteHint =>
      'For example: origin, grade, packaging, acceptance terms';

  @override
  String get quoteCurrencyTwd => 'Currency TWD';

  @override
  String get quoteStatusActive => 'Active';

  @override
  String get quoteStatusSuperseded => 'Superseded';

  @override
  String get quoteStatusWithdrawn => 'Withdrawn';

  @override
  String get quoteStatusExpired => 'Expired';

  @override
  String quoteAmountNotWholeNumber(String label) {
    return '$label must be a non-negative whole number of TWD, for example 1200';
  }

  @override
  String get earningsTitle => 'Earnings';

  @override
  String earningsNetAmount(String amount) {
    return 'Net earnings $amount';
  }

  @override
  String get earningsEmpty => 'No earnings yet';

  @override
  String get earningsLoadFailed => 'Could not load earnings';
}
