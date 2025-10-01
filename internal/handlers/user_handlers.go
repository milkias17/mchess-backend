package handlers

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"better-mchess-backend/internal/services"
	"better-mchess-backend/internal/services/gameservice"
	"net/http"

	"github.com/labstack/echo/v4"
)

type UserHandler struct {
	userService services.UserService
	gameService gameservice.GameService
}

func NewUserHandler(
	userService services.UserService,
	gameService gameservice.GameService,
) *UserHandler {
	return &UserHandler{
		userService: userService,
		gameService: gameService,
	}
}

func (h *UserHandler) RegisterSignUpRoute(e *echo.Group) {
	e.POST("", h.CreateUser)
}

func (h *UserHandler) RegisterRoutes(e *echo.Group) {
	e.GET("/:id", h.GetUserByID)
	e.GET("/search", h.SearchUser)
	e.GET("/:id/game-stats", h.GetUserGameStats)
	e.GET("/:id/games", h.GetUserGames)
	e.PUT("/:id", h.UpdateUser)
	e.DELETE("/:id", h.DeleteUser)
}

func (h *UserHandler) GetUserGames(c echo.Context) error {
	userId := c.Param("id")
	if userId == "" {
		return c.String(http.StatusBadRequest, "Missing user ID")
	}

	games, err := h.gameService.GetGamesForUser(userId)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, games)
}

func (h *UserHandler) GetUserGameStats(c echo.Context) error {
	userId := c.Param("id")
	if userId == "" {
		return c.String(http.StatusBadRequest, "Missing user ID")
	}

	gameStats, err := h.gameService.GetGameStats(userId)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, gameStats)
}

func (h *UserHandler) GetUserByID(c echo.Context) error {
	id := c.Param("id")

	if id == "" {
		return c.String(http.StatusBadRequest, "Missing user ID")
	}

	user, err := h.userService.GetUser(id)
	if err != nil {
		return err
	}

	if user == nil {
		return apperrs.ErrUserNotFound
	}

	return c.JSON(http.StatusOK, user)
}

func (h *UserHandler) SearchUser(c echo.Context) error {
	query := c.QueryParam("q")
	if query == "" {
		return c.NoContent(http.StatusBadRequest)
	}

	users, err := h.userService.SearchUser(query)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, users)
}

func (h *UserHandler) CreateUser(c echo.Context) error {
	user := new(models.UserEntity)
	if err := c.Bind(user); err != nil {
		return err
	}
	user, err := h.userService.CreateUser(user)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, user)
}

func (h *UserHandler) UpdateUser(c echo.Context) error {
	id := c.Param("id")
	if id == "" {
		return c.String(http.StatusBadRequest, "Missing user ID")
	}

	user := new(models.UserEntity)
	if err := c.Bind(user); err != nil {
		return err
	}
	user.ID = id

	err := h.userService.UpdateUser(user)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, user)
}

func (h *UserHandler) DeleteUser(c echo.Context) error {
	id := c.Param("id")

	if id == "" {
		return c.String(http.StatusBadRequest, "Missing user ID")
	}

	err := h.userService.DeleteUser(id)
	if err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}
