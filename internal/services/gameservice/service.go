package gameservice

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"better-mchess-backend/internal/repositories"
)

type GameService interface {
	CreateGame(game *models.GameEntity) (*models.GameEntity, error)
	GetGameByID(id string) (*models.GameEntity, error)
	UpdateGameState(game *models.GameEntity) error
	GetGamesForUser(userID string) ([]*models.GameEntity, error)
	GetGameStats(userID string) (*models.GameStats, error)
}

type gameService struct {
	repo repositories.GameRepository
}

func NewGameService(repo repositories.GameRepository) GameService {
	return &gameService{repo: repo}
}

func (s *gameService) GetGameStats(userID string) (*models.GameStats, error) {
	gameStats, err := s.repo.GetGameStatsForUser(userID)
	if err != nil {
		return nil, err
	}

	return gameStats, nil
}

func (s *gameService) CreateGame(game *models.GameEntity) (*models.GameEntity, error) {
	createdGame, err := s.repo.CreateGame(game)
	if err != nil {
		return nil, err
	}
	return createdGame, nil
}

func (s *gameService) GetGameByID(id string) (*models.GameEntity, error) {
	game, err := s.repo.FindGameByID(id)
	if err != nil {
		if err == repositories.ErrGameNotFound {
			return nil, apperrs.ErrGameNotFound
		}
		return nil, err
	}
	return game, nil
}

func (s *gameService) UpdateGameState(game *models.GameEntity) error {
	err := s.repo.UpdateGame(game)
	if err != nil {
		return err
	}
	return nil
}

func (s *gameService) GetGamesForUser(userID string) ([]*models.GameEntity, error) {
	games, err := s.repo.FindGamesForUser(userID)
	if err != nil {
		return nil, err
	}
	return games, nil
}
