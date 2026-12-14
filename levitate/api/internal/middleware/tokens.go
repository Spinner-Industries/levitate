package middleware

import (
	authkitdb "github.com/Spinner-Industries/levitate/auth-kit/db"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The issuer and audience every Levitate JWT carries (#3389), so a token
// another app signed with the same secret is refused.
const (
	TokenIssuer   = "levitate-api"
	TokenAudience = "levitate"
)

// Tokens is the one TokenConfig Levitate signs and checks its JWTs with: the
// issuer, the audience, and each user's token generation, which a sign-out
// everywhere, a suspension or a role change bumps to revoke their sessions.
//
// Unscoped tokens are still accepted: every session signed before #3389, and
// the ten-year service tokens provision-admin-token.sh and
// provision-catalog-cleaner-secret.sh minted, carry neither claim. They are
// still subject to the generation, and the scripts now mint scoped tokens, so
// AcceptUnscoped can go once those are re-minted.
func Tokens(pool *pgxpool.Pool) authmiddleware.TokenConfig {
	return authmiddleware.TokenConfig{
		Issuer:         TokenIssuer,
		Audience:       TokenAudience,
		AcceptUnscoped: true,
		Generation:     authkitdb.TokenGenerationLookup(pool),
	}
}
