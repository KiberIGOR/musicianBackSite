package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/service"
	"github.com/go-chi/chi/v5"
)

type ctxKey string

const (
	KeyUserID      ctxKey = "user_id"
	KeyJWTResponse ctxKey = "jwt_Response"
)

type AuthService interface {
	GetJWTResponse(ctx context.Context, tokenString string) model.JWTResponse
	EnsureActiveUser(ctx context.Context, userID int) error
}

type MusicianService interface {
	GetMusicianIDBySlug(ctx context.Context, slug string) (int, error)
}

var auth AuthService
var musician MusicianService
var adminPassword string

func Initialize(a AuthService, m MusicianService, password string) {
	auth = a
	musician = m
	adminPassword = password
}

func ensureActiveUser(w http.ResponseWriter, r *http.Request, userID int) bool {
	err := auth.EnsureActiveUser(r.Context(), userID)
	if err == nil {
		return true
	}
	if errors.Is(err, service.ErrUserNotFound) {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return false
	}
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	return false
}

func tokenFromHeader(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
}

func AuthUserMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := tokenFromHeader(r)
		if token == "" {
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}

		jwtResponse := auth.GetJWTResponse(r.Context(), token)
		if jwtResponse.UserID < 0 {
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		if !ensureActiveUser(w, r, jwtResponse.UserID) {
			return
		}

		slug := chi.URLParam(r, "slug")
		musicianID, err := musician.GetMusicianIDBySlug(r.Context(), slug)
		if err != nil {
			if errors.Is(err, service.ErrMusicianNotFound) {
				http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
				return
			}
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		if musicianID != jwtResponse.MusicianID && jwtResponse.Role != "ADMIN" {
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		if jwtResponse.Role == "ADMIN" {
			jwtResponse.MusicianID = musicianID
		}
		ctx := context.WithValue(r.Context(), KeyJWTResponse, jwtResponse)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func AuthAdminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := tokenFromHeader(r)
		password := strings.TrimSpace(r.Header.Get("Password"))
		if token == "" && password == "" {
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}

		jwtResponse := auth.GetJWTResponse(r.Context(), token)
		if jwtResponse.UserID < 0 && password != adminPassword {
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		if jwtResponse.UserID >= 0 && password != adminPassword && !ensureActiveUser(w, r, jwtResponse.UserID) {
			return
		}

		if jwtResponse.Role != "ADMIN" && password != adminPassword {
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		ctx := r.Context()
		if jwtResponse.Role == "ADMIN" {
			ctx = context.WithValue(r.Context(), KeyJWTResponse, jwtResponse)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
