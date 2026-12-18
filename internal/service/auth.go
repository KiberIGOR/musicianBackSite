package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
	"github.com/golang-jwt/jwt/v4"
)

var (
	ErrLoginTaken         = errors.New("login already taken")
	ErrInvalidCredentials = errors.New("invalid login or password")
	ErrInvalidPassword    = errors.New("invalid password")
	ErrMusicianNotFound   = errors.New("musician not found")
	ErrNotImplemented     = errors.New("function not implemented")
)

//go:generate mockgen -source=auth.go -destination=../mocks/mock_user_repository.go -package=mocks
type UserRepository interface {
	//Create регистрация
	Create(ctx context.Context, login, passwordHash, role string, musicianID int) (int, error)
	//GetByLogin получение данных для авторизации
	GetByLogin(ctx context.Context, login string) (*model.User, error)
	//GetByID возвращает живого пользователя по id
	GetByID(ctx context.Context, userID int) (*model.User, error)
	//ChangePassword меняет пароль пользователя
	ChangePassword(ctx context.Context, userID int, passwordHash string) error
	GetUsers(ctx context.Context) ([]model.UserResponse, error)
	DeleteUser(ctx context.Context, userID int) error
	PatchUser(ctx context.Context, userID int, user model.UserResponse) (model.UserResponse, error)
}

type AuthService struct {
	repo      UserRepository
	secretKey string
}

func NewAuthService(repo UserRepository, key string) *AuthService {
	return &AuthService{
		repo:      repo,
		secretKey: key,
	}
}

// Claims — структура утверждений, которая включает стандартные утверждения
// и одно пользовательское — UserID
type Claims struct {
	jwt.RegisteredClaims
	UserID     int
	Role       string
	MusicianID int
}

const TokenExp = time.Hour * 24 * 30

// BuildJWTString создаёт токен и возвращает его в виде строки.
func (a *AuthService) BuildJWTString(ctx context.Context, userID int, role string, musicianID int) (string, error) {
	// создаём новый токен с алгоритмом подписи HS256 и утверждениями — Claims
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			// когда создан токен
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(TokenExp)),
		},
		// собственное утверждение
		UserID:     userID,
		Role:       role,
		MusicianID: musicianID,
	})
	// создаём строку токена
	tokenString, err := token.SignedString([]byte(a.secretKey))
	if err != nil {
		return "", err
	}
	// возвращаем строку токена
	return tokenString, nil
}

func (a *AuthService) GetJWTResponse(ctx context.Context, tokenString string) model.JWTResponse {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims,
		func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return []byte(a.secretKey), nil
		})
	if err != nil {
		return model.JWTResponse{
			UserID: -1,
		}
	}

	if !token.Valid {
		return model.JWTResponse{
			UserID: -1,
		}
	}
	return model.JWTResponse{
		UserID:     claims.UserID,
		Role:       claims.Role,
		MusicianID: claims.MusicianID,
	}
}

func hashPassword(password string) string {
	h := sha256.New()
	h.Write([]byte(password))
	return hex.EncodeToString(h.Sum(nil))
}

func compareHashAndPassword(storedHash, password string) bool {
	computed := hashPassword(password)
	if len(storedHash) != len(computed) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(storedHash), []byte(computed)) == 1
}

func (a *AuthService) Register(ctx context.Context, login, password string, role string, musicianID int) (int, error) {
	id, err := a.repo.Create(ctx, login, hashPassword(password), role, musicianID)
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return 0, ErrLoginTaken
		}
		if errors.Is(err, repository.ErrForeignKey) {
			return 0, ErrMusicianNotFound
		}
		return 0, err
	}
	return id, nil
}

func (a *AuthService) Auth(ctx context.Context, login, password string) (model.AuthResponse, error) {
	user, err := a.repo.GetByLogin(ctx, login)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.AuthResponse{}, ErrInvalidCredentials
		}
		return model.AuthResponse{}, err
	}

	if !compareHashAndPassword(user.PasswordHash, password) {
		return model.AuthResponse{}, ErrInvalidCredentials
	}
	return model.AuthResponse{
		ID:         user.ID,
		Role:       user.Role,
		MusicianID: user.MusicianID,
	}, nil
}

func (a *AuthService) EnsureActiveUser(ctx context.Context, userID int) error {
	if userID <= 0 {
		return ErrUserNotFound
	}
	_, err := a.repo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrUserNotFound
		}
		return err
	}
	return nil
}

func (a *AuthService) ChangePassword(ctx context.Context, userID int, password string) error {
	if userID <= 0 {
		return ErrUserNotFound
	}
	if strings.TrimSpace(password) == "" {
		return ErrInvalidPassword
	}
	err := a.repo.ChangePassword(ctx, userID, hashPassword(password))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrUserNotFound
		}
		return err
	}
	return nil
}
