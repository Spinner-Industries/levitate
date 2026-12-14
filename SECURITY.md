# Security policy

## Reporting a vulnerability

Please report security problems privately, never in a public issue, pull
request or discussion.

- **Preferred:** open a private advisory at
  <https://github.com/Spinner-Industries/levitate/security/advisories/new>.
  Only you and the maintainers can see it.
- **Or email** levitatesupport@gmail.com.

Include what you can of:

- what the problem is and what an attacker could do with it;
- the steps, request or code that shows it;
- the part affected (the API, the iOS app, the web app, sign-in) and the
  commit or app version you tested;
- whether you found it on your own copy or on the hosted service.

We will acknowledge your report, keep you told of progress, and credit you in
the advisory when the fix ships, unless you would rather not be named. Please
give us a reasonable time to fix the problem before you disclose it.

## What is in scope

- The code in this repository: the API, `auth-kit`, the iOS app, the web app
  and `auth-kit-swift`.
- The hosted service Levitate Gym runs from it.

When testing the hosted service, use only accounts you own, and do not read or
change other people's data, degrade the service, or run automated scanners
against it. A copy you run yourself (see `docs/local-stack.md`) is the place
for anything heavier.

Out of scope: problems in a self-hosted deployment's own configuration, and
reports from automated tools with no demonstrated impact.

## Supported versions

Fixes go to `main` and to the version the hosted service runs. Run a current
`main` if you host your own copy.
