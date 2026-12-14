import SwiftUI

/// Profile → Find People (#2550): search by handle or name.
struct FindPeopleView: View {
    @StateObject private var model = FindPeopleModel()

    var body: some View {
        List(model.results) { user in
            NavigationLink {
                UserProfileView(userID: user.id)
            } label: {
                PersonRow(profile: user)
            }
            .accessibilityIdentifier("person-\(user.handle ?? user.id.uuidString)")
        }
        .overlay {
            if model.failed {
                ContentUnavailableView("Couldn't Search", systemImage: "wifi.exclamationmark")
            } else if model.hasSearched && model.results.isEmpty {
                ContentUnavailableView.search(text: model.query)
            } else if !model.hasSearched {
                ContentUnavailableView("Find People", systemImage: "magnifyingglass",
                                       description: Text("Search by handle or name."))
            }
        }
        .searchable(text: $model.query, placement: .navigationBarDrawer(displayMode: .always), prompt: "Handle or name")
        .textInputAutocapitalization(.never)
        .autocorrectionDisabled()
        .navigationTitle("Find People")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task(id: model.query) {
            try? await Task.sleep(for: .milliseconds(300))
            guard !Task.isCancelled else { return }
            await model.search()
        }
        .promptsForSocialHandle()
    }
}
