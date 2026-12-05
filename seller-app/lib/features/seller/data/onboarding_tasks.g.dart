// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'onboarding_tasks.dart';

// **************************************************************************
// RiverpodGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// ignore_for_file: type=lint, type=warning

@ProviderFor(onboardingInputs)
final onboardingInputsProvider = OnboardingInputsProvider._();

final class OnboardingInputsProvider
    extends
        $FunctionalProvider<
          AsyncValue<OnboardingInputs>,
          OnboardingInputs,
          FutureOr<OnboardingInputs>
        >
    with $FutureModifier<OnboardingInputs>, $FutureProvider<OnboardingInputs> {
  OnboardingInputsProvider._()
    : super(
        from: null,
        argument: null,
        retry: null,
        name: r'onboardingInputsProvider',
        isAutoDispose: true,
        dependencies: null,
        $allTransitiveDependencies: null,
      );

  @override
  String debugGetCreateSourceHash() => _$onboardingInputsHash();

  @$internal
  @override
  $FutureProviderElement<OnboardingInputs> $createElement(
    $ProviderPointer pointer,
  ) => $FutureProviderElement(pointer);

  @override
  FutureOr<OnboardingInputs> create(Ref ref) {
    return onboardingInputs(ref);
  }
}

String _$onboardingInputsHash() => r'2b2926979acd9a6fbe13dd5a6e9643de192f1d77';
