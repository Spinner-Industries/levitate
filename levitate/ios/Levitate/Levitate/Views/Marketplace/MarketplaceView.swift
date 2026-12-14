import SwiftUI

struct MarketplaceView: View {
    @EnvironmentObject var userSession: UserSession

    enum Tab: String, CaseIterable {
        case workouts     = "Workouts"
        case progressions = "Progressions"
        case coaches      = "Coaches"
    }

    @State private var selectedTab: Tab = .workouts
    @Environment(AppNavigation.self) private var navigation: AppNavigation?

    var body: some View {
        VStack(spacing: 0) {
            SubTabBar(selection: $selectedTab)

            switch selectedTab {
            case .workouts:
                MarketplaceWorkoutsView()
            case .progressions:
                MarketplaceProgressionsView()
            case .coaches:
                MarketplaceCoachesView()
            }
        }
        .onChange(of: navigation?.libraryTab, initial: true) { _, tab in
            guard let tab else { return }
            selectedTab = tab
            navigation?.libraryTab = nil
        }
    }
}
