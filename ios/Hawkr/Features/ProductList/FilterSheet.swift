import HawkrDesign
import HawkrKit
import SwiftUI

struct FilterSheet: View {
  @Bindable var model: FilterModel
  let apply: () -> Void
  @Environment(\.dismiss) private var dismiss

  var body: some View {
    NavigationStack {
      Form {
        clearSection
        onSaleSection
        priceSection
        if !model.categoryRows.isEmpty {
          Section {
            ForEach(model.categoryRows) { row in
              categoryRow(row)
            }
          } header: {
            Text(.categoriesTitle)
              .foregroundStyle(Color.secondaryText)
          }
        }
      }
      .scrollDismissesKeyboard(.interactively)
      .navigationTitle(.listFilter)
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button(.commonCancel, systemImage: "xmark") {
            dismiss()
          }
        }
      }
      .safeAreaInset(edge: .bottom) {
        applyButton
      }
    }
    .task {
      await model.open()
    }
  }

  private var clearSection: some View {
    Section {
      Button {
        model.clear()
      } label: {
        Text(.filterClear)
          .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
          .contentShape(.rect)
      }
      .disabled(model.draft == FilterDraft())
    }
  }

  private var onSaleSection: some View {
    Section {
      Toggle(isOn: $model.draft.onSaleOnly) {
        HStack {
          Text(.filterOnSaleOnly)
          if let count = model.options?.onSaleCount {
            Text(count, format: .number)
              .foregroundStyle(Color.secondaryText)
          }
        }
      }
      .tint(.brand)
    }
  }

  private var priceSection: some View {
    Section {
      priceField(.filterMinPrice, text: $model.draft.minPrice)
      priceField(.filterMaxPrice, text: $model.draft.maxPrice)
    } header: {
      Text(.filterPrice)
        .foregroundStyle(Color.secondaryText)
    } footer: {
      priceFooter
    }
  }

  @ViewBuilder
  private var priceFooter: some View {
    switch model.priceError {
    case .unreadable:
      Label(.filterPriceUnreadable, systemImage: "exclamationmark.circle")
        .foregroundStyle(Color.primary)
    case .inverted:
      Label(.filterPriceInverted, systemImage: "exclamationmark.circle")
        .foregroundStyle(Color.primary)
    case nil where model.isPriceUnavailable:
      Label(.filterPriceUnavailable, systemImage: "exclamationmark.circle")
        .foregroundStyle(Color.primary)
    case nil:
      if let low = model.options?.minPrice, let high = model.options?.maxPrice {
        Text(.filterPriceRange(low.formatted, high.formatted))
          .foregroundStyle(Color.secondaryText)
      }
    }
  }

  private func priceField(_ title: LocalizedStringResource, text: Binding<String>) -> some View {
    LabeledContent {
      TextField(text: text) {
        Text(.filterNoLimit)
      }
      .keyboardType(.numberPad)
      .multilineTextAlignment(.trailing)
      .frame(minHeight: 44)
      .accessibilityLabel(Text(title))
    } label: {
      Text(title)
    }
  }

  private func categoryRow(_ row: FilterCategoryRow) -> some View {
    Button {
      model.toggleCategory(row.id)
    } label: {
      HStack {
        Text(verbatim: row.name)
          .foregroundStyle(row.isEnabled ? Color.primary : Color.secondaryText)
        if let count = row.count {
          Text(count, format: .number)
            .foregroundStyle(Color.secondaryText)
        }
        Spacer()
        if row.isSelected {
          Image(systemName: "checkmark")
            .foregroundStyle(Color.brand)
            .accessibilityHidden(true)
        }
      }
      .frame(minHeight: 44)
      .contentShape(.rect)
    }
    .disabled(!row.isEnabled)
    .accessibilityLabel(categoryLabel(row))
    .accessibilityAddTraits(row.isSelected ? .isSelected : [])
  }

  private func categoryLabel(_ row: FilterCategoryRow) -> Text {
    if let count = row.count {
      Text(.filterCategoryWithCount(row.name, count))
    } else {
      Text(verbatim: row.name)
    }
  }

  private var applyButton: some View {
    Button {
      apply()
      dismiss()
    } label: {
      applyTitle
        .frame(maxWidth: .infinity)
    }
    .buttonStyle(.primary)
    .disabled(!model.canApply)
    .padding(.horizontal, DesignTokens.Spacing.space3)
    .padding(.vertical, DesignTokens.Spacing.space2)
    .background(.bar)
  }

  private var applyTitle: Text {
    switch model.resultCount {
    case .exact(let count): Text(.filterShow(count))
    case .moreThan(let count): Text(.filterShowMoreThan(count))
    case nil: Text(.filterApply)
    }
  }
}
