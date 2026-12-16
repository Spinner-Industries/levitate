import SwiftUI

/// What the report sheet shows after the user taps Send.
enum BugReportSheetPhase: Equatable {
    /// Writing the report, with a notice if the last send didn't go through.
    case editing(notice: String?)
    case sending
    /// Sent, or saved to send once the app is back online.
    case thanks(queued: Bool)

    static let limitNotice = "You've sent the most reports we can take today. Please try again tomorrow."
    /// Matches the privacy policy's "Bug reports" wording.
    static let privacyNote = "Reports are linked to your account. Anthropic's Claude reads each one to help us sort it, and only people on the Levitate team see what you wrote and your screenshot. Screenshots are deleted after 90 days."
    static let rejectedNotice = "This report couldn't be sent. Please shorten it or remove the screenshot and try again."

    static func after(_ outcome: BugReportQueue.Outcome) -> BugReportSheetPhase {
        switch outcome {
        case .sent: return .thanks(queued: false)
        case .queued: return .thanks(queued: true)
        case .limitReached: return .editing(notice: limitNotice)
        case .rejected: return .editing(notice: rejectedNotice)
        }
    }
}

/// The report sheet: a bug or an idea, the screenshot (removable), what went
/// wrong and what was expected (or what the app should do), and exactly what
/// else is sent.
struct BugReportSheet: View {
    let screenshot: UIImage
    /// nil when the screenshot couldn't be made small enough to send.
    let screenshotJPEG: Data?
    let onClose: () -> Void

    // Captured when the sheet opens, so the report describes the screen
    // underneath rather than the sheet itself.
    @State private var log = DiagnosticsLog.shared.entries
    @State private var screen = DiagnosticsLog.shared.currentScreen
    @State private var openedAt = Date()
    @State private var kind = BugReport.Kind.bug
    @State private var text = ""
    @State private var expected = ""
    @State private var removeScreenshot = false
    @State private var phase = BugReportSheetPhase.editing(notice: nil)
    @FocusState private var isTextFocused: Bool

    private var report: BugReport {
        BugReport.make(kind: kind, description: text, expected: expected,
                       screenshot: removeScreenshot ? nil : screenshotJPEG,
                       log: log, screen: screen, now: openedAt)
    }

    private var canSend: Bool {
        BugReport.isValidDescription(text) && phase != .sending
    }

    var body: some View {
        NavigationStack {
            Group {
                if case .thanks(let queued) = phase {
                    thanks(queued: queued)
                } else {
                    form
                }
            }
            .navigationTitle("Report a Problem")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if case .thanks = phase {
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Done", action: onClose)
                    }
                } else {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel", action: onClose)
                    }
                    ToolbarItem(placement: .confirmationAction) {
                        if phase == .sending {
                            ProgressView()
                        } else {
                            Button("Send", action: send)
                                .disabled(!canSend)
                        }
                    }
                }
            }
        }
        .interactiveDismissDisabled(phase == .sending)
    }

    private var form: some View {
        Form {
            Section {
                Picker("Type", selection: $kind) {
                    ForEach(BugReport.Kind.allCases, id: \.self) { option in
                        Text(option.label).tag(option)
                    }
                }
                .pickerStyle(.segmented)
                .accessibilityIdentifier("bugReportKind")
            }

            if case .editing(let notice?) = phase {
                Section {
                    Label(notice, systemImage: "exclamationmark.triangle")
                        .foregroundStyle(Color.Theme.warning)
                }
            }

            Section {
                TextField(kind == .bug ? "Describe the problem" : "Describe your idea", text: $text, axis: .vertical)
                    .lineLimit(4...10)
                    .focused($isTextFocused)
                    .onChange(of: text) { _, newValue in
                        if BugReport.descriptionLength(newValue) > BugReport.descriptionLimits.upperBound {
                            text = BugReport.truncatedDescription(newValue)
                        }
                    }
                    .accessibilityIdentifier("bugReportDescription")
            } header: {
                Text(kind.prompt)
            } footer: {
                Text("At least \(BugReport.descriptionLimits.lowerBound) characters. \(BugReport.descriptionLength(text))/\(BugReport.descriptionLimits.upperBound)")
            }

            if kind.asksWhatWasExpected {
                Section {
                    TextField("Optional", text: $expected, axis: .vertical)
                        .lineLimit(2...6)
                        .onChange(of: expected) { _, newValue in
                            if BugReport.descriptionLength(newValue) > BugReport.expectedLimit {
                                expected = BugReport.truncated(newValue, limit: BugReport.expectedLimit)
                            }
                        }
                        .accessibilityLabel("What did you expect?")
                        .accessibilityIdentifier("bugReportExpected")
                } header: {
                    Text("What did you expect?")
                } footer: {
                    Text("\(BugReport.descriptionLength(expected))/\(BugReport.expectedLimit)")
                }
            }

            Section("Screenshot") {
                if screenshotJPEG != nil {
                    Image(uiImage: screenshot)
                        .resizable()
                        .scaledToFit()
                        .frame(maxHeight: 240)
                        .frame(maxWidth: .infinity)
                        .opacity(removeScreenshot ? 0.25 : 1)
                        .accessibilityLabel("Screenshot of the screen you were on")
                    Toggle("Remove screenshot", isOn: $removeScreenshot)
                        .accessibilityIdentifier("bugReportRemoveScreenshot")
                } else {
                    Text("The screenshot was too large to include.")
                        .foregroundStyle(.secondary)
                }
            }

            Section {
                DisclosureGroup("What's included") {
                    ForEach(Array(report.includedItems.enumerated()), id: \.offset) { _, item in
                        LabeledContent(item.label, value: item.value)
                    }
                    ForEach(Array(log.enumerated()), id: \.offset) { _, entry in
                        VStack(alignment: .leading, spacing: 2) {
                            Text(entry.at, style: .time)
                                .font(.caption2)
                                .foregroundStyle(.secondary)
                            Text(entry.summary)
                                .font(.caption.monospaced())
                        }
                    }
                }
            } footer: {
                VStack(alignment: .leading, spacing: 4) {
                    Text(BugReportSheetPhase.privacyNote)
                    Link("Privacy Policy", destination: LegalLinks.privacyPolicy)
                        .accessibilityIdentifier("bugReportPrivacyPolicy")
                }
            }
        }
        // The sheet opens with the keyboard up. Left up while the form scrolls,
        // everything below the text field dropped out of the accessibility
        // tree; scrolling now puts the keyboard away.
        .scrollDismissesKeyboard(.immediately)
        .onAppear { isTextFocused = true }
    }

    private func thanks(queued: Bool) -> some View {
        VStack(spacing: 16) {
            Image(systemName: "ladybug.fill")
                .font(.system(size: 48))
                .foregroundStyle(Color.Theme.danger)
                .accessibilityHidden(true)
            Text(kind == .bug ? "Thanks — this helps us fix it." : "Thanks — this helps us shape the app.")
                .font(.title3.weight(.semibold))
                .multilineTextAlignment(.center)
            if queued {
                Text("We couldn't reach Levitate just now, so we'll send it automatically later.")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
            }
        }
        .padding(32)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func send() {
        let report = self.report
        phase = .sending
        Task {
            let outcome = await BugReportQueue.shared.submit(report)
            phase = .after(outcome)
        }
    }
}
