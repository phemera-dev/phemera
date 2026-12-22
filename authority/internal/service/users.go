package service

import (
	"context"
	"errors"
	"strings"

	"github.com/The127/go-random"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/password"
	"github.com/phemera-dev/phemera/internal/secret"
)

// ErrInvalidUserName means a user name is empty, starts or ends with
// whitespace, or has NUL.
var ErrInvalidUserName = errors.New("the name must not be empty, start or end with whitespace, or contain NUL")

// ValidateUserName returns ErrInvalidUserName if userName is empty, starts or
// ends with whitespace, or has NUL, which Postgres refuses in text.
func ValidateUserName(userName string) error {
	if userName == "" || strings.TrimSpace(userName) != userName || strings.ContainsRune(userName, 0) {
		return ErrInvalidUserName
	}

	return nil
}

// UserChecker checks whether a user exists.
type UserChecker interface {
	// AnyExist reports whether a user exists.
	AnyExist(ctx context.Context) (bool, error)
}

// Users creates users and reports whether any exist.
type Users struct {
	users UserChecker
	units model.UnitFactory
	rnd   random.Service
}

// NewUsers returns Users that read from users and write in units of work
// from units. They take the salts of password hashes from rnd.
func NewUsers(users UserChecker, units model.UnitFactory, rnd random.Service) *Users {
	return &Users{users: users, units: units, rnd: rnd}
}

// AnyExist reports whether a user exists.
func (u *Users) AnyExist(ctx context.Context) (bool, error) {
	return u.users.AnyExist(ctx)
}

// CreateInitialAdmin creates the first user, with a local password. It
// returns model.ErrUsersExist if any user exists, also when another run
// creates one at the same time.
func (u *Users) CreateInitialAdmin(ctx context.Context, userName string, plaintext secret.String) error {
	err := ValidateUserName(userName)
	if err != nil {
		return err
	}

	passwordHashText, err := password.Hash(u.rnd, plaintext)
	if err != nil {
		return err
	}

	userID, err := model.NewUserID()
	if err != nil {
		return err
	}

	passwordHash := secret.New(passwordHashText)

	unit := u.units.NewUnit()
	unit.Users().AddIfNoneExist(&model.User{ID: userID, Name: userName, PasswordHash: &passwordHash})

	return unit.Commit(ctx)
}
