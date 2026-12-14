import SwiftUI

/// Draws a stored movement or progression icon (#2265) in a `size`-point box.
/// A picked equipment or pattern icon shows as itself; a symbol name shows
/// the movement's own figure when it has one (ADR 055), else the symbol, as
/// the rows did before the picker.
struct MovementIconView: View {
    let icon: String
    var pose: Pose? = nil
    var size: CGFloat = 40

    var body: some View {
        switch MovementIcon(icon) {
        case .equipment(let name):
            Image(name)
                .resizable()
                .scaledToFit()
                .frame(width: size * 0.65, height: size * 0.65)
                .foregroundStyle(.secondary)
                .frame(width: size, height: size)
                .accessibilityHidden(true)
        case .pattern(let key):
            if let pattern = MovementIcon.patternPoses[key] {
                PoseFigureView(pose: pattern)
                    .frame(width: size, height: size)
                    .accessibilityHidden(true)
            }
        case .symbol(let name):
            PoseFigureIcon(pose: pose) {
                Image(systemName: MovementIcon.resolvedSymbol(name))
                    .font(size >= 40 ? .title3 : .body)
                    .foregroundStyle(.secondary)
                    .frame(width: size)
            }
        }
    }
}

/// The curated icon grid that replaces the free-text SF Symbol field: the
/// equipment SVGs, the movement-pattern figures and a short symbol list. A
/// value saved before the picker that isn't in the list is offered first, so
/// it stays selected until something else is picked.
struct MovementIconPicker: View {
    @Binding var selection: String

    private let columns = [GridItem(.adaptive(minimum: 48), spacing: 8)]

    var body: some View {
        let groups = MovementIcon.pickerGroups
        let offered = Set(groups.flatMap(\.values))
        let current = selection.trimmingCharacters(in: .whitespaces)
        VStack(alignment: .leading, spacing: 12) {
            if !current.isEmpty && !offered.contains(current) {
                grid(title: "Current", values: [current])
            }
            ForEach(groups, id: \.title) { group in
                grid(title: group.title, values: group.values)
            }
        }
        .padding(.vertical, 4)
    }

    private func grid(title: String, values: [String]) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.caption.bold())
                .foregroundStyle(.secondary)
            LazyVGrid(columns: columns, spacing: 8) {
                ForEach(values, id: \.self) { value in
                    cell(value)
                }
            }
        }
    }

    private func cell(_ value: String) -> some View {
        let isSelected = selection == value
        return Button {
            selection = value
        } label: {
            MovementIconView(icon: value, size: 32)
                .frame(width: 48, height: 48)
                .background(isSelected ? Color.Theme.accent.opacity(0.15) : Color.secondary.opacity(0.1))
                .clipShape(RoundedRectangle(cornerRadius: 8))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(MovementIcon(value).accessibilityLabel)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
        .accessibilityIdentifier("iconOption-\(value)")
    }
}
