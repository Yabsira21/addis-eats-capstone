// Package auth implements HS256 JWT issuance/verification and single-use refresh token rotation.
package auth

import (
	"errors"
	"time"

	"github.com/addis-eats/addis-eats-capstone/internal/user"
	"github.com/golang-jwt/jwt/v5"
)

const (
	AccessTokenTTL = 15 * time.Minute
	TokenIssuer    = "addis-eats"
	TokenAudience  = "addis-eats-api"
)

// ErrInvalidToken is returned when a JWT fails signature, algorithm, or claim checks.
var ErrInvalidToken = errors.New("auth: invalid or expired token")

// Claims holds the verified JWT subject and role.
type Claims struct {
	Sub  string
	Role user.Role
}

type jwtClaims struct {
	Role user.Role `json:"role"`
	jwt.RegisteredClaims
}

// SignAccessToken creates a signed HS256 JWT with a 15-minute lifetime.
func SignAccessToken(secret, userID string, role user.Role, now time.Time) (string, error) {
	c := jwtClaims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    TokenIssuer,
			Audience:  jwt.ClaimStrings{TokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	return tok.SignedString([]byte(secret))
}

// VerifyAccessToken validates the JWT with pinned HS256 algorithm, issuer, and audience.
func VerifyAccessToken(secret, tokenStr string) (Claims, error) {
	var parsed jwtClaims
	tok, err := jwt.ParseWithClaims(
		tokenStr,
		&parsed,
		func(_ *jwt.Token) (any, error) {
			return []byte(secret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(TokenIssuer),
		jwt.WithAudience(TokenAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !tok.Valid || parsed.Subject == "" || parsed.Role == "" {
		return Claims{}, ErrInvalidToken
	}
	return Claims{Sub: parsed.Subject, Role: parsed.Role}, nil
}
