# MuscleMap (vendored)

[MuscleMap](https://github.com/melihcolpan/MuscleMap) 1.6.4
(`7dc03071e03052e8bd4f6351e9176994cd28aa7d`), MIT licensed (`LICENSE`), copied
here so the app can change what the library keeps internal. Only `Sources/` is
kept; upstream's tests, demo apps and screenshots are not.

The app reaches it only through `Levitate/Components/MuscleMapView.swift`.

## Local changes

- **Each muscle's VoiceOver element is centred inside the muscle (#2414).**
  Upstream frames the element on the muscle's bounding box, so its centre —
  the activation point VoiceOver and UI automation tap — can fall outside the
  shape: for Hamstring on the back figure it is the gap between the legs, and a
  tap there selects nothing. `BodyRenderer.accessibilityTargets` picks the
  deepest point of the shape that a tap resolves to the muscle, and the element
  is the largest box centred on it that fits the bounding box.
  `BodyView.accessibilityTargets` / `BodyView.muscle(at:)` expose both for
  tests. Hit-testing a tap is unchanged.

Upstream 1.9.0 splits paired muscles into a left and a right element, which
fixes Hamstring on the male body but not on the female one, and leaves several
others (calves, forearms, hands) outside their shapes; so updating would not
replace this change.
