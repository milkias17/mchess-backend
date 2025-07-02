package handlers

import (
	// apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/services"
	// "strconv"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

var (
	upgrader = websocket.Upgrader{}
)

type GameHandler struct {
	gameService services.GameService
}

func NewGameHandler(gameService services.GameService) *GameHandler {
	return &GameHandler{
		gameService: gameService,
	}
}

func (h *GameHandler) RegisterRoutes(e *echo.Group) {
	e.GET("/live/:id", h.LiveGame)
}

func (h *GameHandler) LiveGame(c echo.Context) error {
	id := c.Param("id")

	// _, err = h.gameService.GetGameByID(id)
	// if err != nil {
	// 	return apperrs.ErrGameNotFound
	// }

	ws, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}

	defer ws.Close()

	return c.String(200, "Hello, World! "+id)
}
