package service

import (
	"context"
	"errors"
	"strings"

	"github.com/gaurav2025-gv/mv/repository"
	"golang.org/x/crypto/bcrypt"
)

var ErrEmailTaken = errors.New("email already registered")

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
