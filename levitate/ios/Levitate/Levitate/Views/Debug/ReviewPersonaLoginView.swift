import SwiftUI

struct ReviewPersonaLoginView: View {
    @EnvironmentObject private var userSession: UserSession
    @State private var debugSecret = ""
    @State private var selectedPersona: String?
    @State private var errorMessage: String?

    var body: some View {
        VStack(spacing: 12) {
            Text("Review personas")
                .font(.headline)

            SecureField("Staging access secret", text: $debugSecret)
                .textContentType(.password)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .textFieldStyle(.roundedBorder)

            HStack {
                ForEach(UserSession.reviewPersonas, id: \.self) { persona in
                    Button(persona.capitalized) {
                        login(as: persona)
                    }
                    .buttonStyle(.bordered)
                    .disabled(debugSecret.isEmpty || selectedPersona != nil)
                }
            }

            // Recreated server-side on every tap, so it always lands on first
            // launch (Terms of Use) — onboarding without a fresh Apple ID.
            Button("New user (first launch)") {
                login(as: UserSession.newUserPersona)
            }
            .buttonStyle(.bordered)
            .disabled(debugSecret.isEmpty || selectedPersona != nil)

            if selectedPersona != nil {
                ProgressView("Signing in…")
            } else if let errorMessage {
                Text(errorMessage)
                    .font(.footnote)
                    .foregroundStyle(Color.Theme.danger)
            }
        }
        .padding(.horizontal)
        .padding(.bottom)
    }

    private func login(as persona: String) {
        selectedPersona = persona
        errorMessage = nil
        Task {
            do {
                try await userSession.impersonate(persona: persona, debugSecret: debugSecret)
                debugSecret = ""
            } catch {
                errorMessage = "Persona login failed. Check the staging access secret."
            }
            selectedPersona = nil
        }
    }
}
