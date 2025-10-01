package services

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"better-mchess-backend/internal/repositories"
)

type UserService interface {
	GetUser(id string) (*models.UserEntity, error)
	GetUserByUsername(username string) (*models.UserEntity, error)
	SearchUser(query string) ([]*models.UserEntity, error)
	CreateUser(user *models.UserEntity) (*models.UserEntity, error)
	UpdateUser(user *models.UserEntity) error
	DeleteUser(id string) error
}

type userService struct {
	repo repositories.UserRepository
}

func NewUserService(repo repositories.UserRepository) UserService {
	return &userService{repo: repo}
}

func (s *userService) GetUser(id string) (*models.UserEntity, error) {
	user, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}

	return user, nil
}

func (s *userService) GetUserByUsername(username string) (*models.UserEntity, error) {
	user, err := s.repo.FindByUsername(username)
	if err != nil {
		return nil, err
	}

	return user, nil
}

func (s *userService) SearchUser(query string) ([]*models.UserEntity, error) {
	users, err := s.repo.SearchUser(query)
	if err != nil {
		return nil, err
	}

	return users, nil
}

func (s *userService) CreateUser(user *models.UserEntity) (*models.UserEntity, error) {
	if user.Password == "" {
		return nil, apperrs.ErrBadRequestBody
	}

	hashedPassword, err := HashPassword(user.Password)
	if err != nil {
		return nil, err
	}
	user.Password = hashedPassword

	createdUser, err := s.repo.Create(user)
	if err != nil {
		return nil, err
	}

	return createdUser, nil
}

func (s *userService) UpdateUser(user *models.UserEntity) error {
	err := s.repo.Update(user)
	if err != nil {
		return err
	}

	return nil
}

func (s *userService) DeleteUser(id string) error {
	err := s.repo.Delete(id)
	if err != nil {
		return err
	}

	return nil
}
