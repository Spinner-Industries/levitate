import AppleSignIn from "./apple-sign-in";

export default function SignInPage() {
  return (
    <AppleSignIn
      servicesId={process.env.APPLE_SERVICES_ID ?? ""}
      redirectUri={process.env.APPLE_REDIRECT_URI ?? ""}
      sdkStub={process.env.NEXT_PUBLIC_APPLE_SDK_STUB === "true"}
    />
  );
}
