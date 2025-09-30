package gameservice

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/corentings/chess/v2"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type ChessMessage struct {
	Type string      `json:"type"`
	Game *liveGame   `json:"game"`
	Data interface{} `json:"data"`
}

type RegisterClientRequest struct {
	Client     *Client
	GameConfig *GameConfig
}

type GameConfig struct {
	TimeFormat string
}

func (g *GameConfig) GetTimeAndIncrement() (time.Duration, time.Duration) {
	timeFormat := g.TimeFormat
	if timeFormat == "" {
		timeFormat = "3+2"
	}

	parts := strings.Split(timeFormat, "+")
	if len(parts) != 2 {
		slog.Error("invalid", "timeFormat", timeFormat)
		return time.Minute * 3, time.Second * 2
	}

	totalTime, err := time.ParseDuration(parts[0] + "m")
	if err != nil {
		slog.Error("invalid", "timeFormat", timeFormat)
		return time.Minute * 3, time.Second * 2
	}
	increment, err := time.ParseDuration(parts[1] + "s")
	if err != nil {
		slog.Error("invalid", "timeFormat", timeFormat)
		return 0, 0
	}
	return totalTime, increment
}

type Client struct {
	Conn   *websocket.Conn
	GameId string
	UserId string
	Send   chan ChessMessage
	Hub    *Hub
}

func (c *Client) ReadPump() {
	defer func() {
		c.Conn.Close()
	}()

	for {
		var msg ChessMessage
		err := c.Conn.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(
				err,
				websocket.CloseGoingAway,
				websocket.CloseAbnormalClosure,
			) {
				slog.Error("error", "msg", err)
			}
			break
		}
		game, err := c.Hub.GetGame(c.GameId)
		if err != nil {
			slog.Error("game not found for client", "userId", c.UserId)
			break
		}
		err = game.HandleMessage(c, msg)
		if err != nil {
			slog.Error("HandleMessage error", "msg", err)
			break
		}
	}
}

func (c *Client) WritePump() {
	defer func() {
		c.Conn.Close()
	}()

	for msg := range c.Send {
		err := c.Conn.WriteJSON(msg)
		if err != nil {
			break
		}
	}
}

type BroadcastMessage struct {
	GameId string
	Data   ChessMessage
}

type Hub struct {
	mu                 sync.RWMutex
	games              map[string]*liveGame
	Register           chan *Client
	Unregister         chan *Client
	spectatorBroadcast chan *BroadcastMessage
	playersBroadcast   chan *BroadcastMessage
	gameService        GameService
}

func NewHub() *Hub {
	return &Hub{
		games:              make(map[string]*liveGame),
		Register:           make(chan *Client),
		Unregister:         make(chan *Client),
		spectatorBroadcast: make(chan *BroadcastMessage),
		playersBroadcast:   make(chan *BroadcastMessage, 1),
	}
}

func (h *Hub) SetGameService(gameService *GameService) {
	h.gameService = *gameService
}

func (h *Hub) CreateGame(gameConfig *GameConfig) *liveGame {
	initialTime, increment := gameConfig.GetTimeAndIncrement()
	game := &liveGame{
		Id:          uuid.New().String(),
		hub:         h,
		TotalTime:   initialTime,
		Increment:   increment,
		WhiteTime:   initialTime,
		CurrentTurn: "white",
		BlackTime:   initialTime,
		HasBegun:    false,
		game:        chess.NewGame(),
		createdAt:   time.Now(),
	}
	h.SetGame(game.Id, game)
	return game
}

func (h *Hub) GetGame(gameId string) (*liveGame, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	game, ok := h.games[gameId]
	if !ok {
		return nil, apperrs.ErrGameNotFound
	}
	return game, nil
}

func (h *Hub) SetGame(gameId string, game *liveGame) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.games[gameId] = game
}

func (h *Hub) RemoveGame(gameId string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.games, gameId)
}

func (h *Hub) startTimeoutChecker(interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for range ticker.C {
			h.mu.RLock()
			for _, game := range h.games {
				if !game.HasBegun {
					continue
				}
				if game.BlackTime == 0 || game.WhiteTime == 0 {
					if game.BlackTime == 0 {
						game.game.Resign(chess.Black)
					} else {
						game.game.Resign(chess.White)
					}

					game.EndGame(models.WinningReasonTimeout)
				}
			}
		}
		h.mu.RUnlock()
	}()
}

func (h *Hub) Run() {
	fmt.Println("Hub running")
	for {
		select {
		case client := <-h.Register:
			slog.Info("Registering client", "userId", client.UserId)
			if sGame, err := h.GetGame(client.GameId); err == nil {
				sGame.AddClient(client)
				slog.Info(
					"Client registered",
					"userId",
					client.UserId,
					"white client",
					sGame.whiteClient,
					"black client",
					sGame.blackClient,
				)
			}
		case client := <-h.Unregister:
			slog.Info("Unregistering client", "userId", client.UserId)
			if game, err := h.GetGame(client.GameId); err == nil {
				game.RemoveClient(client)
				close(client.Send)
			}
		case msg := <-h.spectatorBroadcast:
			slog.Info("Spectator broadcast", "msg", msg)
			game, err := h.GetGame(msg.GameId)
			if err != nil {
				continue
			}
			for _, client := range game.spectators {
				client.Send <- msg.Data
			}
		case msg := <-h.playersBroadcast:
			slog.Info("Players broadcast", "msg", msg)
			game, err := h.GetGame(msg.GameId)
			if err != nil {
				continue
			}
			game.whiteClient.Send <- msg.Data
			game.blackClient.Send <- msg.Data

			if msg.Data.Type == "game_ended" {
				h.RemoveGame(msg.GameId)
			}
		}
	}
}
