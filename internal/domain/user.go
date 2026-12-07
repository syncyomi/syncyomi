package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
)

const passwordStampLength = 16

var (
	ErrUserExists   = errors.New("a user already exists")
	ErrUserNotFound = errors.New("no such user")

	ErrNoAppearanceChange = errors.New("color_theme or mode is required")
	ErrInvalidColorTheme  = errors.New("color_theme must be 1 to 32 lowercase letters, digits or hyphens")
	ErrInvalidMode        = errors.New("mode must be light, dark or system")
)

var colorThemePattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

type UserRepo interface {
	GetUserCount(ctx context.Context) (int, error)
	FindByUsername(ctx context.Context, username string) (*User, error)
	FindFirst(ctx context.Context) (*User, error)
	StoreFirst(ctx context.Context, user User) error
	UpdatePassword(ctx context.Context, id int, hash, stamp string) error
	RehashPassword(ctx context.Context, id int, oldHash, newHash string) (bool, error)
	FindAppearance(ctx context.Context, id int) (Appearance, error)
	UpdateAppearance(ctx context.Context, id int, update AppearanceUpdate) (Appearance, error)
}

type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Password string `json:"password"`
	Stamp    string `json:"-"`
}

func (u User) PasswordStamp() string {
	if u.Stamp != "" {
		return u.Stamp
	}

	return u.LegacyPasswordStamp()
}

func (u User) LegacyPasswordStamp() string {
	sum := sha256.Sum256([]byte(u.Password))
	return hex.EncodeToString(sum[:])[:passwordStampLength]
}

type Appearance struct {
	ColorTheme string `json:"color_theme"`
	Mode       string `json:"mode"`
}

type AppearanceUpdate struct {
	ColorTheme *string `json:"color_theme"`
	Mode       *string `json:"mode"`
}

func (u AppearanceUpdate) Validate() error {
	if u.ColorTheme == nil && u.Mode == nil {
		return ErrNoAppearanceChange
	}
	if u.ColorTheme != nil && !colorThemePattern.MatchString(*u.ColorTheme) {
		return ErrInvalidColorTheme
	}
	if u.Mode != nil {
		switch *u.Mode {
		case "light", "dark", "system":
		default:
			return ErrInvalidMode
		}
	}

	return nil
}
