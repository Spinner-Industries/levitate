import SwiftUI
import AuthenticationServices

/// A ready-made Sign in with Apple screen.
///
/// Drop this into your app's unauthenticated state. Customize the appearance
/// by passing `appName`, `tagline`, and `iconName` at the call site:
///
/// ```swift
/// SignInView(
///     appName: "My App",
///     tagline: "Track your workouts",
///     iconName: "figure.run"
/// )
/// .environmentObject(AuthManager.shared)
/// ```
public struct SignInView: View {

    @EnvironmentObject var authManager: AuthManager
    @State private var errorMessage: String?

    let appName: String
    let tagline: String
    let iconName: String

    public init(
        appName: String = "My App",
        tagline: String = "Sign in to get started",
        iconName: String = "app.fill"
    ) {
        self.appName = appName
        self.tagline = tagline
        self.iconName = iconName
    }

    public var body: some View {
        VStack(spacing: 24) {
            Spacer()

            Image(systemName: iconName)
                .resizable()
                .scaledToFit()
                .frame(width: 80, height: 80)
                .foregroundStyle(.blue)

            Text(appName)
                .font(.largeTitle.bold())

            Text(tagline)
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)

            Spacer()

            if let error = errorMessage {
                Text(error)
                    .foregroundStyle(.red)
                    .font(.caption)
            }

            SignInWithAppleButton(.signIn) { request in
                request.requestedScopes = [.fullName, .email]
            } onCompletion: { result in
                handleResult(result)
            }
            .signInWithAppleButtonStyle(.black)
            .frame(height: 50)
            .padding(.horizontal)

            Spacer().frame(height: 40)
        }
        .padding()
    }

    private func handleResult(_ result: Result<ASAuthorization, Error>) {
        switch result {
        case .success(let auth):
            guard let credential = auth.credential as? ASAuthorizationAppleIDCredential,
                  let tokenData = credential.identityToken,
                  let token = String(data: tokenData, encoding: .utf8),
                  let codeData = credential.authorizationCode,
                  let authorizationCode = String(data: codeData, encoding: .utf8),
                  !authorizationCode.isEmpty else {
                errorMessage = "Failed to get Apple authorization credentials"
                return
            }
            // Apple includes the name only on the user's first sign-in to this app.
            let fullName = credential.fullName
                .map { PersonNameComponentsFormatter.localizedString(from: $0, style: .default) }?
                .trimmingCharacters(in: .whitespacesAndNewlines)
            Task {
                do {
                    try await authManager.authenticate(
                        identityToken: token,
                        authorizationCode: authorizationCode,
                        fullName: fullName,
                        appleUserIdentifier: credential.user
                    )
                } catch {
                    errorMessage = error.localizedDescription
                }
            }
        case .failure(let error):
            errorMessage = error.localizedDescription
        }
    }
}
