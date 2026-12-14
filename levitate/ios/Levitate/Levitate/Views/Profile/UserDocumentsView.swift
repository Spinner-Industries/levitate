import SwiftUI
import UniformTypeIdentifiers
import AuthKit

struct UserDocumentsView: View {
    @State private var documents = LoadState<[UserDocument]>()
    @State private var showFilePicker = false
    @State private var isUploading = false
    @State private var uploadError: String?
    @State private var deleteError: Error?
    // Bumped when a delete fails: rebuilds the List, whose swipe already took the row away.
    @State private var listVersion = 0
    private let fetchDocuments: () async throws -> [UserDocument]

    init(fetchDocuments: @escaping () async throws -> [UserDocument] = { try await APIClient.shared.listUserDocuments() }) {
        self.fetchDocuments = fetchDocuments
    }

    var body: some View {
        LoadStateView(documents, failedTitle: "Couldn't Load Documents", retry: load) { documents in
            List {
                ForEach(documents) { doc in
                    documentRow(doc)
                }
                .onDelete { offsets in deleteDocuments(offsets.map { documents[$0] }) }
            }
            .id(listVersion)
        } empty: {
            ContentUnavailableView(
                "No Documents",
                systemImage: "doc.text",
                description: Text("Upload PDFs and health documents to keep your training information together.")
            )
        }
        .navigationTitle("My Documents")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                if isUploading {
                    ProgressView()
                } else {
                    Button { showFilePicker = true } label: {
                        Image(systemName: "plus")
                    }
                }
            }
        }
        .fileImporter(
            isPresented: $showFilePicker,
            allowedContentTypes: [.pdf, .data],
            allowsMultipleSelection: false
        ) { result in
            Task { await handleFileImport(result) }
        }
        .alert("Upload Failed", isPresented: Binding(
            get: { uploadError != nil },
            set: { if !$0 { uploadError = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(uploadError ?? "")
        }
        .errorAlert("Couldn't Delete Document", error: $deleteError)
        .task { await load() }
        .refreshable { await load() }
    }

    @ViewBuilder
    private func documentRow(_ doc: UserDocument) -> some View {
        HStack(spacing: 12) {
            Image(systemName: iconName(for: doc.contentType))
                .font(.title2)
                .foregroundStyle(.secondary)
                .frame(width: 32)

            VStack(alignment: .leading, spacing: 2) {
                Text(doc.name)
                    .font(.body)
                Text(doc.fileName)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Text(formattedSize(doc.size))
                    .font(.caption2)
                    .foregroundStyle(.tertiary)
            }
            Spacer()
        }
        .padding(.vertical, 2)
    }

    private func load() async {
        documents.begin()
        do {
            documents.finish(.success(try await fetchDocuments()))
        } catch {
            documents.finish(.failure(error))
        }
    }

    private func handleFileImport(_ result: Result<[URL], Error>) async {
        switch result {
        case .failure:
            await MainActor.run { uploadError = "Could not open file." }
        case .success(let urls):
            guard let url = urls.first else { return }
            guard url.startAccessingSecurityScopedResource() else {
                await MainActor.run { uploadError = "Permission denied for file." }
                return
            }
            defer { url.stopAccessingSecurityScopedResource() }
            do {
                let data = try Data(contentsOf: url)
                let fileName = url.lastPathComponent
                let contentType = contentTypeFor(url: url)
                let name = url.deletingPathExtension().lastPathComponent

                await MainActor.run { isUploading = true }
                defer { Task { await MainActor.run { isUploading = false } } }

                let doc = try await APIClient.shared.uploadUserDocument(
                    name: name,
                    fileName: fileName,
                    contentType: contentType,
                    data: data
                )
                await MainActor.run {
                    documents.edit { $0.insert(doc, at: 0) }
                }
            } catch {
                await MainActor.run { uploadError = "Upload failed. Please try again." }
            }
        }
    }

    /// Rows go only once the API has deleted them; a failure leaves the row.
    private func deleteDocuments(_ toDelete: [UserDocument]) {
        Task {
            let result = await ListDeletion.run(toDelete) { try await APIClient.shared.deleteUserDocument(id: $0.id.uuidString) }
            documents.edit { $0.removeAll { result.deleted.contains($0.id) } }
            deleteError = result.error
            if result.error != nil { listVersion += 1 }
        }
    }

    private func iconName(for contentType: String) -> String {
        switch contentType {
        case "application/pdf": return "doc.richtext"
        default: return "doc"
        }
    }

    private func contentTypeFor(url: URL) -> String {
        let ext = url.pathExtension.lowercased()
        switch ext {
        case "pdf": return "application/pdf"
        default: return "application/octet-stream"
        }
    }

    private func formattedSize(_ bytes: Int) -> String {
        let kb = Double(bytes) / 1024
        if kb < 1024 {
            return String(format: "%.1f KB", kb)
        }
        return String(format: "%.1f MB", kb / 1024)
    }
}
