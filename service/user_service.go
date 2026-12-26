package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/gaurav2025-gv/mv/models"
	"github.com/gaurav2025-gv/mv/repository"
	"github.com/gaurav2025-gv/mv/auth" 
	"golang.org/x/crypto/bcrypt"
)

const RefreshTokenTTL = 7 * 24 * time.Hour

var ErrEmailTaken = errors.New("email already registered")
var ErrInvalidCredentials = errors.New("invalid email or password")

type UserService struct {
	Repo *repository.UserRepository
}

func (s *UserService) Signup(ctx context.Context, name, email, password string) (int64, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	id, err := s.Repo.Create(ctx, name, email, string(hash))
	if err != nil {
		if strings.Contains(err.Error(), "23505") {
			return 0, ErrEmailTaken
		}
		return 0, err
	}
	return id, nil
}
func (s *UserService) Login(ctx context.Context,email,password string) (*models.User,error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.Repo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}
	return user, nil
}

func (s *UserService) GetByID(ctx context.Context, id int64) (*models.User, error) {
	return s.Repo.GetByID(ctx, id)
}

func (s *UserService) IssueRefreshToken(ctx context.Context, userID int64) (string, error) {
	raw, hash, err := auth.GenerateRefreshToken()
	if err != nil {
		return "", err
	}
	if err := s.Repo.SaveRefreshToken(ctx, userID, hash, time.Now().Add(RefreshTokenTTL)); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *UserService) Refresh(ctx context.Context, rawToken string) (*models.User, string, error) {
	oldHash := auth.HashToken(rawToken)
	newRaw, newHash, err := auth.GenerateRefreshToken()
	if err != nil {
		return nil, "", err
	}
	userID, err := s.Repo.RotateRefreshToken(ctx, oldHash, newHash, time.Now().Add(RefreshTokenTTL))
	if err != nil {
		return nil, "", err
	}
	user, err := s.Repo.GetByID(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	return user, newRaw, nil
}

func (s *UserService) Logout(ctx context.Context, rawToken string) error {
	return s.Repo.RevokeRefreshToken(ctx, auth.HashToken(rawToken))
}