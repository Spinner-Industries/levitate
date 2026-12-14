package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Exercise family aliases (ADR 068): other names for a catalog family. A name
// or alias key names at most one family: an alias never shares a key with
// another catalog family's name or with any other alias, and a catalog family
// is never given a name that is another family's alias.

// maxAliasLength is the longest alias, in characters.
const maxAliasLength = 40

// FamilyAliasConflictError reports a name or alias whose key is already
// another family's name or alias.
type FamilyAliasConflictError struct {
	FamilyID string `json:"family_id"`
	Name     string `json:"name"`
}

func (e *FamilyAliasConflictError) Error() string {
	return fmt.Sprintf("%q is already the name or an alias of another exercise", e.Name)
}

// InvalidAliasError rejects an alias that is empty, too long, or the
// family's own name.
type InvalidAliasError struct {
	Alias  string
	Reason string
}

func (e *InvalidAliasError) Error() string {
	return fmt.Sprintf("alias %q %s", e.Alias, e.Reason)
}

// ErrAliasNotCatalog rejects aliases on a private family.
var ErrAliasNotCatalog = errors.New("only catalog exercise families have aliases")

// AliasKey is the key names and aliases collide on: lowercased, with
// everything but letters and digits removed, so "RDL" and "R.D.L." are one.
// Like the catalog checker's normalize_key, it keeps ASCII letters and digits
// only, which lets SQL compute the same key for family names.
func AliasKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// normalizeAliases trims and single-spaces each alias, checks its length and
// key, and drops repeats of a key already in the list.
func normalizeAliases(aliases []string, familyName string) ([]string, error) {
	nameKey := AliasKey(familyName)
	seen := map[string]bool{}
	out := []string{}
	for _, raw := range aliases {
		alias := strings.Join(strings.Fields(raw), " ")
		key := AliasKey(alias)
		switch {
		case alias == "" || key == "":
			return nil, &InvalidAliasError{Alias: raw, Reason: "must contain a letter or digit"}
		case utf8.RuneCountInString(alias) > maxAliasLength:
			return nil, &InvalidAliasError{Alias: raw, Reason: fmt.Sprintf("must be at most %d characters", maxAliasLength)}
		case key == nameKey:
			return nil, &InvalidAliasError{Alias: raw, Reason: "is the exercise's own name"}
		case seen[key]:
			continue
		}
		seen[key] = true
		out = append(out, alias)
	}
	return out, nil
}

// writeFamilyAliases gives catalog family familyID the aliases: replace
// removes the ones not listed and respells kept ones as listed; otherwise only
// the new ones are added. Call it in the transaction that holds the family's
// row lock, after any rename.
func writeFamilyAliases(ctx context.Context, tx pgx.Tx, familyID, familyName, userID string, aliases []string, replace bool) error {
	aliases, err := normalizeAliases(aliases, familyName)
	if err != nil {
		return err
	}
	if replace {
		keys := make([]string, len(aliases))
		for i, a := range aliases {
			keys[i] = AliasKey(a)
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM exercise_family_aliases WHERE family_id = $1 AND NOT (alias_key = ANY($2::text[]))`,
			familyID, keys); err != nil {
			return err
		}
	}
	var createdBy *string
	if userID != "" {
		createdBy = &userID
	}
	for _, alias := range aliases {
		key := AliasKey(alias)
		otherID, err := lookupFamily(ctx, tx,
			`SELECT id FROM exercise_families
			 WHERE id <> $1 AND is_custom = false AND deleted_at IS NULL
			   AND regexp_replace(lower(name), '[^a-z0-9]', '', 'g') = $2
			 ORDER BY created_at, id LIMIT 1`,
			familyID, key)
		if err != nil {
			return err
		}
		if otherID != "" {
			return &FamilyAliasConflictError{FamilyID: otherID, Name: alias}
		}
		// A key already held by this family is kept (and respelled when
		// replacing); held by another family it is a conflict.
		written, err := lookupFamily(ctx, tx,
			`INSERT INTO exercise_family_aliases (family_id, alias, alias_key, created_by)
			 VALUES ($1, $2, $3, $4)
			 ON CONFLICT (alias_key) DO UPDATE SET alias = CASE WHEN $5 THEN EXCLUDED.alias ELSE exercise_family_aliases.alias END
			 WHERE exercise_family_aliases.family_id = EXCLUDED.family_id
			 RETURNING family_id`,
			familyID, alias, key, createdBy, replace)
		if err != nil {
			return err
		}
		if written == "" {
			ownerID, err := aliasOwner(ctx, tx, key)
			if err != nil {
				return err
			}
			return &FamilyAliasConflictError{FamilyID: ownerID, Name: alias}
		}
	}
	return nil
}

// aliasOwner returns the family holding the alias key, or "".
func aliasOwner(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	return lookupFamily(ctx, tx, `SELECT family_id FROM exercise_family_aliases WHERE alias_key = $1`, key)
}
