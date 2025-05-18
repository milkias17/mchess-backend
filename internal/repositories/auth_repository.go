package repositories

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/database"
	"better-mchess-backend/internal/models"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrRefreshTokenRevoked = errors.New("refresh token revoked")
)

type AuthRepository interface {
	GetRefreshToken(userId string) (*models.RefreshTokenEntity, error)
	UpdateRefreshToken(userId string, newToken *models.RefreshTokenEntity) (*string, error)
	ClearRefreshToken(userId string, token string) error
}

type authRepositoryImpl struct {
	db *gorm.DB
}

func NewAuthRepository(db *gorm.DB) AuthRepository {
	return &authRepositoryImpl{db: db}
}

func (r *authRepositoryImpl) GetRefreshToken(userId string) (*models.RefreshTokenEntity, error) {
	var refreshToken database.RefreshToken
	result := r.db.First(&refreshToken, "user_id = ?", userId)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, apperrs.ErrDatabaseError
	}
	return refreshToken.ToModel(), nil
}

func (r *authRepositoryImpl) UpdateRefreshToken(
	userId string,
	newToken *models.RefreshTokenEntity,
) (*string, error) {
	refreshToken := database.RefreshTokenFromModel(newToken)

	result := r.db.Clauses(clause.OnConflict{
		DoNothing: true,
	}).Create(&refreshToken)

	if result.Error != nil {
		return nil, apperrs.ErrDatabaseError
	}

	return &refreshToken.Token, nil
}

func (r *authRepositoryImpl) ClearRefreshToken(userId string, token string) error {
	result := r.db.Unscoped().Where("user_id = ? AND token = ?", userId, token).
		Delete(&database.RefreshToken{})
	if result.Error != nil {
		return apperrs.ErrDatabaseError
	}

	return nil
}
