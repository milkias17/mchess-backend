package repositories

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/database"
	"better-mchess-backend/internal/models"
	"strings"

	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UserRepository interface {
	Create(user *models.UserEntity) (*models.UserEntity, error)
	FindByID(id string) (*models.UserEntity, error)
	FindByUsername(username string) (*models.UserEntity, error)
	SearchUser(query string) ([]*models.UserEntity, error)
	Update(user *models.UserEntity) error
	Delete(id string) error
}

type userRepositoryImpl struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepositoryImpl{db: db}
}

func (r *userRepositoryImpl) Create(user *models.UserEntity) (*models.UserEntity, error) {
	dbUser := database.UserFromModel(user)
	result := r.db.Create(&dbUser)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
			return nil, apperrs.ErrUserAlreadyExists
		}
		return nil, apperrs.ErrDatabaseError
	}
	return dbUser.ToModel(), nil
}

func (r *userRepositoryImpl) FindByID(id string) (*models.UserEntity, error) {
	var user database.User
	result := r.db.First(&user, "id = ?", id)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, apperrs.ErrUserNotFound
		}
		return nil, apperrs.ErrDatabaseError
	}

	return user.ToModel(), nil
}

func (r *userRepositoryImpl) FindByUsername(username string) (*models.UserEntity, error) {
	var user database.User
	result := r.db.First(&user, "username = ?", username)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, apperrs.ErrUserNotFound
		}
		return nil, apperrs.ErrDatabaseError
	}
	return user.ToModel(), nil
}

func (r *userRepositoryImpl) SearchUser(
	query string,
) ([]*models.UserEntity, error) {
	var dbUsers []database.User
	if strings.TrimSpace(query) == "" {
		return nil, apperrs.ErrBadRequestBody
	}

	pattern := "%" + query + "%"
	result := r.db.Select("id", "username", "first_name", "last_name").
		Where("username ILIKE ?", pattern).
		Or("first_name ILIKE ?", pattern).
		Or("last_name ILIKE ?", pattern).
		Find(&dbUsers)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, apperrs.ErrUserNotFound
		}
		return nil, apperrs.ErrDatabaseError
	}

	var users []*models.UserEntity
	for _, dbUser := range dbUsers {
		users = append(users, dbUser.ToModel())
	}

	return users, nil
}

func (r *userRepositoryImpl) FindByEmail(email string) (*models.UserEntity, error) {
	var user models.UserEntity
	result := r.db.First(&user, "email = ?", email)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, apperrs.ErrUserNotFound
		}
		return nil, apperrs.ErrDatabaseError
	}
	return &user, nil
}

func (r *userRepositoryImpl) Update(user *models.UserEntity) error {
	dbUser := database.UserFromModel(user)
	result := r.db.Model(&dbUser).Clauses(clause.Returning{}).Updates(dbUser)
	if result.Error != nil {
		return apperrs.ErrDatabaseError
	}
	*user = *dbUser.ToModel()
	return nil
}

func (r *userRepositoryImpl) Delete(id string) error {
	result := r.db.Delete(&database.User{}, "id = ?", id)
	if result.Error != nil {
		return apperrs.ErrDatabaseError
	}
	return nil
}
