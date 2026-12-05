import '../cart_typography.dart';
import 'package:hawkr_buyer/core/theme/app_colors.dart';
import 'package:hawkr_buyer/core/theme/hk_tokens.dart';
import 'package:hawkr_buyer/shared/icons/app_icon_colors.dart';
import 'package:hawkr_buyer/shared/icons/app_icons.dart';
import 'package:flutter/material.dart';
import '../../../../shared/widgets/hk_button_label.dart';

import '../../../../shared/widgets/location_icon.dart';
import '../../../address/data/address_model.dart';

class ReceiverAddressSection extends StatelessWidget {
  const ReceiverAddressSection({
    super.key,
    required this.selectedAddress,
    required this.userAddresses,
    required this.onShowAddressPicker,
    required this.onAddAddress,
  });

  final Address? selectedAddress;
  final List<Address> userAddresses;
  final VoidCallback onShowAddressPicker;
  final VoidCallback onAddAddress;

  @override
  Widget build(BuildContext context) {
    final addr = selectedAddress;
    return Container(
      margin: const EdgeInsets.symmetric(
        horizontal: HkSpace.lg,
        vertical: HkSpace.sm,
      ),
      padding: const EdgeInsets.all(HkSpace.lg),
      decoration: BoxDecoration(
        color: AppColors.bgCard,
        borderRadius: BorderRadius.circular(HkRadius.lg),
        border: Border.all(color: AppColors.cardBorder),
        boxShadow: HkShadows.card,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                AppIcons.localShippingOutlined,
                size: HkControl.icon,
                color: AppIconColors.defaultColor,
              ),
              const SizedBox(width: HkSpace.sm),
              Text('寄送方式', style: CartTypography.section),
            ],
          ),
          const SizedBox(height: HkSpace.md),
          if (userAddresses.isEmpty)
            _buildAddressRequiredCard()
          else ...[
            if (addr != null)
              _buildAddressCard(
                addr.fullAddress,
                addr.receiverName,
                addr.receiverPhone,
              ),
            _addAction('新增住址', onAddAddress),
          ],
        ],
      ),
    );
  }

  Widget _buildAddressRequiredCard() {
    return Semantics(
      button: true,
      label: '新增收貨地址',
      onTap: onAddAddress,
      child: ExcludeSemantics(
        child: Material(
          key: const ValueKey('cart-address-required'),
          color: AppColors.warningSoft,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(HkRadius.md),
            side: BorderSide(color: AppColors.warning.withValues(alpha: 0.42)),
          ),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: onAddAddress,
            child: Padding(
              padding: const EdgeInsets.all(HkSpace.md),
              child: Row(
                children: [
                  const SizedBox.square(
                    dimension: HkControl.minTap,
                    child: Center(
                      child: HawkrLocationIcon(
                        size: HkControl.icon,
                        color: AppIconColors.warningText,
                      ),
                    ),
                  ),
                  const SizedBox(width: HkSpace.sm),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('新增收貨地址', style: CartTypography.subtitle),
                      ],
                    ),
                  ),
                  const SizedBox(width: HkSpace.sm),
                  const Icon(
                    AppIcons.chevronRight,
                    size: HkControl.icon,
                    color: AppIconColors.warningText,
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildAddressCard(String address, String name, String phone) =>
      Container(
        margin: const EdgeInsets.only(top: HkSpace.sm),
        padding: const EdgeInsets.all(HkSpace.md),
        decoration: BoxDecoration(
          color: AppColors.bgCard,
          borderRadius: BorderRadius.circular(HkRadius.sm),
          border: Border.all(color: AppColors.borderInput),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            InkWell(
              onTap: onShowAddressPicker,
              borderRadius: BorderRadius.circular(HkRadius.sm),
              child: ConstrainedBox(
                constraints: const BoxConstraints(minHeight: HkControl.minTap),
                child: Row(
                  children: [
                    const HawkrLocationIcon(
                      size: HkControl.icon,
                      color: AppIconColors.active,
                    ),
                    const SizedBox(width: HkSpace.sm),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(address, style: CartTypography.body),
                          if (name.isNotEmpty || phone.isNotEmpty)
                            Text(
                              '$name  $phone',
                              style: CartTypography.supportMuted,
                            ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
            const SizedBox(height: HkSpace.sm),
            Align(
              alignment: Alignment.centerRight,
              child: OutlinedButton(
                key: const ValueKey('cart-edit-address'),
                style: OutlinedButton.styleFrom(
                  textStyle: CartTypography.button,
                ),
                onPressed: onShowAddressPicker,
                child: const HkButtonLabel('編輯地址'),
              ),
            ),
          ],
        ),
      );

  Widget _addAction(String label, VoidCallback onPressed) => TextButton.icon(
    onPressed: onPressed,
    icon: const Icon(AppIcons.addCircleOutline, size: HkControl.icon),
    label: HkButtonLabel(label),
    style: TextButton.styleFrom(
      alignment: Alignment.centerLeft,
      textStyle: CartTypography.button,
    ),
  );
}
