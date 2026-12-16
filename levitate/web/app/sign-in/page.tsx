import { safeNextPath } from "@/lib/sign-in-next.mjs";
import AppleSignIn from "./apple-sign-in";

export default async function SignInPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string | string[] }>;
}) {
  const { next } = await searchParams;
  return (
    <AppleSignIn
      servicesId={process.env.APPLE_SERVICES_ID ?? ""}
      redirectUri={process.env.APPLE_REDIRECT_URI ?? ""}
      sdkStub={process.env.NEXT_PUBLIC_APPLE_SDK_STUB === "true"}
      next={safeNextPath(next)}
    />
  );
}
