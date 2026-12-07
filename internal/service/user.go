package service

import (
	"context"
	"errors"
	"strings"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/KiberIGOR/musicianBackSite/internal/repository"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrInvalidUser  = errors.New("invalid user")
)

type UserStore interface {
	GetUsers(ctx context.Context) ([]model.UserResponse, error)
	DeleteUser(ctx context.Context, userID int) error
	PatchUser(ctx context.Context, userID int, user model.UserResponse) (model.UserResponse, error)
}

type UserService struct {
	repo UserStore
}

func NewUserService(repo UserStore) *UserService {
	return &UserService{
		repo: repo,
	}
}

func (u *UserService) DeleteUser(ctx context.Context, userID int) error {
	if userID <= 0 {
		return ErrUserNotFound
	}
	err := u.repo.DeleteUser(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrUserNotFound
		}
		return err
	}
	return nil
}

func (u *UserService) GetUsers(ctx context.Context) ([]model.UserResponse, error) {
	users, err := u.repo.GetUsers(ctx)
	if err != nil {
		return nil, err
	}
	return users, nil
}

func (u *UserService) PatchUser(ctx context.Context, userID int, bodyReq model.UserResponse) (model.UserResponse, error) {
	if userID <= 0 {
		return model.UserResponse{}, ErrUserNotFound
	}
	bodyReq.Login = strings.TrimSpace(bodyReq.Login)
	if err := validateUser(bodyReq); err != nil {
		return model.UserResponse{}, err
	}
	user, err := u.repo.PatchUser(ctx, userID, bodyReq)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.UserResponse{}, ErrUserNotFound
		}
		if errors.Is(err, repository.ErrConflict) {
			return model.UserResponse{}, ErrLoginTaken
		}
		if errors.Is(err, repository.ErrForeignKey) {
			return model.UserResponse{}, ErrMusicianNotFound
		}
		return model.UserResponse{}, err
	}
	return user, nil
}

func validateUser(user model.UserResponse) error {
	if user.Login == "" || (user.Role != "ADMIN" && user.Role != "MUSICIAN") {
		return ErrInvalidUser
	}
	if user.Role == "MUSICIAN" && user.MusicianID <= 0 {
		return ErrInvalidUser
	}
	return nil
}
