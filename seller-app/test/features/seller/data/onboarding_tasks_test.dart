import 'package:flutter_test/flutter_test.dart';
import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.pb.dart';
import 'package:hawkr_seller/features/seller/data/onboarding_tasks.dart';
import 'package:hawkr_seller/shared/widgets/hk_status_badge.dart';
import 'package:hawkr_ui_text/hawkr_ui_text.dart';

import '../../../support/my_store_fixtures.dart';
import '../../../support/onboarding_fixtures.dart';

const _profile = OnboardingTaskId.ONBOARDING_TASK_ID_PROFILE;
const _review = OnboardingTaskId.ONBOARDING_TASK_ID_PLATFORM_REVIEW;
const _payment = OnboardingTaskId.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT;
const _shippingFee = OnboardingTaskId.ONBOARDING_TASK_ID_SHIPPING_FEE;
const _completed = OnboardingTaskState.ONBOARDING_TASK_STATE_COMPLETED;
const _actionRequired =
    OnboardingTaskState.ONBOARDING_TASK_STATE_ACTION_REQUIRED;
const _inProgress = OnboardingTaskState.ONBOARDING_TASK_STATE_IN_PROGRESS;
const _locked = OnboardingTaskState.ONBOARDING_TASK_STATE_LOCKED;
const _unknown = OnboardingTaskState.ONBOARDING_TASK_STATE_UNKNOWN;

OnboardingStep _task(List<OnboardingStep> tasks, String id) =>
    tasks.singleWhere((task) => task.id == id);

List<String> _ids(List<OnboardingStep> tasks, OnboardingTaskGroup group) => [
  for (final task in tasks)
    if (task.group == group) task.id,
];

List<OnboardingStep> _required(GetMyOnboardingResponse? summary) =>
    buildOnboardingSteps(
      l: UiLocale.zhTW,
      my: myStore(publicListing: publicListingMissing()),
      summary: summary,
    ).where((step) => step.group == OnboardingTaskGroup.beforePublish).toList();

void main() {
  group('公開前必須只由伺服器的開通摘要推導', () {
    test('順序、標題與狀態句取自摘要，說明取自目錄', () {
      final steps = _required(
        onboardingSummary([
          serverTask(
            _profile,
            _actionRequired,
            action: OnboardingAction.ONBOARDING_ACTION_EDIT_PROFILE,
            title: '商店資料',
            status: '缺少：logo',
          ),
          serverTask(_review, _inProgress, title: '平台審核', status: '審核中'),
          serverTask(_payment, _locked, title: '收款帳戶', status: '審核通過後開放'),
        ]),
      );
      expect(
        [for (final step in steps) step.id],
        [
          requiredStepId(_profile),
          requiredStepId(_review),
          requiredStepId(_payment),
        ],
      );
      expect([for (final step in steps) step.title], ['商店資料', '平台審核', '收款帳戶']);
      expect(
        [for (final step in steps) step.statusLabel],
        ['缺少：logo', '審核中', '審核通過後開放'],
      );
      expect(
        [for (final step in steps) step.description],
        [
          _profile.description(UiLocale.zhTW),
          _review.description(UiLocale.zhTW),
          _payment.description(UiLocale.zhTW),
        ],
      );
      expect(steps.every((step) => step.description != null), isTrue);
    });

    test('completed and locked depend only on state', () {
      final steps = _required(
        onboardingSummary([
          serverTask(_profile, _completed),
          serverTask(_review, _actionRequired),
          serverTask(_payment, _locked),
        ]),
      );
      expect([for (final step in steps) step.completed], [true, false, false]);
      expect([for (final step in steps) step.locked], [false, false, true]);
      expect(steps.first.tone, HkStatusTone.success);
      expect(steps.last.tone, HkStatusTone.neutral);
    });

    test('UNKNOWN stays incomplete and unlocked', () {
      final steps = _required(
        onboardingSummary([
          serverTask(_profile, _unknown),
          serverTask(_review, _unknown),
          serverTask(_payment, _unknown),
        ]),
      );
      expect(steps, hasLength(3));
      expect(steps.any((step) => step.completed), isFalse);
      expect(steps.any((step) => step.locked), isFalse);
    });

    test(
      'no summary means no required tasks; local store data does not fill them',
      () {
        expect(_required(null), isEmpty);
        final tasks = buildOnboardingSteps(
          l: UiLocale.zhTW,
          my: myStore(
            publicListing: publicListingMissing([
              SellerRequirement.SELLER_REQUIREMENT_ONBOARDING_COMPLETE,
              SellerRequirement.SELLER_REQUIREMENT_NOT_SUSPENDED,
            ]),
          ),
        );
        expect(_ids(tasks, OnboardingTaskGroup.beforePublish), isEmpty);
      },
    );

    test(
      'UNSPECIFIED is skipped and empty server copy uses the unknown label',
      () {
        final tasks = _required(
          onboardingSummary([
            serverTask(
              OnboardingTaskId.ONBOARDING_TASK_ID_UNSPECIFIED,
              _completed,
            ),
            serverTask(_review, _completed),
          ]),
        );
        expect([for (final step in tasks) step.id], [requiredStepId(_review)]);

        final emptyCopy = _required(
          onboardingSummary([
            OnboardingTask(id: _review, state: _actionRequired),
          ]),
        ).single;
        expect(emptyCopy.title, commonUnknown(UiLocale.zhTW));
        expect(emptyCopy.statusLabel, commonUnknown(UiLocale.zhTW));
      },
    );

    test('store restrictions are not synthesized as onboarding rows', () {
      final tasks = buildOnboardingSteps(
        l: UiLocale.zhTW,
        my: myStore(
          publicListing: publicListingMissing([
            SellerRequirement.SELLER_REQUIREMENT_NOT_SUSPENDED,
            SellerRequirement.SELLER_REQUIREMENT_STORE_ACTIVE,
            SellerRequirement.SELLER_REQUIREMENT_NOT_PENDING_DELETION,
          ]),
        ),
        summary: completedSummary(),
      );
      expect(_ids(tasks, OnboardingTaskGroup.beforePublish), [
        requiredStepId(_profile),
        requiredStepId(_review),
        requiredStepId(_payment),
      ]);
    });

    test('action targets follow the server action, including shipping fee', () {
      final targets = {
        OnboardingAction.ONBOARDING_ACTION_EDIT_PROFILE:
            OnboardingStepTarget.editProfile,
        OnboardingAction.ONBOARDING_ACTION_SUBMIT_CERTIFICATION:
            OnboardingStepTarget.certification,
        OnboardingAction.ONBOARDING_ACTION_START_PAYMENT_ONBOARDING:
            OnboardingStepTarget.certification,
        OnboardingAction.ONBOARDING_ACTION_CONTACT_SUPPORT:
            OnboardingStepTarget.support,
        OnboardingAction.ONBOARDING_ACTION_EDIT_SHIPPING_FEE:
            OnboardingStepTarget.shippingFee,
      };
      for (final entry in targets.entries) {
        final step = _required(
          onboardingSummary([
            serverTask(_review, _actionRequired, action: entry.key),
          ]),
        ).single;
        expect(step.target, entry.value, reason: '${entry.key}');
        expect(
          step.cta,
          entry.key.button(UiLocale.zhTW),
          reason: '${entry.key}',
        );
        expect(step.cta, isNotNull, reason: '${entry.key}');
      }
      for (final action in [
        OnboardingAction.ONBOARDING_ACTION_NONE,
        OnboardingAction.ONBOARDING_ACTION_UNSPECIFIED,
      ]) {
        final step = _required(
          onboardingSummary([serverTask(_review, _completed, action: action)]),
        ).single;
        expect(step.target, OnboardingStepTarget.none);
        expect(step.cta, isNull);
      }
    });

    test('completed task has no action', () {
      final step = _required(
        onboardingSummary([serverTask(_review, _completed)]),
      ).single;
      expect(step.cta, isNull);
    });

    test('EDIT_SHIPPING_FEE maps to the fee settings target', () {
      final step = _required(
        onboardingSummary([
          serverTask(
            _shippingFee,
            _actionRequired,
            action: OnboardingAction.ONBOARDING_ACTION_EDIT_SHIPPING_FEE,
            title: '運費設定',
            status: '尚未設定運費',
          ),
        ]),
      ).single;
      expect(step.target, OnboardingStepTarget.shippingFee);
      expect(step.title, '運費設定');
      expect(step.statusLabel, '尚未設定運費');
    });
  });

  group('建議完成', () {
    test('recommended task order contains product and description only', () {
      final tasks = buildOnboardingSteps(l: UiLocale.zhTW, my: myStore());
      expect(_ids(tasks, OnboardingTaskGroup.recommended), [
        productStepId,
        descriptionStepId,
      ]);
    });

    test('product and description completion use their own data', () {
      final empty = buildOnboardingSteps(
        l: UiLocale.zhTW,
        my: myStore(),
        productCount: 0,
      );
      expect(_task(empty, productStepId).completed, isFalse);
      expect(_task(empty, descriptionStepId).completed, isFalse);

      final filled = buildOnboardingSteps(
        l: UiLocale.zhTW,
        my: myStore(description: '產地直送'),
        productCount: 2,
      );
      expect(_task(filled, productStepId).completed, isTrue);
      expect(_task(filled, productStepId).statusLabel, '已上架');
      expect(_task(filled, descriptionStepId).completed, isTrue);
      expect(_task(filled, descriptionStepId).statusLabel, '已完成');
    });

    test('unavailable product count is treated as no products', () {
      final tasks = buildOnboardingSteps(
        l: UiLocale.zhTW,
        my: myStore(),
        productCount: null,
      );
      expect(_task(tasks, productStepId).completed, isFalse);
    });
  });
}
