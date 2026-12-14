package db

// ResolveLaterality picks the laterality a write stores from the request's
// laterality and the older is_bilateral flag, given the row's current value
// ("" when creating). A laterality in the request wins. is_bilateral=true means
// bilateral; is_bilateral=false keeps a one-sided current value (so an old
// client resaving a left-only exercise doesn't lose the side) and is otherwise
// unilateral. With neither, the current value stays, or bilateral on create.
func ResolveLaterality(laterality *string, isBilateral *bool, current string) string {
	if laterality != nil {
		return *laterality
	}
	if isBilateral != nil {
		if *isBilateral {
			return "bilateral"
		}
		switch current {
		case "unilateral", "left", "right":
			return current
		}
		return "unilateral"
	}
	if current == "" {
		return "bilateral"
	}
	return current
}

