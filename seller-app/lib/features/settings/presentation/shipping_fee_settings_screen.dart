import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_hooks/flutter_hooks.dart';
import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.pb.dart';
import 'package:hawkr_api/submit.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:intl/intl.dart';

import '../../../l10n/l10n.dart';
import '../../../core/l10n/ui_locale.dart' show defaultErrorTextProvider;
import '../../../core/theme/app_colors.dart';
import '../../../core/theme/hk_tokens.dart';
import '../../../shared/widgets/hk_content_card.dart';
import '../../../shared/widgets/hk_page_section.dart';
import '../../seller/data/onboarding_summary.dart';
import '../data/shipping_fee_settings.dart';

String _latestComparisonText(
  AppLocalizations l10n,
  ShippingFeeSettings? latest,
) {
  if (latest == null) return l10n.shippingFeeSettingsLatestUnconfigured;
  final formatter = NumberFormat.decimalPattern(l10n.localeName);
  final flatFee = formatter.format(latest.flatFee.toInt());
  if (latest.hasFreeShippingThreshold()) {
    return l10n.shippingFeeSettingsLatestWithThreshold(
      flatFee,
      formatter.format(latest.freeShippingThreshold.toInt()),
      latest.handlingDays,
    );
  }
  return l10n.shippingFeeSettingsLatestWithoutThreshold(
    flatFee,
    latest.handlingDays,
  );
}

class ShippingFeeSettingsScreen extends HookConsumerWidget {
  const ShippingFeeSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final settingsRead = ref.watch(shippingFeeSettingsProvider);
    final defaults = ref.watch(defaultErrorTextProvider);
    final conflictMessage = context.l10n.shippingFeeSettingsVersionConflict;
    final flatFeeController = useTextEditingController();
    final thresholdController = useTextEditingController();
    final flatFee = useState('');
    final threshold = useState('');
    final handlingDays = useState('3');
    final etag = useState<String?>(null);
    final initialized = useState(false);
    final saving = useState(false);
    final fieldErrors = useState<Map<String, String>>({});
    final submitFailure = useState<String?>(null);
    final latestComparison = useState<String?>(null);

    useEffect(() {
      if (!settingsRead.hasValue || initialized.value) return null;
      final value = settingsRead.value;
      flatFee.value = value?.hasFlatFee() == true
          ? value!.flatFee.toString()
          : '';
      threshold.value = value?.hasFreeShippingThreshold() == true
          ? value!.freeShippingThreshold.toString()
          : '';
      flatFeeController.text = flatFee.value;
      thresholdController.text = threshold.value;
      handlingDays.value = value?.handlingDays.toString() ?? '3';
      etag.value = value?.etag;
      initialized.value = true;
      return null;
    }, [settingsRead, flatFeeController, thresholdController]);

    final parsedFee = int.tryParse(flatFee.value);
    final parsedThreshold = threshold.value.isEmpty
        ? null
        : int.tryParse(threshold.value);
    final canSave =
        !saving.value &&
        parsedFee != null &&
        parsedFee >= 0 &&
        (threshold.value.isEmpty ||
            (parsedThreshold != null &&
                parsedThreshold > 0 &&
                parsedFee > 0)) &&
        int.tryParse(handlingDays.value) != null;

    Future<void> save() async {
      if (!canSave) return;
      fieldErrors.value = {};
      submitFailure.value = null;
      latestComparison.value = null;
      saving.value = true;
      final request = ShippingFeeSettings(
        handlingDays: int.parse(handlingDays.value),
        etag: etag.value,
      );
      request.flatFee += parsedFee;
      if (parsedThreshold != null) {
        request.freeShippingThreshold += parsedThreshold;
      }
      try {
        final saved = await ref
            .read(shippingFeeGatewayProvider)
            .saveMyShippingFee(
              flatFee: parsedFee,
              freeShippingThreshold: parsedThreshold,
              handlingDays: request.handlingDays,
              etag: etag.value,
            );
        if (!context.mounted) return;
        etag.value = saved.etag;
        ref.invalidate(shippingFeeSettingsProvider);
        unawaited(ref.read(onboardingSummaryReaderProvider.notifier).refresh());
      } catch (error) {
        if (!context.mounted) return;
        switch (shippingFeeSubmitError(
          error,
          defaults: defaults,
          request: request,
        )) {
          case SubmitFields(:final fields, :final message):
            fieldErrors.value = fields;
            submitFailure.value = message;
          case SubmitMessage(:final message):
            submitFailure.value = message;
          case SubmitConflict():
            try {
              ref.invalidate(shippingFeeSettingsProvider);
              final latest = await ref.read(shippingFeeSettingsProvider.future);
              if (!context.mounted) return;
              latestComparison.value = _latestComparisonText(
                context.l10n,
                latest,
              );
              etag.value = latest?.etag;
            } catch (_) {
              if (!context.mounted) return;
              latestComparison.value = null;
              submitFailure.value = context.l10n.shippingFeeSettingsLoadFailed;
              return;
            }
            if (!context.mounted) return;
            submitFailure.value = conflictMessage;
        }
      } finally {
        if (context.mounted) saving.value = false;
      }
    }

    if (settingsRead.isLoading && !settingsRead.hasValue) {
      return Scaffold(
        appBar: AppBar(title: Text(context.l10n.shippingFeeSettingsTitle)),
        body: const Center(child: CircularProgressIndicator()),
      );
    }
    if (settingsRead.hasError && !settingsRead.hasValue) {
      return Scaffold(
        appBar: AppBar(title: Text(context.l10n.shippingFeeSettingsTitle)),
        body: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(context.l10n.shippingFeeSettingsLoadFailed),
              TextButton(
                onPressed: () => ref.invalidate(shippingFeeSettingsProvider),
                child: Text(context.l10n.shippingFeeSettingsRetry),
              ),
            ],
          ),
        ),
      );
    }

    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.shippingFeeSettingsTitle)),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(HkSpace.lg),
          children: [
            HkPageSection(
              title: context.l10n.shippingFeeSettingsTitle,
              child: HkContentCard(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    TextFormField(
                      key: const ValueKey('shipping-flat-fee'),
                      controller: flatFeeController,
                      onChanged: (value) => flatFee.value = value,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: context.l10n.shippingFeeSettingsFlatFee,
                        prefixText:
                            '${context.l10n.shippingFeeSettingsCurrency} ',
                        errorText: shippingFeeFieldMessage(
                          fieldErrors.value,
                          'settings.flat_fee',
                        ),
                      ),
                    ),
                    const SizedBox(height: HkSpace.lg),
                    TextFormField(
                      key: const ValueKey('shipping-threshold'),
                      controller: thresholdController,
                      onChanged: (value) => threshold.value = value,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                        labelText: context.l10n.shippingFeeSettingsThreshold,
                        prefixText:
                            '${context.l10n.shippingFeeSettingsCurrency} ',
                        helperText:
                            context.l10n.shippingFeeSettingsThresholdHelp,
                        errorText: shippingFeeFieldMessage(
                          fieldErrors.value,
                          'settings.free_shipping_threshold',
                        ),
                      ),
                    ),
                    const SizedBox(height: HkSpace.lg),
                    DropdownButtonFormField<String>(
                      key: const ValueKey('shipping-handling-days'),
                      initialValue: handlingDays.value,
                      decoration: InputDecoration(
                        labelText: context.l10n.shippingFeeSettingsHandlingDays,
                        helperText:
                            context.l10n.shippingFeeSettingsHandlingDaysHelp,
                        errorText: shippingFeeFieldMessage(
                          fieldErrors.value,
                          'settings.handling_days',
                        ),
                      ),
                      items: [
                        for (var days = 1; days <= 7; days++)
                          DropdownMenuItem(
                            value: '$days',
                            child: Text(
                              context.l10n.shippingFeeSettingsDays(days),
                            ),
                          ),
                      ],
                      onChanged: (value) {
                        if (value != null) handlingDays.value = value;
                      },
                    ),
                    if (latestComparison.value != null) ...[
                      const SizedBox(height: HkSpace.md),
                      Text(
                        latestComparison.value!,
                        key: const ValueKey('shipping-latest-comparison'),
                      ),
                    ],
                    if (submitFailure.value != null) ...[
                      const SizedBox(height: HkSpace.md),
                      Text(
                        submitFailure.value!,
                        key: const ValueKey('shipping-submit-error'),
                        style: const TextStyle(color: AppColors.error),
                      ),
                    ],
                    const SizedBox(height: HkSpace.lg),
                    FilledButton(
                      onPressed: canSave ? save : null,
                      child: saving.value
                          ? const CircularProgressIndicator()
                          : Text(context.l10n.shippingFeeSettingsSave),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
