//
//  BodyAccessibilityOverlay.swift
//  MuscleMap
//
//  Created by Melih Colpan on 2026-02-10.
//  Copyright © 2026 Melih Colpan. All rights reserved.
//  Licensed under the MIT License.
//

import SwiftUI

/// An invisible overlay that exposes each visible muscle as an accessibility element for VoiceOver.
struct BodyAccessibilityOverlay: View {

    let gender: BodyGender
    let side: BodySide
    let highlights: [Muscle: MuscleHighlight]
    let style: BodyViewStyle
    let selectedMuscles: Set<Muscle>
    let size: CGSize
    let onMuscleSelected: ((Muscle, MuscleSide) -> Void)?
    let onMuscleLongPressed: ((Muscle, MuscleSide) -> Void)?
    var hideSubGroups: Bool = true

    var body: some View {
        let renderer = BodyRenderer(
            gender: gender,
            side: side,
            highlights: highlights,
            style: style,
            selectedMuscles: selectedMuscles,
            hideSubGroups: hideSubGroups
        )
        let muscles = renderer.accessibilityTargets(in: size)

        ZStack {
            ForEach(muscles, id: \.muscle) { item in
                accessibilityElement(for: item)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(NSLocalizedString("accessibility.bodyMap", bundle: .module, comment: ""))
    }

    @ViewBuilder
    private func accessibilityElement(for item: MuscleAccessibilityTarget) -> some View {
        let isSelected = selectedMuscles.contains(item.muscle)
        let valueKey = isSelected ? "accessibility.selected" : "accessibility.notSelected"
        let hintKey = onMuscleLongPressed != nil ? "accessibility.hint.longPress" : "accessibility.hint.tap"
        let traits: AccessibilityTraits = isSelected ? [.isButton, .isSelected] : [.isButton]

        Color.clear
            .frame(width: item.frame.width, height: item.frame.height)
            .position(x: item.frame.midX, y: item.frame.midY)
            .accessibilityElement()
            .accessibilityLabel(item.muscle.displayName)
            .accessibilityValue(NSLocalizedString(valueKey, bundle: .module, comment: ""))
            .accessibilityHint(NSLocalizedString(hintKey, bundle: .module, comment: ""))
            .accessibilityAddTraits(traits)
            .accessibilityAction(.default) {
                onMuscleSelected?(item.muscle, .both)
            }
            .accessibilityAction(named: Text(NSLocalizedString("accessibility.hint.longPress", bundle: .module, comment: ""))) {
                onMuscleLongPressed?(item.muscle, .both)
            }
    }
}
