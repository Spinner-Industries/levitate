import SwiftUI
import TipKit

/// The sub-tab row under a tab's navigation bar: scrolling capsule
/// tabs named by each case's raw value. Place it above the tab's content, not
/// inside the content's scroll view, so it stays put while the content scrolls.
struct SubTabBar<Tab: Hashable & CaseIterable & RawRepresentable>: View
where Tab.AllCases: RandomAccessCollection, Tab.RawValue == String {
    @Binding var selection: Tab
    /// A screen's tip, on `tipTab`'s button.
    var tip: (any Tip)? = nil
    var tipTab: Tab? = nil

    @ScaledMetric(relativeTo: .subheadline) private var horizontalPadding: CGFloat = 14
    @ScaledMetric(relativeTo: .subheadline) private var verticalPadding: CGFloat = 8

    var body: some View {
        VStack(spacing: 0) {
            ScrollViewReader { proxy in
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 0) {
                        ForEach(Tab.allCases, id: \.self) { tab in
                            button(for: tab)
                                .id(tab)
                        }
                    }
                    .padding(.horizontal)
                    .padding(.vertical, 4)
                }
                .accessibilityIdentifier("subTabBar")
                // A tab chosen from elsewhere (an empty state's button) may be
                // scrolled off screen; bring it into view.
                .onChange(of: selection) { _, tab in
                    withAnimation { proxy.scrollTo(tab, anchor: .center) }
                }
            }

            Divider()
        }
    }

    private func button(for tab: Tab) -> some View {
        let isSelected = selection == tab
        return Button {
            selection = tab
        } label: {
            Text(tab.rawValue)
                .font(.subheadline)
                .lineLimit(1)
                .fixedSize()
                .padding(.horizontal, horizontalPadding)
                .padding(.vertical, verticalPadding)
                .background(isSelected ? Color.primary.opacity(0.1) : Color.clear)
                .foregroundStyle(isSelected ? .primary : .secondary)
                .clipShape(Capsule()) // capsule: exempt — a tab
                .frame(minHeight: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("subTab.\(tab.rawValue)")
        .accessibilityAddTraits(isSelected ? .isSelected : [])
        .screenTip(tab == tipTab ? tip : nil)
    }
}
