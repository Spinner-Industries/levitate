import SwiftUI
import AuthKit

struct ContentReportAction: View {
    let context: ContentReportContext

    @State private var showReport = false

    var body: some View {
        Button {
            showReport = true
        } label: {
            Label("Report", systemImage: "exclamationmark.bubble")
        }
        .sheet(isPresented: $showReport) {
            ReportUserSheet(userName: context.userName) { reason in
                try await APIClient.shared.reportUser(
                    reportedUserId: context.reportedUserId,
                    relationshipId: context.relationshipId,
                    reason: reason,
                    contentType: context.contentType,
                    contentId: context.contentId
                )
            }
        }
    }
}
