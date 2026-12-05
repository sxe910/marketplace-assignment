// Package auth handles registration, login, password hashing (argon2id) and
// the JWTs that authenticate API requests.
package auth

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/httpx"
)

const (
	MinPasswordLen = 8
	MaxPasswordLen = 128 // argon2 has no length limit; this just bounds the work
	maxEmailLen    = 254
)

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type Session struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type Service struct {
	q      *db.Queries
	hasher *Hasher
	tokens *Tokens
	// Verified when the email is unknown, so a login for a missing account
	// takes as long as a wrong password and doesn't reveal which emails exist.
	dummyHash string
}

func NewService(q *db.Queries, hasher *Hasher, tokens *Tokens) (*Service, error) {
	dummy, err := hasher.Hash(context.Background(), "timing-equalizer-password")
	if err != nil {
		return nil, err
	}
	return &Service{q: q, hasher: hasher, tokens: tokens, dummyHash: dummy}, nil
}

var (
	errInvalidCredentials = httpx.NewError(http.StatusUnauthorized, "invalid_credentials", "wrong email or password")
	errEmailTaken         = httpx.NewError(http.StatusConflict, "email_taken", "an account with this email already exists")
)

func normalizeEmail(raw string) (string, error) {
	email := strings.TrimSpace(raw)
	if len(email) > maxEmailLen {
		return "", httpx.NewError(http.StatusUnprocessableEntity, "invalid_email", "email is too long")
	}
	addr, err := mail.ParseAddress(email)
	// ParseAddress accepts "Name <a@b>"; require a bare address.
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return "", httpx.NewError(http.StatusUnprocessableEntity, "invalid_email", "enter a valid email address")
	}
	return email, nil
}

func validatePassword(pw string) error {
	if len(pw) < MinPasswordLen {
		return httpx.NewError(http.StatusUnprocessableEntity, "weak_password", "password must be at least 8 characters")
	}
	if len(pw) > MaxPasswordLen {
		return httpx.NewError(http.StatusUnprocessableEntity, "invalid_password", "password must be at most 128 characters")
	}
	return nil
}

func (s *Service) Register(ctx context.Context, email, password string) (Session, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return Session{}, err
	}
	if err := validatePassword(password); err != nil {
		return Session{}, err
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return Session{}, err
	}
	u, err := s.q.CreateUser(ctx, db.CreateUserParams{Email: email, PasswordHash: hash})
	if db.IsUniqueViolation(err, db.ConstraintUsersEmail) {
		return Session{}, errEmailTaken
	}
	if err != nil {
		return Session{}, err
	}
	return s.session(u.ID, u.Email)
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	u, err := s.q.GetUserByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, db.ErrNoRows) {
		_, _ = s.hasher.Verify(ctx, password, s.dummyHash)
		return Session{}, errInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}
	ok, err := s.hasher.Verify(ctx, password, u.PasswordHash)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errInvalidCredentials
	}
	return s.session(u.ID, u.Email)
}

func (s *Service) Me(ctx context.Context, userID int64) (User, error) {
	u, err := s.q.GetUserByID(ctx, userID)
	if errors.Is(err, db.ErrNoRows) {
		return User{}, errUnauthorized
	}
	if err != nil {
		return User{}, err
	}
	return User{ID: u.ID, Email: u.Email}, nil
}

func (s *Service) session(id int64, email string) (Session, error) {
	tok, err := s.tokens.Issue(id)
	if err != nil {
		return Session{}, err
	}
	return Session{Token: tok, User: User{ID: id, Email: email}}, nil
}

// ---------------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------------

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// POST /api/auth/register
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.DecodeJSON(r, &c); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s, err := h.svc.Register(r.Context(), c.Email, c.Password)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, s)
}

// POST /api/auth/login
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.DecodeJSON(r, &c); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s, err := h.svc.Login(r.Context(), c.Email, c.Password)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s)
}

// GET /api/me
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	u, err := h.svc.Me(r.Context(), MustUserID(r.Context()))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, u)
}
