# Licences

Levitate is published under two licences, one per directory. Every file falls
under exactly one of them: the licence of the directory it is in, whose
`LICENSE` file holds the full text.

| Directory | Licence | What it is |
| --- | --- | --- |
| `levitate/api/` | [AGPL-3.0](levitate/api/LICENSE) | The API and its migrations |
| `auth-kit/` | [AGPL-3.0](auth-kit/LICENSE) | The server side of sign-in |
| `levitate/scripts/` | [AGPL-3.0](levitate/scripts/LICENSE) | The API's migration tooling |
| `levitate/ios/` | [Apache-2.0](levitate/ios/LICENSE) | The iOS app |
| `levitate/web/` | [Apache-2.0](levitate/web/LICENSE) | The web app |
| `auth-kit-swift/` | [Apache-2.0](auth-kit-swift/LICENSE) | The iOS side of sign-in |
| `docs/` | [Apache-2.0](docs/LICENSE) | Documentation |
| `.github/` | [Apache-2.0](.github/LICENSE) | CI workflows and templates |
| Files at the top level | [Apache-2.0](levitate/web/LICENSE) | This file, `NOTICE`, the README, the contributing guide, code of conduct, security policy and contributor standards, and ignore files |

The server is AGPL-3.0: if you run a modified copy of it as a network service,
you must offer its users your changes. The apps are Apache-2.0: you may build on
them in any product, open or closed, under that licence's terms.

A contribution is accepted under the licence of the directory it changes.

## Third-party code

Vendored packages keep their own licences, kept beside them:

| Path | Licence |
| --- | --- |
| `levitate/ios/Packages/MuscleMap/` | [MIT](levitate/ios/Packages/MuscleMap/LICENSE) |

`levitate/web/lib/muscle-map/paths.mjs` carries body path data ported from that
package, under the same MIT licence, whose notice is in the file's header.
Dependencies fetched by Go, npm and Swift Package Manager are under their own
licences and are not part of this repository. [`NOTICE`](NOTICE) lists the
attributions a distribution must carry.

## The name and icon are not licensed

Neither licence grants any right to the name "Levitate", the app icon or the
Levitate mark. They identify the original app and its hosted service. A fork
must use its own name and icon, both in the app and in any store listing or
website.

The icon is
`levitate/ios/Levitate/Levitate/Assets.xcassets/AppIcon.appiconset/AppIcon-1024.png`,
and the mark is the same artwork for the web,
`levitate/web/public/levitate-mark.png`. Both are published so the app builds
as it ships, not licensed for reuse.
