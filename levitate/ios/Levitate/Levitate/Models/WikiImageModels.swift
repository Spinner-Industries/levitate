import Foundation

// Wikipedia image search response models.
//
// Maps the JSON from:
//   https://en.wikipedia.org/w/api.php?action=query&generator=search&prop=pageimages&format=json
//
// Used by PhotoPickerView to suggest images when the user types a name.

struct WikiImageResponse: Codable {
    let query: WikiImageQuery?
}

struct WikiImageQuery: Codable {
    let pages: [String: WikiImagePage]?
}

struct WikiImagePage: Codable {
    let thumbnail: WikiImageThumbnail?
}

struct WikiImageThumbnail: Codable {
    let source: String
}
