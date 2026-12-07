package handler

import (
	"context"

	"github.com/SlawaBE/go-final-diploma/internal/model"
)

type TokenService interface {
	BuildJWTString(userID uint64) (string, error)
}

type UserRepository interface {
	SaveUser(ctx context.Context, user *model.User) error
	GetUserByLogin(ctx context.Context, login string) (*model.User, error)
}
