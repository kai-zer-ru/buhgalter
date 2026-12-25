package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	appmw "github.com/kai-zer-ru/buhgalter/internal/middleware"
)

type ctxKey string

const AuthContextKey ctxKey = "auth"

type Scope struct {
	UserID      string
	FamilyID    string
	PrincipalID string
	Role        string
	MemberIDs   []string
}

func (s Scope) InFamily() bool { return s.FamilyID != "" }

func (s Scope) IsOwner() bool { return s.Role == "owner" }

// OwnerIDs is the visible set: the person, plus the family principal when in a group.
func (s Scope) OwnerIDs() []string {
	if s.UserID == "" {
		return nil
	}
	if s.PrincipalID == "" || s.PrincipalID == s.UserID {
		return []string{s.UserID}
	}
	return []string{s.UserID, s.PrincipalID}
}

type AuthInfo struct {
	User      User
	SessionID string
	Token     string
	APIToken  bool
	Scope     Scope
}

func ExtractToken(r *http.Request) string {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	auth := r.Header.Get("Authorization")
	if after, ok := strings.CutPrefix(auth, "Bearer "); ok {
		return strings.TrimSpace(after)
	}
	return ""
}

func RequireAuth(store *db.Handle) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ExtractToken(r)
			if token == "" {
				app_error.WriteR(w, r, http.StatusUnauthorized, app_error.Unauthorized)
				return
			}

			sqlDB := store.DB()
			session, sessionUser, err := LookupSessionWithUser(r.Context(), sqlDB, token)
			if err == nil {
				if RejectIfNotActive(w, r, sessionUser.Status) {
					return
				}
				info := AuthInfo{User: *sessionUser, SessionID: session.ID, Token: token}
				ctx := context.WithValue(r.Context(), AuthContextKey, withScope(r.Context(), sqlDB, info))
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			userID, err := LookupAPIToken(r.Context(), sqlDB, token)
			if err != nil {
				app_error.WriteR(w, r, http.StatusUnauthorized, app_error.Unauthorized)
				return
			}
			user, err := LoadUser(r.Context(), sqlDB, userID)
			if err != nil {
				writeUserLoadError(w, r, err)
				return
			}
			if RejectIfNotActive(w, r, user.Status) {
				return
			}
			info := AuthInfo{User: *user, Token: token, APIToken: true}
			ctx := context.WithValue(r.Context(), AuthContextKey, withScope(r.Context(), sqlDB, info))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info, ok := Require(w, r)
		if !ok {
			return
		}
		if !info.User.IsAdmin {
			app_error.WriteR(w, r, http.StatusForbidden, app_error.Forbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func FromContext(ctx context.Context) (AuthInfo, bool) {
	v, ok := ctx.Value(AuthContextKey).(AuthInfo)
	return v, ok
}

func Require(w http.ResponseWriter, r *http.Request) (AuthInfo, bool) {
	info, ok := FromContext(r.Context())
	if !ok {
		app_error.WriteR(w, r, http.StatusUnauthorized, app_error.Unauthorized)
		return AuthInfo{}, false
	}
	return info, true
}

func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(IdleTimeout.Seconds()),
	})
}

func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func ClientIP(r *http.Request) string {
	return appmw.ClientIP(r)
}
