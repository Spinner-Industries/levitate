# The iOS app

A SwiftUI app; open `Levitate/Levitate.xcodeproj` in Xcode.
[`docs/architecture.md`](../../docs/architecture.md) describes its parts,
[`docs/local-stack.md`](../../docs/local-stack.md) runs it against a local API,
and [`docs/testing.md`](../../docs/testing.md) covers its tests.

## Forking the iOS app

A fork sets its identity and adds screens without editing the project file or
`MainTabView`. Both go in `Owner.xcconfig`, a file you create beside
`Levitate/Levitate/Configurations/Hosts.xcconfig` and commit to your fork:

```
APP_BUNDLE_ID = com.example.gym
APP_DISPLAY_NAME = Example Gym
APP_ICON_NAME = ExampleIcon
EXTENSION_PROVIDER = ExampleProvider
```

- `APP_BUNDLE_ID` is the Release and Debug identifier. Staging adds `.staging`,
  the widgets extension adds `.widgets`, and the keychain service follows it.
  An API you host needs it in `APPLE_CLIENT_ID`, `APPLE_ALLOWED_AUDIENCES` and
  `APNS_TOPIC`.
- `APP_DISPLAY_NAME` is the name under the icon; Staging adds "Staging". Text
  inside the app that says Levitate, such as the sign-in screen and the
  permission prompts, does not follow it.
- `APP_ICON_NAME` is an icon set you add to `Levitate/Levitate/Assets.xcassets`.
- `EXTENSION_PROVIDER` is the class that provides your tabs. Leave it out to
  add none.

On Xcode Cloud, `ci_scripts/ci_post_clone.sh` can write the first three instead,
from `LEVITATE_APP_BUNDLE_ID`, `LEVITATE_APP_DISPLAY_NAME` and
`LEVITATE_APP_ICON_NAME`. It leaves an `Owner.xcconfig` in the tree alone.

A provider is an `NSObject` subclass, in a new file under `Levitate/Levitate/`:

```swift
import SwiftUI

@objc(ExampleProvider)
final class ExampleProvider: NSObject, AppExtensionProvider {
    var tabs: [ExtensionTab] {
        [ExtensionTab(id: "classes", title: "Classes", systemImage: "calendar") {
            ClassesView().navigationTitle("Classes").bugReportToolbarItem()
                .navigationBarTitleDisplayMode(.inline)
        }]
    }
}
```

`@objc(…)` gives the class the plain name `EXTENSION_PROVIDER` uses; without it
the name is `Levitate.ExampleProvider`. If no provider has that name, the app
logs an error at launch and shows no extra tabs.

Your tab follows Train, in a navigation stack of its own. Five tabs fit on an
iPhone, so Library moves from the bar to a row in Profile. Add one tab: with
two, iOS folds the last ones into a More tab.
