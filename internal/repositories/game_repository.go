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
	GetGameStatsForUser(userID string) (*models.GameStats, error)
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
	result := r.db.Preload("WhiteUser").Preload("BlackUser").Where("id = ?", id).First(&game)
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
	result := r.db.Preload("WhiteUser").
		Preload("BlackUser").
		Where("white_user_id = ? OR black_user_id = ?", userID, userID).
		Order("created_at desc").
		Find(&games)
	if result.Error != nil {
		return nil, apperrs.ErrDatabaseError
	}

	var gameEntities []*models.GameEntity
	for _, dbGame := range games {
		gameEntities = append(gameEntities, dbGame.ToModel())
	}

	return gameEntities, nil
}

func (r *gameRepositoryImpl) GetGameStatsForUser(userID string) (*models.GameStats, error) {
	var stats models.GameStats
	err := r.db.Model(&database.Game{}).
		Select(`
            SUM(CASE
                    WHEN outcome = '1-0' AND white_user_id = ? THEN 1
                    WHEN outcome = '0-1' AND black_user_id = ? THEN 1
                    ELSE 0
                END) as wins,
            SUM(CASE
                    WHEN outcome = '1-0' AND black_user_id = ? THEN 1
                    WHEN outcome = '0-1' AND white_user_id = ? THEN 1
                    ELSE 0
                END) as losses,
            SUM(CASE
                    WHEN outcome = '1/2-1/2' THEN 1
                    ELSE 0
                END) as draws
        `, userID, userID, userID, userID).
		Where("white_user_id = ? OR black_user_id = ?", userID, userID).
		Scan(&stats).Error

	return &stats, err
}
