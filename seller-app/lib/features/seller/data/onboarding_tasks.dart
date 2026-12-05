import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.pb.dart';
import 'package:hawkr_ui_text/hawkr_ui_text.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';

import '../../../core/session/my_store.dart';
import '../../../shared/widgets/hk_status_badge.dart';
import '../../product/data/product_repository.dart';
import 'current_store.dart';

part 'onboarding_tasks.g.dart';

enum OnboardingTaskGroup {
  beforePublish('公開前必須'),
  recommended('建議完成');

  const OnboardingTaskGroup(this.label);

  final String label;
}

enum OnboardingStepTarget {
  none,
  editProfile,
  certification,
  support,
  shippingFee,
  product,
}

const productStepId = 'product';
const descriptionStepId = 'description';

String requiredStepId(OnboardingTaskId id) => 'required_${id.value}';

final class OnboardingStep {
  const OnboardingStep({
    required this.id,
    required this.group,
    required this.title,
    required this.statusLabel,
    required this.completed,
    this.description,
    this.cta,
    this.target = OnboardingStepTarget.none,
    this.locked = false,
  });

  final String id;
  final OnboardingTaskGroup group;
  final String title;
  final String? description;
  final String statusLabel;
  final bool completed;
  final String? cta;
  final OnboardingStepTarget target;
  final bool locked;

  HkStatusTone get tone =>
      completed ? HkStatusTone.success : HkStatusTone.neutral;
}

final class OnboardingInputs {
  const OnboardingInputs({this.productCount});

  final int? productCount;
}

OnboardingStepTarget _targetOf(OnboardingAction action) => switch (action) {
  OnboardingAction.ONBOARDING_ACTION_EDIT_PROFILE =>
    OnboardingStepTarget.editProfile,
  OnboardingAction.ONBOARDING_ACTION_SUBMIT_CERTIFICATION ||
  OnboardingAction.ONBOARDING_ACTION_START_PAYMENT_ONBOARDING =>
    OnboardingStepTarget.certification,
  OnboardingAction.ONBOARDING_ACTION_CONTACT_SUPPORT =>
    OnboardingStepTarget.support,
  OnboardingAction.ONBOARDING_ACTION_EDIT_SHIPPING_FEE =>
    OnboardingStepTarget.shippingFee,
  _ => OnboardingStepTarget.none,
};

String _textOrUnknown(String text, UiLocale l) =>
    text.isEmpty ? commonUnknown(l) : text;

OnboardingStep? _requiredStep(UiLocale l, OnboardingTask task) {
  if (task.id == OnboardingTaskId.ONBOARDING_TASK_ID_UNSPECIFIED) return null;
  final cta = task.action.button(l);
  final target = cta == null
      ? OnboardingStepTarget.none
      : _targetOf(task.action);
  return OnboardingStep(
    id: requiredStepId(task.id),
    group: OnboardingTaskGroup.beforePublish,
    title: _textOrUnknown(task.title.message, l),
    description: task.id.description(l),
    statusLabel: _textOrUnknown(task.status.message, l),
    completed:
        task.state == OnboardingTaskState.ONBOARDING_TASK_STATE_COMPLETED,
    locked: task.state == OnboardingTaskState.ONBOARDING_TASK_STATE_LOCKED,
    cta: target == OnboardingStepTarget.none ? null : cta,
    target: target,
  );
}

List<OnboardingStep> buildOnboardingSteps({
  required UiLocale l,
  required MyStore? my,
  GetMyOnboardingResponse? summary,
  int? productCount,
}) {
  final tasks = <OnboardingStep>[
    for (final task in summary?.tasks ?? const <OnboardingTask>[])
      ?_requiredStep(l, task),
  ];

  final productsDone = (productCount ?? 0) > 0;
  final hasDescription = my?.description != null;

  tasks.addAll([
    OnboardingStep(
      id: productStepId,
      group: OnboardingTaskGroup.recommended,
      title: '上架商品',
      description: '建立第一個可購買商品。',
      target: OnboardingStepTarget.product,
      cta: '新增商品',
      completed: productsDone,
      statusLabel: productsDone ? '已上架' : '待上架',
    ),
    OnboardingStep(
      id: descriptionStepId,
      group: OnboardingTaskGroup.recommended,
      title: '商店介紹',
      description: '說明你賣什麼、產地與品牌故事。',
      target: OnboardingStepTarget.editProfile,
      cta: '去設定',
      completed: hasDescription,
      statusLabel: hasDescription ? '已完成' : '待完成',
    ),
  ]);
  return tasks;
}

@riverpod
Future<OnboardingInputs> onboardingInputs(Ref ref) async {
  final storeId = ref.watch(sellerStoreIdProvider);
  final products = ref.read(productRepositoryProvider);

  int? productCount;
  if (storeId != null) {
    try {
      productCount = (await products.getSellerProducts(storeId)).length;
    } catch (_) {}
  }
  return OnboardingInputs(productCount: productCount);
}
