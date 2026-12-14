import SwiftUI
import PhotosUI
import UIKit

/// Reusable photo selection view combining three sources:
///   1. Wikipedia image search — auto-triggered when `searchQuery` reaches 3+ characters
///   2. Photo library — via PhotosPicker
///   3. Camera — via `onRequestCamera` callback (caller owns the sheet)
///
/// The camera sheet must be attached at the parent NavigationStack level to avoid
/// nested-presentation conflicts. Example:
/// ```swift
/// // In the parent:
/// @State private var showCamera = false
///
/// NavigationStack {
///     Form {
///         Section("Photo") {
///             PhotoPickerView(photoData: $photoData, searchQuery: name, onRequestCamera: { showCamera = true })
///         }
///     }
///     .fullScreenCover(isPresented: $showCamera) {
///         CameraPickerView { image in
///             photoData = image.jpegData(compressionQuality: 0.7)
///         }
///     }
/// }
/// ```
struct PhotoPickerView: View {

    @Binding var photoData: Data?

    /// When non-empty and 3+ characters, automatically searches Wikipedia for image suggestions.
    var searchQuery: String = ""

    /// Called when the user taps "Take Photo". The caller is responsible for presenting CameraPickerView.
    var onRequestCamera: (() -> Void)? = nil

    @State private var selectedItem: PhotosPickerItem?
    @State private var suggestions: [URL] = []
    @State private var isSearching = false
    @State private var selectedSuggestionURL: URL?
    @State private var searchTask: Task<Void, Never>?

    var body: some View {
        Group {
            currentPhotoRow
            if isSearching || !suggestions.isEmpty {
                suggestionsRow
            }
            libraryPickerRow
            cameraRow
        }
        .onChange(of: selectedItem) { _, newItem in
            selectedSuggestionURL = nil
            guard let newItem else { return }
            Task {
                guard let raw = try? await newItem.loadTransferable(type: Data.self) else { return }
                photoData = UIImage(data: raw).flatMap { $0.resizedForUpload() } ?? raw
            }
        }
        .onChange(of: searchQuery) { _, query in
            searchTask?.cancel()
            guard query.trimmingCharacters(in: .whitespaces).count >= 3 else {
                suggestions = []
                isSearching = false
                return
            }
            searchTask = Task {
                try? await Task.sleep(nanoseconds: 600_000_000) // 0.6s debounce
                guard !Task.isCancelled else { return }
                await fetchSuggestions(for: query)
            }
        }
        .onDisappear {
            searchTask?.cancel()
        }
    }

    // MARK: - Subviews

    @ViewBuilder
    private var currentPhotoRow: some View {
        if let data = photoData, let uiImage = UIImage(data: data) {
            HStack {
                Image(uiImage: uiImage)
                    .resizable()
                    .scaledToFill()
                    .frame(width: 80, height: 80)
                    .clipShape(RoundedRectangle(cornerRadius: 8))
                Spacer()
                Button(role: .destructive) {
                    photoData = nil
                    selectedItem = nil
                    selectedSuggestionURL = nil
                } label: {
                    Label("Remove", systemImage: "trash")
                        .labelStyle(.iconOnly)
                }
            }
        }
    }

    private var suggestionsRow: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("Suggestions")
                .font(.caption)
                .foregroundStyle(.secondary)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 10) {
                    if isSearching && suggestions.isEmpty {
                        ProgressView()
                            .frame(width: 80, height: 80)
                    }
                    ForEach(suggestions, id: \.absoluteString) { url in
                        suggestionThumbnail(url: url)
                    }
                }
            }
        }
        .listRowInsets(EdgeInsets(top: 8, leading: 12, bottom: 8, trailing: 12))
    }

    private func suggestionThumbnail(url: URL) -> some View {
        ZStack(alignment: .topTrailing) {
            AsyncImage(url: url) { phase in
                switch phase {
                case .success(let image):
                    image.resizable().scaledToFill()
                default:
                    Color.secondary.opacity(0.15)
                        .overlay(Image(systemName: "photo").foregroundStyle(.secondary))
                }
            }
            .frame(width: 80, height: 80)
            .clipShape(RoundedRectangle(cornerRadius: 8))

            if selectedSuggestionURL == url {
                Image(systemName: "checkmark.circle.fill")
                    .font(.title3)
                    .foregroundStyle(Color.Theme.onTint, Color.Theme.accent)
                    .padding(4)
            }
        }
        .onTapGesture {
            Task { await selectSuggestion(url) }
        }
    }

    private var libraryPickerRow: some View {
        PhotosPicker(selection: $selectedItem, matching: .images) {
            Label("Choose from Library", systemImage: "photo.on.rectangle")
        }
    }

    @ViewBuilder
    private var cameraRow: some View {
        if UIImagePickerController.isSourceTypeAvailable(.camera), onRequestCamera != nil {
            Button {
                onRequestCamera?()
            } label: {
                Label("Take Photo", systemImage: "camera")
            }
        }
    }

    // MARK: - Wikipedia search

    @MainActor
    private func fetchSuggestions(for query: String) async {
        isSearching = true
        defer { isSearching = false }

        let encoded = query.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? query
        let urlString =
            "https://en.wikipedia.org/w/api.php" +
            "?action=query&generator=search&gsrsearch=\(encoded)" +
            "&prop=pageimages&piprop=thumbnail&pithumbsize=500" +
            "&format=json&gsrlimit=12"

        guard let url = URL(string: urlString),
              let (data, _) = try? await URLSession.shared.data(from: url),
              let decoded = try? JSONDecoder().decode(WikiImageResponse.self, from: data)
        else { return }

        suggestions = decoded.query?.pages?.values
            .compactMap { $0.thumbnail?.source }
            .compactMap { URL(string: $0) } ?? []
    }

    private func selectSuggestion(_ url: URL) async {
        selectedSuggestionURL = url
        guard let (data, _) = try? await URLSession.shared.data(from: url),
              UIImage(data: data) != nil else { return }
        await MainActor.run {
            photoData = data
            selectedItem = nil
        }
    }
}

extension UIImage {
    /// Resizes and JPEG-compresses the image for upload.
    /// Caps the longest dimension at 1024 pt and uses 0.7 quality,
    /// keeping uploads well under typical server body-size limits.
    func resizedForUpload(maxDimension: CGFloat = 1024, quality: CGFloat = 0.7) -> Data? {
        let scale = min(maxDimension / size.width, maxDimension / size.height, 1.0)
        let targetSize = CGSize(width: (size.width * scale).rounded(), height: (size.height * scale).rounded())
        let resized = UIGraphicsImageRenderer(size: targetSize).image { _ in
            draw(in: CGRect(origin: .zero, size: targetSize))
        }
        return resized.jpegData(compressionQuality: quality)
    }
}
