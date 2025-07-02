package repositories

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/database"
	"better-mchess-backend/internal/models"
	"errors"

	"gorm.io/gorm"
)

var (
	ErrGameNotFound = errors.New("game not found")
)

type GameRepository interface {
	CreateGame(game *models.GameEntity) (*models.GameEntity, error)
	FindGameByID(id string) (*models.GameEntity, error)
	UpdateGame(game *models.GameEntity) error
	FindGamesForUser(userID string) ([]*models.GameEntity, error)
}

type gameRepositoryImpl struct {
	db *gorm.DB
}

func NewGameRepository(db *gorm.DB) GameRepository {
	return &gameRepositoryImpl{db: db}
}

func (r *gameRepositoryImpl) CreateGame(game *models.GameEntity) (*models.GameEntity, error) {
	dbGame := database.GameFromModel(game)

	result := r.db.Create(&dbGame)
	if result.Error != nil {
		return nil, apperrs.ErrDatabaseError
	}

	return dbGame.ToModel(), nil
}

func (r *gameRepositoryImpl) FindGameByID(id string) (*models.GameEntity, error) {
	var game database.Game
	result := r.db.First(&game, id)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, ErrGameNotFound
		}
		return nil, apperrs.ErrDatabaseError
	}

	return game.ToModel(), nil
}

func (r *gameRepositoryImpl) UpdateGame(game *models.GameEntity) error {
	dbGame := database.GameFromModel(game)

	result := r.db.Save(&dbGame)
	if result.Error != nil {
		return apperrs.ErrDatabaseError
	}

	return nil
}

func (r *gameRepositoryImpl) FindGamesForUser(userID string) ([]*models.GameEntity, error) {
	var games []*database.Game
	result := r.db.Where("white_user_id = ? OR black_user_id = ?", userID, userID).Find(&games)
	if result.Error != nil {
		return nil, apperrs.ErrDatabaseError
	}

	var gameEntities []*models.GameEntity
	for _, dbGame := range games {
		gameEntities = append(gameEntities, dbGame.ToModel())
	}

	return gameEntities, nil
}
