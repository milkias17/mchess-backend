package repositories

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/database"
	"better-mchess-backend/internal/models"
	"errors"

	"gorm.io/gorm"
)

var (
	ErrRefreshTokenRevoked = errors.New("refresh token revoked")
)

type AuthRepository interface {
	GetRefreshToken(identifier string, opts ...string) (*models.RefreshTokenEntity, error)
	GetRefreshTokenByUserId(userId string) (*models.RefreshTokenEntity, error)
	GetAllRefreshTokens(userId string) ([]*models.RefreshTokenEntity, error)
	AddRefreshToken(newToken *models.RefreshTokenEntity) (*string, error)
	ClearRefreshToken(refreshTokenId string) error
	ClearAllRefreshTokens(userId string) error
}

type authRepositoryImpl struct {
	db *gorm.DB
}

func NewAuthRepository(db *gorm.DB) AuthRepository {
	return &authRepositoryImpl{db: db}
}

func (r *authRepositoryImpl) GetRefreshToken(
	identifier string, opts ...string,
) (*models.RefreshTokenEntity, error) {
	var refreshToken database.RefreshToken
	var result *gorm.DB
	if len(opts) == 0 {
		result = r.db.First(&refreshToken, "id = ?", identifier)
	} else {
		userId := opts[0]
		result = r.db.Where("user_id = ? AND id = ?", userId, identifier).First(&refreshToken)
	}

	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, apperrs.ErrDatabaseError
	}
	return refreshToken.ToModel(), nil
}

func (r *authRepositoryImpl) GetRefreshTokenByUserId(
	userId string,
) (*models.RefreshTokenEntity, error) {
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

func (r *authRepositoryImpl) GetAllRefreshTokens(
	userId string,
) ([]*models.RefreshTokenEntity, error) {
	var refreshTokens []*database.RefreshToken
	result := r.db.Where("user_id = ?", userId).Find(&refreshTokens)
	if result.Error != nil {
		return nil, apperrs.ErrDatabaseError
	}

	var refreshTokenEntities []*models.RefreshTokenEntity
	for _, rToken := range refreshTokens {
		refreshTokenEntities = append(refreshTokenEntities, rToken.ToModel())
	}
	return refreshTokenEntities, nil
}

func (r *authRepositoryImpl) AddRefreshToken(
	newToken *models.RefreshTokenEntity,
) (*string, error) {
	refreshToken := database.RefreshTokenFromModel(newToken)

	result := r.db.Create(&refreshToken)

	if result.Error != nil {
		return nil, apperrs.ErrDatabaseError
	}

	return &refreshToken.Token, nil
}

func (r *authRepositoryImpl) ClearRefreshToken(refreshTokenId string) error {
	result := r.db.Unscoped().Where("id = ?", refreshTokenId).
		Delete(&database.RefreshToken{})
	if result.Error != nil {
		return apperrs.ErrDatabaseError
	}

	return nil
}

func (r *authRepositoryImpl) ClearAllRefreshTokens(userId string) error {
	result := r.db.Unscoped().Where("user_id = ?", userId).
		Delete(&database.RefreshToken{})
	if result.Error != nil {
		return apperrs.ErrDatabaseError
	}

	return nil
}
