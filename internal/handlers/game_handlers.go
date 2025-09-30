package handlers

import (
	"better-mchess-backend/internal/services"
	"better-mchess-backend/internal/services/gameservice"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	echojwt "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
)

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
	}
	hub = gameservice.NewHub()
)

type GameHandler struct {
	gameService gameservice.GameService
}

func NewGameHandler(gameService gameservice.GameService) *GameHandler {
	hub.SetGameService(gameService)
	return &GameHandler{
		gameService: gameService,
	}
}

func (h *GameHandler) RegisterRoutes(
	e *echo.Group,
	httpMiddleware echojwt.Config,
	websocketMiddleware echojwt.Config,
) {
	go hub.Run()
	go hub.StartTimeoutChecker()
	e.GET("/live/:id", h.LiveGame)
	e.POST("/live", h.CreateLiveGame, echojwt.WithConfig(httpMiddleware))
	e.GET("/:id", h.GetCompletedGame, echojwt.WithConfig(httpMiddleware))

	fmt.Println("Registered Routes!")
}

type liveGameCreateRequest struct {
	TimeFormat string `json:"time_format"`
}

func (h *GameHandler) GetCompletedGame(c echo.Context) error {
	id := c.Param("id")

	game, err := h.gameService.GetGameByID(id)
	if err != nil {
		return err
	}

	if game.HasCompleted {
		return c.JSON(http.StatusOK, game)
	}

	return c.NoContent(http.StatusNoContent)
}

func (h *GameHandler) CreateLiveGame(c echo.Context) error {
	var req liveGameCreateRequest
	if err := c.Bind(&req); err != nil {
		return err
	}

	gameConfig := &gameservice.GameConfig{
		TimeFormat: req.TimeFormat,
	}

	game := hub.CreateGame(gameConfig)

	return c.JSON(200, game)
}

func (h *GameHandler) LiveGame(c echo.Context) error {
	id := c.Param("id")

	ws, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		slog.Error(fmt.Sprintf("WebSocket upgrade failed: %v", err))
		return err
	}
	defer ws.Close()
	slog.Info("Websocket Upgraded. Waiting for token message....")

	_, tokenMsg, err := ws.ReadMessage()
	if err != nil {
		slog.Error(fmt.Sprintf("Failed to read token message from WebSocket: %v", err))
		ws.WriteMessage(
			websocket.TextMessage,
			[]byte("Authentication failed: Could not read token."),
		)
		return nil
	}

	tokenString := string(tokenMsg)
	secretKey := services.GetSecretKey()

	var user *services.JwtCustomClaims
	token, err := jwt.ParseWithClaims(
		tokenString,
		&services.JwtCustomClaims{},
		func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
			}
			return secretKey, nil
		},
	)

	if err != nil || !token.Valid {
		slog.Error(fmt.Sprintf("JWT validation failed for WebSocket client: %v", err))
		ws.WriteMessage(
			websocket.TextMessage,
			[]byte("Authentication failed: Invalid or expired token."),
		)
		return nil
	}

	user, ok := token.Claims.(*services.JwtCustomClaims)
	if !ok {
		slog.Error("Failed to assert custom claims from authenticated JWT.")
		ws.WriteMessage(
			websocket.TextMessage,
			[]byte("Authentication failed: Invalid claims format."),
		)
		return nil
	}

	slog.Info(
		fmt.Sprintf(
			"User %s successfully authenticated via WebSocket for game ID %s",
			user.Subject,
			id,
		),
	)

	client := &gameservice.Client{
		Conn:   ws,
		GameId: id,
		UserId: user.Subject,
		Hub:    hub,
		Send:   make(chan gameservice.ChessMessage),
	}

	hub.Register <- client
	slog.Info("LiveGame Registered")

	defer func() {
		hub.Unregister <- client
	}()

	go client.WritePump()

	client.ReadPump()

	return nil
}
