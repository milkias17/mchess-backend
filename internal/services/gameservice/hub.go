package gameservice

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"container/heap"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/corentings/chess/v2"
	"github.com/google/uuid"
)

type Hub struct {
	mu                 sync.RWMutex
	games              map[string]*liveGame
	gamesPQ            *GamePQ
	Register           chan *Client
	Unregister         chan *Client
	spectatorBroadcast chan *BroadcastMessage
	playersBroadcast   chan *BroadcastMessage
	wakeTimer          chan struct{}
	gameService        GameService
}

func NewHub() *Hub {
	gamesPQ := &GamePQ{}
	heap.Init(gamesPQ)

	return &Hub{
		games:              make(map[string]*liveGame),
		gamesPQ:            gamesPQ,
		Register:           make(chan *Client),
		Unregister:         make(chan *Client),
		spectatorBroadcast: make(chan *BroadcastMessage),
		playersBroadcast:   make(chan *BroadcastMessage, 1),
		wakeTimer:          make(chan struct{}),
	}
}

func (h *Hub) SetGameService(gameService GameService) {
	h.gameService = gameService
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
	h.mu.Lock()
	defer h.mu.Unlock()
	h.games[game.Id] = game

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

			if game.whiteClient != nil {
				game.whiteClient.Send <- msg.Data
			}
			if game.blackClient != nil {
				game.blackClient.Send <- msg.Data
			}

			if msg.Data.Type == "game_ended" {
				h.RemoveGame(msg.GameId)
			}
		}
	}
}
