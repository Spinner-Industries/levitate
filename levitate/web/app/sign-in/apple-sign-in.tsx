"use client";

import Script from "next/script";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

declare global {
  interface Window {
    AppleID?: {
      auth: {
        init(config: {
          clientId: string;
          scope: string;
          redirectURI: string;
          usePopup: boolean;
        }): void;
      };
    };
  }
}

type AppleSuccessEvent = CustomEvent<{
  authorization?: { id_token?: string; code?: string };
}>;

const LOCAL_STUB_TOKEN = "local-apple-sdk-fixture-token";

export default function AppleSignIn({
  servicesId,
  redirectUri,
  sdkStub,
  next = "/",
}: {
  servicesId: string;
  redirectUri: string;
  sdkStub: boolean;
  /** Where to go once signed in: the page that sent the visitor here. */
  next?: string;
}) {
  const router = useRouter();
  const [sdkReady, setSdkReady] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const exchangeToken = useCallback(
    async (idToken: string, authorizationCode: string) => {
      setLoading(true);
      setError(null);
      try {
        const response = await fetch("/api/auth/apple", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ id_token: idToken, authorization_code: authorizationCode }),
        });
        if (!response.ok) {
          const data = (await response.json()) as { error?: string };
          setError(data.error ?? "Apple sign-in failed. Please try again.");
          return;
        }
        router.push(next);
        router.refresh();
      } catch {
        setError("Network error. Please try again.");
      } finally {
        setLoading(false);
      }
    },
    [router, next]
  );

  useEffect(() => {
    if (sdkStub || !sdkReady || !servicesId || !window.AppleID) return;

    // Apple matches redirect_uri exactly, and matches it twice: once here and
    // again when the API exchanges the authorization code. The deployed value
    // comes from APPLE_REDIRECT_URI, which the deployment sets for the web and the API
    // from one source, so the two can't drift. A trailing slash breaks the
    // match, so the value is the bare origin. Local dev, which has no such env
    // var, falls back to the current origin.
    window.AppleID.auth.init({
      clientId: servicesId,
      scope: "name email",
      redirectURI: redirectUri || window.location.origin,
      usePopup: true,
    });

    function handleSuccess(event: Event) {
      const idToken = (event as AppleSuccessEvent).detail.authorization?.id_token;
      const authorizationCode = (event as AppleSuccessEvent).detail.authorization?.code;
      if (!idToken || !authorizationCode) {
        setError("Apple did not return complete authorization credentials. Please try again.");
        return;
      }

      void exchangeToken(idToken, authorizationCode);
    }

    function handleFailure() {
      setLoading(false);
      setError("Apple sign-in was cancelled or could not be completed.");
    }

    document.addEventListener("AppleIDSignInOnSuccess", handleSuccess);
    document.addEventListener("AppleIDSignInOnFailure", handleFailure);
    return () => {
      document.removeEventListener("AppleIDSignInOnSuccess", handleSuccess);
      document.removeEventListener("AppleIDSignInOnFailure", handleFailure);
    };
  }, [exchangeToken, redirectUri, sdkReady, sdkStub, servicesId]);

  return (
    <div className="mx-auto max-w-sm space-y-6">
      {!sdkStub && (
        <Script
          src="https://appleid.cdn-apple.com/appleauth/static/jsapi/appleid/1/en_US/appleid.auth.js"
          strategy="afterInteractive"
          onReady={() => setSdkReady(true)}
          onError={() => setError("Apple sign-in could not be loaded.")}
        />
      )}
      <h1 className="text-3xl font-bold">Sign in</h1>

      {sdkStub ? (
        <button
          type="button"
          disabled={loading}
          onClick={() => exchangeToken(LOCAL_STUB_TOKEN, "local-authorization-code")}
          className="w-full rounded-md bg-black px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
        >
          Sign in with Apple (local stub)
        </button>
      ) : !servicesId ? (
        <p className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
          Apple sign-in is not configured.
        </p>
      ) : (
        // The SDK renders an inline SVG into this div and defaults both
        // dimensions to "100%". A percentage height against an auto-height
        // parent has nothing to resolve against, so without an explicit
        // height the button renders blank. data-width/data-height are the
        // SDK's own inputs; h-10 keeps the div itself from collapsing.
        <div
          id="appleid-signin"
          data-color="black"
          data-border="true"
          data-type="sign-in"
          data-width="100%"
          data-height="40"
          className={`h-10 w-full ${loading ? "pointer-events-none opacity-50" : ""}`}
        />
      )}

      {loading && <p className="text-sm text-gray-500">Signing in…</p>}
      {error && (
        <p className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
          {error}
        </p>
      )}
    </div>
  );
}
