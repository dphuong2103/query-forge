package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/orca/query-forge/internal/db/sqlc"
)

type contextKey string

const adminContextKey contextKey = "admin_user"

type AdminIdentity struct {
	SessionID   uuid.UUID `json:"-"`
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type Service struct {
	queries      *sqlc.Queries
	cookieName   string
	cookieSecure bool
	sessionTTL   time.Duration
	logger       *slog.Logger
}

func NewService(queries *sqlc.Queries, cookieName string, cookieSecure bool, sessionTTL time.Duration, logger *slog.Logger) *Service {
	if cookieName == "" {
		cookieName = "qf_admin_session"
	}
	if sessionTTL <= 0 {
		sessionTTL = 24 * time.Hour
	}
	return &Service{
		queries:      queries,
		cookieName:   cookieName,
		cookieSecure: cookieSecure,
		sessionTTL:   sessionTTL,
		logger:       logger,
	}
}

func FromContext(ctx context.Context) (AdminIdentity, bool) {
	id, ok := ctx.Value(adminContextKey).(AdminIdentity)
	return id, ok
}

func (s *Service) AuthenticateRequest(r *http.Request) (AdminIdentity, error) {
	c, err := r.Cookie(s.cookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return AdminIdentity{}, errors.New("missing session cookie")
	}
	tokenHash := HashSessionToken(strings.TrimSpace(c.Value))
	row, err := s.queries.GetActiveSessionWithUser(r.Context(), tokenHash)
	if err != nil {
		return AdminIdentity{}, err
	}
	return AdminIdentity{
		SessionID:   row.SessionID,
		ID:          row.AdminUserID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		Role:        row.Role,
		ExpiresAt:   row.ExpiresAt,
	}, nil
}

func (s *Service) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, err := s.AuthenticateRequest(r)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		ctx := context.WithValue(r.Context(), adminContextKey, identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Service) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		writeJSONError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	user, err := s.queries.GetAdminUserByEmail(r.Context(), email)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) && s.logger != nil {
			s.logger.Error("admin_login_lookup_failed", "email", email, "error", err.Error())
		}
		writeJSONError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if !user.IsActive {
		writeJSONError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	ok, err := VerifyPassword(req.Password, user.PasswordHash)
	if err != nil || !ok {
		writeJSONError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	rawToken, tokenHash, err := GenerateSessionToken()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	expiresAt := time.Now().UTC().Add(s.sessionTTL)
	sess, err := s.queries.CreateAdminSession(r.Context(), sqlc.CreateAdminSessionParams{
		AdminUserID: user.ID,
		TokenHash:   tokenHash,
		ExpiresAt:   expiresAt,
		IpAddress:   r.RemoteAddr,
		UserAgent:   r.UserAgent(),
	})
	if err != nil {
		if s.logger != nil {
			s.logger.Error("admin_session_create_failed", "email", email, "error", err.Error())
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(s.sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"admin": AdminIdentity{
			SessionID:   sess.ID,
			ID:          user.ID,
			Email:       user.Email,
			DisplayName: user.DisplayName,
			Role:        user.Role,
			ExpiresAt:   expiresAt,
		},
	})
}

func (s *Service) HandleMe(w http.ResponseWriter, r *http.Request) {
	identity, ok := FromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"admin": identity})
}

func (s *Service) HandleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.cookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		tokenHash := HashSessionToken(strings.TrimSpace(c.Value))
		_ = s.queries.RevokeAdminSessionByTokenHash(r.Context(), tokenHash)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
