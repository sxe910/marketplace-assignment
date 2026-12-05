package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	issuer   = "eneba-marketplace"
	audience = "eneba-marketplace-api"
	TokenTTL = 24 * time.Hour
)

// Tokens issues and checks HS256 JWTs. They are sent as
// "Authorization: Bearer …", which avoids cookies, so there are no
// cross-site cookie or CSRF problems between the Vercel and Render domains.
type Tokens struct {
	secret []byte
	now    func() time.Time
}

func NewTokens(secret []byte) *Tokens {
	return &Tokens{secret: secret, now: time.Now}
}

func (t *Tokens) Issue(userID int64) (string, error) {
	now := t.now()
	claims := jwt.RegisteredClaims{
		Issuer:    issuer,
		Subject:   strconv.FormatInt(userID, 10),
		Audience:  jwt.ClaimStrings{audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(TokenTTL)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
}

var ErrInvalidToken = errors.New("invalid token")

// maxTokenLen bounds the work spent on a garbage Authorization header; real
// tokens are about 250 bytes.
const maxTokenLen = 2048

// Parse verifies the signature, algorithm, issuer, audience, expiry and
// issue time, and returns the user id.
func (t *Tokens) Parse(token string) (int64, error) {
	if len(token) > maxTokenLen {
		return 0, ErrInvalidToken
	}
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), // no "alg: none" or key confusion
		jwt.WithIssuer(issuer),
		jwt.WithAudience(audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(), // a token "issued" in the future is forged or from a broken clock
		jwt.WithTimeFunc(t.now),
	)
	if err != nil {
		return 0, ErrInvalidToken
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalidToken
	}
	return id, nil
}
