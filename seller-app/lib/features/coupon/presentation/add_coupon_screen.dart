import 'package:hawkr_seller/l10n/l10n.dart';
import 'package:hawkr_api/errors.dart' show errorText;
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as pb;
import 'package:hawkr_ui_text/hawkr_ui_text.dart';
import 'package:hawkr_seller/shared/widgets/hk_button_label.dart';
import 'package:hawkr_seller/core/theme/app_colors.dart';
import 'package:hawkr_seller/shared/icons/app_icon_colors.dart';
import 'package:hawkr_seller/shared/icons/app_icons.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';
import 'package:go_router/go_router.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';

import '../../../core/l10n/ui_locale.dart';
import '../../../shared/utils/floating_toast.dart';
import '../../../shared/widgets/app_dropdown.dart';
import '../../customer/data/customer_model.dart';
import '../../customer/data/customer_repository.dart';
import '../data/coupon_form_model.dart';
import 'coupon_form_validation.dart';
import 'coupon_controller.dart';
import 'widgets/form_card.dart' show CouponMaxDiscountField;
import 'widgets/customer_picker_sheet.dart';
import 'widgets/preview_card.dart';
import 'widgets/section_card.dart';
import 'widgets/selected_users_list.dart';
import 'tag_audience_toggle.dart';
import 'widgets/tag_selection_card.dart';
import 'widgets/top_bar.dart';

/// 預設選擇的用戶資料（從客戶 CRM 傳入）
class PreselectedUser {
  final String name;
  final String id;

  const PreselectedUser({required this.name, required this.id});
}

/// 快速發放優惠券頁面（簡化版）
///
/// 入口：顧客消費記錄頁（顧客詳情）的「發優惠券」按鈕，
/// 可帶入 [PreselectedUser] 預填指定顧客，省去手動搜尋步驟。
///
/// ## 功能
/// - 支援兩種折扣類型：固定金額 / 百分比折扣
/// - 有效期快選（7 / 15 / 30 / 60 天）或指定日期
/// - 目標用戶群：全部會員 / 消費過會員 / 指定會員 / TAG 標籤
/// - 提交成功後顯示 Toast 並 pop 回上一頁
///
/// ## 與 CouponEditorScreen 的差異
/// - 接受 [PreselectedUser] 預填用戶（從 CRM 帶入）
/// - 流程更簡短，適合從顧客管理快速發放
///
/// [preselectedUser] 為從 CRM 畫面帶入的指定用戶，可為 null。
class AddCouponScreen extends HookConsumerWidget {
  const AddCouponScreen({
    super.key,
    this.preselectedUser,
    this.clock = DateTime.now,
  });

  final PreselectedUser? preselectedUser;
  final DateTime Function() clock;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final nameCtrl = useTextEditingController();
    final discountCtrl = useTextEditingController();
    final thresholdCtrl = useTextEditingController();
    final maxDiscountCtrl = useTextEditingController();

    final discountType = useState(pb.DiscountType.DISCOUNT_TYPE_PERCENT);
    final selectedDays = useState<int?>(30);
    final useCustomDate = useState(false);
    final selectedDate = useState(clock().add(const Duration(days: 30)));
    final selectedTargetGroup = useState('指定會員');
    final saving = useState(false);

    final allTags = useState<List<CustomerTag>>([]);
    final selectedTagIds = useState<Set<String>>({});
    final tagCustomers = useState<List<Customer>>([]);
    final tagLoading = useState(false);
    final tagToggle = useMemoized(
      () => TagAudienceToggle<Customer>(
        fetch: (tagId) =>
            ref.read(customerRepositoryProvider).listAllCustomersWithTag(tagId),
        setSelected: (v) => selectedTagIds.value = v,
        setCustomers: (v) => tagCustomers.value = v,
        setLoading: (v) => tagLoading.value = v,
        onError: (e) {
          if (!context.mounted) return;
          FloatingToast.error(
            context,
            errorText(e, defaults: ref.read(defaultErrorTextProvider)),
          );
        },
      ),
    );

    final selectedUsers = useState<List<Map<String, String>>>(() {
      if (preselectedUser != null) {
        return [
          {'name': preselectedUser!.name, 'id': preselectedUser!.id},
        ];
      }
      return <Map<String, String>>[];
    }());

    CouponFormModel formModel() {
      final pb.TargetType targetType;
      if (selectedTargetGroup.value == '消費過會員') {
        targetType = pb.TargetType.TARGET_TYPE_MEMBER;
      } else if (selectedTargetGroup.value == '指定會員' ||
          selectedTargetGroup.value == 'TAG 標籤') {
        targetType = pb.TargetType.TARGET_TYPE_DESIGNATED;
      } else {
        targetType = pb.TargetType.TARGET_TYPE_ALL;
      }
      final selectedBuyers = selectedTargetGroup.value == 'TAG 標籤'
          ? tagCustomers.value
                .map((customer) => customer.id)
                .where((id) => id.isNotEmpty && id != '0')
                .toList()
          : selectedUsers.value
                .map((user) => user['id'] ?? '')
                .where((id) => id.isNotEmpty)
                .toList();
      final List<String> designatedBuyerIds;
      if (targetType == pb.TargetType.TARGET_TYPE_DESIGNATED) {
        designatedBuyerIds = selectedBuyers;
      } else {
        designatedBuyerIds = const <String>[];
      }
      return CouponFormModel(
        title: nameCtrl.text,
        discountType: discountType.value,
        discountValue: discountCtrl.text,
        thresholdAmount: thresholdCtrl.text,
        maxDiscountAmount: maxDiscountCtrl.text,
        targetType: targetType,
        startTime: clock(),
        endDate: selectedDate.value,
        hasEndDate: selectedDays.value != null || useCustomDate.value,
        designatedBuyerIds: designatedBuyerIds,
      );
    }

    useListenable(nameCtrl);
    useListenable(discountCtrl);
    useListenable(thresholdCtrl);
    useListenable(maxDiscountCtrl);

    Future<void> onSubmit() async {
      final form = formModel();
      if (saving.value || !form.isValid) return;
      saving.value = true;
      try {
        final notifier = ref.read(couponListControllerProvider.notifier);
        await notifier.create(form.toCampaignInput());
        if (!context.mounted) return;

        if (selectedUsers.value.isEmpty) {
          FloatingToast.success(context, '已建立優惠券');
        } else {
          FloatingToast.success(
            context,
            '已發送給 ${selectedUsers.value.length} 位顧客',
          );
        }
        context.pop('created');
      } catch (e) {
        if (!context.mounted) return;
        FloatingToast.error(
          context,
          errorText(e, defaults: ref.read(defaultErrorTextProvider)),
        );
      } finally {
        saving.value = false;
      }
    }

    Future<void> onPickUsers() async {
      final picked = await showCouponCustomerPicker(
        context,
        excludedIds: {for (final u in selectedUsers.value) u['id'] ?? ''},
      );
      if (picked == null || picked.isEmpty || !context.mounted) return;
      selectedUsers.value = [
        ...selectedUsers.value,
        for (final c in picked)
          {'name': c.displayName(context.uiLocale, context.l10n), 'id': c.id},
      ];
    }

    const themeColor = AppColors.primary;
    const bgColor = AppColors.bgPrimary;
    final bottomPad = MediaQuery.of(context).padding.bottom;
    final form = formModel();

    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle.dark,
      child: Scaffold(
        backgroundColor: bgColor,
        body: Column(
          children: [
            CouponTopBar(title: '新增優惠券', onBack: () => context.pop()),

            Expanded(
              child: SingleChildScrollView(
                padding: EdgeInsets.all(16.w),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    CouponPreviewCard(
                      nameCtrl: nameCtrl,
                      discountCtrl: discountCtrl,
                      minPurchaseCtrl: thresholdCtrl,
                      discountRule: discountType.value,
                      noExpiry: false,
                      hasExpiry:
                          selectedDays.value != null || useCustomDate.value,
                      validUntil: selectedDate.value,
                    ),
                    SizedBox(height: 16.h),

                    _AddCouponFormCard(
                      nameCtrl: nameCtrl,
                      discountCtrl: discountCtrl,
                      thresholdCtrl: thresholdCtrl,
                      maxDiscountCtrl: maxDiscountCtrl,
                      maxDiscountErrorText: couponFormErrorText(
                        context,
                        form.maxDiscountError,
                      ),
                      discountErrorText: couponFormErrorText(
                        context,
                        form.discountError,
                      ),
                      discountType: discountType.value,
                      onDiscountTypeChanged: (v) => discountType.value = v,
                    ),
                    SizedBox(height: 16.h),

                    _ValidityCard(
                      clock: clock,
                      selectedDays: selectedDays.value,
                      useCustomDate: useCustomDate.value,
                      selectedDate: selectedDate.value,
                      onDaysSelected: (days) {
                        selectedDays.value = days;
                        useCustomDate.value = false;
                        selectedDate.value = clock().add(Duration(days: days));
                      },
                      onCustomDateChanged: (v) {
                        useCustomDate.value = v;
                        if (v) selectedDays.value = null;
                      },
                      onDateSelected: (d) {
                        selectedDate.value = d;
                        useCustomDate.value = true;
                        selectedDays.value = null;
                      },
                    ),
                    SizedBox(height: 16.h),

                    _TargetGroupCard(
                      selectedGroup: selectedTargetGroup.value,
                      onGroupChanged: (v) => selectedTargetGroup.value = v,
                    ),
                    SizedBox(height: 16.h),

                    if (selectedTargetGroup.value == '指定會員')
                      _SpecifyUserSection(
                        selectedUsers: selectedUsers.value,
                        onPickUsers: onPickUsers,
                        onRemoveUser: (i) {
                          final list = [...selectedUsers.value];
                          list.removeAt(i);
                          selectedUsers.value = list;
                        },
                      ),
                    if (selectedTargetGroup.value == 'TAG 標籤')
                      CouponTagSelectionCard(
                        allTags: allTags.value,
                        selectedTagIds: selectedTagIds.value,
                        matchedCustomers: tagCustomers.value,
                        isLoading: tagLoading.value,
                        onLoadTags: () async {
                          if (allTags.value.isNotEmpty) return;
                          tagLoading.value = true;
                          try {
                            allTags.value = await ref
                                .read(customerRepositoryProvider)
                                .listTags();
                          } catch (e) {
                            if (context.mounted) {
                              FloatingToast.error(
                                context,
                                errorText(
                                  e,
                                  defaults: ref.read(defaultErrorTextProvider),
                                ),
                              );
                            }
                          }
                          tagLoading.value = false;
                        },
                        onTagToggled: (tagId) =>
                            tagToggle.toggle(tagId, selectedTagIds.value),
                        onRemoveCustomer: (idx) {
                          final list = [...tagCustomers.value];
                          list.removeAt(idx);
                          tagCustomers.value = list;
                        },
                      ),
                    SizedBox(height: 24.h),
                  ],
                ),
              ),
            ),

            Container(
              padding: EdgeInsets.only(
                left: 16.w,
                right: 16.w,
                top: 12.h,
                bottom: bottomPad + 12,
              ),
              color: bgColor,
              child: SizedBox(
                width: double.infinity,
                height: 48.h,
                child: ElevatedButton(
                  onPressed: (saving.value || !form.isValid) ? null : onSubmit,
                  style: ElevatedButton.styleFrom(
                    backgroundColor: themeColor,
                    disabledBackgroundColor: AppColors.gray300,
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(12.r),
                    ),
                  ),
                  child: saving.value
                      ? SizedBox(
                          width: 24.w,
                          height: 24.h,
                          child: CircularProgressIndicator(
                            strokeWidth: 2,
                            color: AppColors.bgCard,
                          ),
                        )
                      : HkButtonLabel(
                          '發放優惠券',
                          style: TextStyle(
                            fontSize: 16.sp,
                            fontWeight: FontWeight.w700,
                            color: AppColors.bgCard,
                          ),
                        ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AddCouponFormCard extends StatelessWidget {
  const _AddCouponFormCard({
    required this.nameCtrl,
    required this.discountCtrl,
    required this.thresholdCtrl,
    required this.maxDiscountCtrl,
    required this.maxDiscountErrorText,
    required this.discountErrorText,
    required this.discountType,
    required this.onDiscountTypeChanged,
  });

  final TextEditingController nameCtrl;
  final TextEditingController discountCtrl;
  final TextEditingController thresholdCtrl;
  final TextEditingController maxDiscountCtrl;
  final String? maxDiscountErrorText;
  final String? discountErrorText;
  final pb.DiscountType discountType;
  final ValueChanged<pb.DiscountType> onDiscountTypeChanged;

  @override
  Widget build(BuildContext context) {
    const textColor = AppColors.textPrimary;

    const inputHeight = 40.0;

    return CouponSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '優惠卷名稱',
            style: TextStyle(
              fontSize: 18.sp,
              fontWeight: FontWeight.w700,
              color: textColor,
            ),
          ),
          SizedBox(height: 8.h),
          SizedBox(
            height: inputHeight,
            child: TextField(
              controller: nameCtrl,
              style: TextStyle(color: textColor, fontSize: 14.sp),
              decoration: _inputDecor('填寫優惠卷名稱'),
            ),
          ),
          SizedBox(height: 20.h),

          Text(
            '折扣方式',
            style: TextStyle(
              fontSize: 18.sp,
              fontWeight: FontWeight.w700,
              color: textColor,
            ),
          ),
          SizedBox(height: 8.h),
          Row(
            children: [
              _RuleBtn(
                label:
                    pb.DiscountType.DISCOUNT_TYPE_CASH.uiText(
                      context.uiLocale,
                    ) ??
                    commonUnknown(context.uiLocale),
                icon: '\$',
                isSelected: discountType == pb.DiscountType.DISCOUNT_TYPE_CASH,
                onTap: () =>
                    onDiscountTypeChanged(pb.DiscountType.DISCOUNT_TYPE_CASH),
              ),
              SizedBox(width: 12.w),
              _RuleBtn(
                label:
                    pb.DiscountType.DISCOUNT_TYPE_PERCENT.uiText(
                      context.uiLocale,
                    ) ??
                    commonUnknown(context.uiLocale),
                icon: '%',
                isSelected:
                    discountType == pb.DiscountType.DISCOUNT_TYPE_PERCENT,
                onTap: () => onDiscountTypeChanged(
                  pb.DiscountType.DISCOUNT_TYPE_PERCENT,
                ),
              ),
            ],
          ),
          SizedBox(height: 20.h),

          Text(
            discountType.uiText(context.uiLocale) ??
                commonUnknown(context.uiLocale),
            style: TextStyle(
              fontSize: 18.sp,
              fontWeight: FontWeight.w700,
              color: textColor,
            ),
          ),
          SizedBox(height: 8.h),
          TextField(
            controller: discountCtrl,
            keyboardType: TextInputType.number,
            inputFormatters: [FilteringTextInputFormatter.digitsOnly],
            style: TextStyle(color: textColor, fontSize: 14.sp),
            decoration: _inputDecor(
              _couponDiscountHint(
                context,
                discountType == pb.DiscountType.DISCOUNT_TYPE_PERCENT,
              ),
              suffix: discountType == pb.DiscountType.DISCOUNT_TYPE_PERCENT
                  ? '%'
                  : null,
              errorText: discountErrorText,
            ),
          ),
          if (discountType == pb.DiscountType.DISCOUNT_TYPE_PERCENT) ...[
            SizedBox(height: 20.h),
            CouponMaxDiscountField(
              controller: maxDiscountCtrl,
              errorText: maxDiscountErrorText,
            ),
          ],
          SizedBox(height: 20.h),

          Text(
            '最低消費門檻',
            style: TextStyle(
              fontSize: 18.sp,
              fontWeight: FontWeight.w700,
              color: textColor,
            ),
          ),
          SizedBox(height: 8.h),
          SizedBox(
            height: inputHeight,
            child: TextField(
              controller: thresholdCtrl,
              keyboardType: TextInputType.number,
              inputFormatters: [FilteringTextInputFormatter.digitsOnly],
              style: TextStyle(color: textColor, fontSize: 14.sp),
              decoration: _inputDecor('NT\$'),
            ),
          ),
        ],
      ),
    );
  }

  static InputDecoration _inputDecor(
    String hint, {
    String? suffix,
    String? errorText,
  }) {
    return InputDecoration(
      hintText: hint,
      suffixText: suffix,
      errorText: errorText,
      hintStyle: TextStyle(color: AppColors.textSecondary, fontSize: 14.sp),
      filled: true,
      fillColor: AppColors.bgCard,
      contentPadding: EdgeInsets.symmetric(horizontal: 12.w),
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12.r),
        borderSide: const BorderSide(color: AppColors.cardBorder),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12.r),
        borderSide: const BorderSide(color: AppColors.cardBorder),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12.r),
        borderSide: const BorderSide(color: AppColors.primary),
      ),
    );
  }
}

String _couponDiscountHint(BuildContext context, bool isPercent) =>
    isPercent ? context.l10n.couponPercentDiscountExample : 'NT\$';

class _RuleBtn extends StatelessWidget {
  const _RuleBtn({
    required this.label,
    required this.icon,
    required this.isSelected,
    required this.onTap,
  });
  final String label;
  final String icon;
  final bool isSelected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    const primaryGreen = AppColors.primary;
    const textColor = AppColors.textPrimary;
    return Expanded(
      child: GestureDetector(
        onTap: onTap,
        child: Container(
          height: 40.h,
          decoration: BoxDecoration(
            color: isSelected ? primaryGreen : AppColors.bgCard,
            borderRadius: BorderRadius.circular(12.r),
            border: Border.all(
              color: isSelected ? primaryGreen : AppColors.cardBorder,
            ),
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Text(
                icon,
                style: TextStyle(
                  fontSize: 14.sp,
                  fontWeight: FontWeight.w700,
                  color: isSelected ? AppColors.bgCard : textColor,
                ),
              ),
              SizedBox(width: 4.w),
              Text(
                label,
                style: TextStyle(
                  fontSize: 14.sp,
                  fontWeight: isSelected ? FontWeight.w700 : FontWeight.normal,
                  color: isSelected ? AppColors.bgCard : textColor,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ValidityCard extends StatelessWidget {
  const _ValidityCard({
    required this.clock,
    required this.selectedDays,
    required this.useCustomDate,
    required this.selectedDate,
    required this.onDaysSelected,
    required this.onCustomDateChanged,
    required this.onDateSelected,
  });

  final DateTime Function() clock;
  final int? selectedDays;
  final bool useCustomDate;
  final DateTime selectedDate;
  final ValueChanged<int> onDaysSelected;
  final ValueChanged<bool> onCustomDateChanged;
  final ValueChanged<DateTime> onDateSelected;

  @override
  Widget build(BuildContext context) {
    const textColor = AppColors.textPrimary;
    const themeColor = AppColors.primary;

    return CouponSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '有效期限',
            style: TextStyle(
              fontSize: 18.sp,
              fontWeight: FontWeight.w700,
              color: textColor,
            ),
          ),
          SizedBox(height: 12.h),
          Row(
            children: [7, 15, 30, 60].map((days) {
              final isSelected = selectedDays == days;
              return Expanded(
                child: Padding(
                  padding: EdgeInsets.only(right: days == 60 ? 0 : 8),
                  child: GestureDetector(
                    onTap: () => onDaysSelected(days),
                    child: Container(
                      height: 36.h,
                      decoration: BoxDecoration(
                        color: isSelected ? themeColor : AppColors.bgCard,
                        borderRadius: BorderRadius.circular(12.r),
                        border: Border.all(
                          color: isSelected ? themeColor : AppColors.cardBorder,
                        ),
                      ),
                      child: Center(
                        child: Text(
                          '$days天',
                          style: TextStyle(
                            fontSize: 14.sp,
                            color: isSelected ? AppColors.bgCard : textColor,
                            fontWeight: isSelected
                                ? FontWeight.w700
                                : FontWeight.normal,
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              );
            }).toList(),
          ),
          SizedBox(height: 12.h),
          GestureDetector(
            onTap: () => onCustomDateChanged(!useCustomDate),
            child: Row(
              children: [
                Container(
                  width: 20.w,
                  height: 20.h,
                  decoration: BoxDecoration(
                    color: useCustomDate ? themeColor : AppColors.bgCard,
                    borderRadius: BorderRadius.circular(6.r),
                    border: Border.all(
                      color: useCustomDate
                          ? themeColor
                          : AppColors.textSecondary,
                    ),
                  ),
                  child: useCustomDate
                      ? Icon(
                          AppIcons.check,
                          size: 14.sp,
                          color: AppIconColors.onBrand,
                        )
                      : null,
                ),
                SizedBox(width: 8.w),
                Text(
                  useCustomDate
                      ? '指定日期: ${selectedDate.year}/${selectedDate.month.toString().padLeft(2, '0')}/${selectedDate.day.toString().padLeft(2, '0')}'
                      : '指定日期',
                  style: TextStyle(fontSize: 14.sp, color: textColor),
                ),
              ],
            ),
          ),
          if (useCustomDate) ...[
            SizedBox(height: 8.h),
            CalendarDatePicker(
              initialDate: selectedDate,
              firstDate: clock(),
              lastDate: clock().add(const Duration(days: 730)),
              onDateChanged: onDateSelected,
            ),
          ],
        ],
      ),
    );
  }
}

class _TargetGroupCard extends StatelessWidget {
  const _TargetGroupCard({
    required this.selectedGroup,
    required this.onGroupChanged,
  });

  final String selectedGroup;
  final ValueChanged<String> onGroupChanged;

  @override
  Widget build(BuildContext context) {
    const textColor = AppColors.textPrimary;
    final groups = ['全部會員', '消費過會員', '指定會員', 'TAG 標籤'];

    return CouponSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '目標用戶群',
            style: TextStyle(
              fontSize: 18.sp,
              fontWeight: FontWeight.w700,
              color: textColor,
            ),
          ),
          SizedBox(height: 12.h),
          AppDropdown(
            items: groups,
            selectedItem: selectedGroup,
            onSelected: onGroupChanged,
            showSearch: false,
            child: Container(
              height: 44.h,
              padding: EdgeInsets.symmetric(horizontal: 16.w),
              decoration: BoxDecoration(
                color: AppColors.bgCard,
                borderRadius: BorderRadius.circular(12.r),
                border: Border.all(color: AppColors.cardBorder),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      selectedGroup,
                      style: TextStyle(
                        fontSize: 14.sp,
                        color: textColor,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                  Icon(
                    AppIcons.keyboardArrowDown,
                    size: 18.sp,
                    color: AppIconColors.defaultColor,
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _SpecifyUserSection extends StatelessWidget {
  const _SpecifyUserSection({
    required this.selectedUsers,
    required this.onPickUsers,
    required this.onRemoveUser,
  });

  final List<Map<String, String>> selectedUsers;
  final VoidCallback onPickUsers;
  final ValueChanged<int> onRemoveUser;

  @override
  Widget build(BuildContext context) {
    const textColor = AppColors.textPrimary;
    const themeColor = AppColors.primary;

    return CouponSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '指定用戶',
            style: TextStyle(
              fontSize: 18.sp,
              fontWeight: FontWeight.w700,
              color: textColor,
            ),
          ),
          SizedBox(height: 12.h),
          GestureDetector(
            key: const ValueKey('coupon-pick-customers'),
            onTap: onPickUsers,
            child: Container(
              height: 40.h,
              padding: EdgeInsets.symmetric(horizontal: 12.w),
              decoration: BoxDecoration(
                color: AppColors.bgCard,
                borderRadius: BorderRadius.circular(12.r),
                border: Border.all(color: AppColors.cardBorder),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    AppIcons.personAddOutlined,
                    size: 18.sp,
                    color: themeColor,
                  ),
                  SizedBox(width: 4.w),
                  Text(
                    context.l10n.couponPickFromCustomers,
                    style: TextStyle(fontSize: 14.sp, color: themeColor),
                  ),
                ],
              ),
            ),
          ),
          CouponSelectedUsersList(users: selectedUsers, onRemove: onRemoveUser),
        ],
      ),
    );
  }
}
