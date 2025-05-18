package database

import (
	"better-mchess-backend/internal/models"
	"time"

	"gorm.io/gorm"
)

type User struct {
	gorm.Model
	ID           string `gorm:"primarykey; type:uuid; default:gen_random_uuid()"`
	Username     string `gorm:"unique;not null"`
	FirstName    string `gorm:"not null"`
	LastName     string `gorm:"not null"`
	Email        string `gorm:"not null"`
	PasswordHash string `gorm:"not null"`

	RefreshTokens []RefreshToken
}

func (u *User) ToModel() *models.UserEntity {
	return &models.UserEntity{
		ID:        u.ID,
		Username:  u.Username,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Email:     u.Email,
		Password:  u.PasswordHash,
	}
}

func UserFromModel(u *models.UserEntity) *User {
	return &User{
		ID:        u.ID,
		Username:  u.Username,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Email:     u.Email,
		PasswordHash: u.Password,
	}
}

type RefreshToken struct {
	gorm.Model
	Token      string    `gorm:"uniqueIndex;not null"`
	UserID     string    `gorm:"index;not null;"`
	ExpiresAt  time.Time `gorm:"index;not null"`
	IssuedAt   time.Time `gorm:"not null"`
	DeviceInfo string
	Revoked    bool `gorm:"default:false"`

	User User `gorm:"constraint:OnDelete:CASCADE"`
}

func (r *RefreshToken) ToModel() *models.RefreshTokenEntity {
	return &models.RefreshTokenEntity{
		ID:         r.ID,
		Token:      r.Token,
		UserID:     r.UserID,
		ExpiresAt:  r.ExpiresAt,
		IssuedAt:   r.IssuedAt,
		DeviceInfo: r.DeviceInfo,
		Revoked:    r.Revoked,
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
	}
}

func RefreshTokenFromModel(r *models.RefreshTokenEntity) *RefreshToken {
	refreshToken := RefreshToken{
		Token:      r.Token,
		UserID:     r.UserID,
		ExpiresAt:  r.ExpiresAt,
		IssuedAt:   r.IssuedAt,
		DeviceInfo: r.DeviceInfo,
		Revoked:    r.Revoked,
	}
	refreshToken.CreatedAt = r.CreatedAt
	refreshToken.UpdatedAt = r.UpdatedAt
	return &refreshToken
}
