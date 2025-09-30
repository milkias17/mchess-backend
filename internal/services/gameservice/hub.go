package gameservice

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"container/heap"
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
		return time.Minute * 3, time.Second * 2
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

// use a PQ for game timeout scheduling
type GamePQ []*liveGame

func (h GamePQ) Len() int {
	return len(h)
}

func (h GamePQ) Less(i, j int) bool {
	gameI := h[i]
	gameJ := h[j]

	return gameI.GetMinDuration() < gameJ.GetMinDuration()
}

func (h GamePQ) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].heapIndex = i
	h[j].heapIndex = j
}

func (h *GamePQ) Push(x any) {
	game := x.(*liveGame)
	game.heapIndex = len(*h)
	*h = append(*h, game)
}

func (h *GamePQ) Pop() any {
	old := *h
	n := len(old)
	game := old[n-1]
	game.heapIndex = -1
	*h = old[0 : n-1]
	return game
}

func (h *GamePQ) Peek() *liveGame {
	if h.Len() == 0 {
		return nil
	}

	return (*h)[0]
}

func (h *GamePQ) MinDuration() time.Duration {
	game := h.Peek()
	if game == nil {
		return -1
	}

	return game.GetMinDuration()
}

func (h *GamePQ) Remove(i int) {
	if i == 0 {
		game := heap.Pop(h).(*liveGame)
		game.hub.wakeTimer <- struct{}{}
		return
	}

	old := *h
	oldMin := old.Peek()
	n := len(old)
	if i < 0 || i >= n {
		return
	}

	h.Swap(i, n-1)
	*h = old[0 : n-1]

	if i < len(*h) {
		heap.Fix(h, i)
		if h.Peek() != oldMin {
			h.Peek().hub.wakeTimer <- struct{}{}
		}
	}
}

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

// func (h *Hub) startTimeoutChecker(interval time.Duration) {
// 	ticker := time.NewTicker(interval)
// 	go func() {
// 		for range ticker.C {
// 			h.mu.RLock()
// 			for _, game := range h.games {
// 				if !game.HasBegun {
// 					continue
// 				}
// 				if game.BlackTime == 0 || game.WhiteTime == 0 {
// 					if game.BlackTime == 0 {
// 						game.game.Resign(chess.Black)
// 					} else {
// 						game.game.Resign(chess.White)
// 					}
//
// 					game.EndGame(models.WinningReasonTimeout)
// 				}
// 			}
// 		}
// 		h.mu.RUnlock()
// 	}()
// }

func (h *Hub) resetTicker(ticker *time.Ticker) {
	newMinDuration := h.gamesPQ.MinDuration()
	slog.Info("Timer waked up", "duration", newMinDuration)
	ticker.Reset(newMinDuration)
}

func (h *Hub) StartTimeoutChecker() {
	h.mu.Lock()
	tickerDuration := time.Hour
	if h.gamesPQ.Len() != 0 {
		tickerDuration = h.gamesPQ.MinDuration()
	}
	ticker := time.NewTicker(tickerDuration)
	h.mu.Unlock()
	defer ticker.Stop()

	fmt.Println("Timeout Checker Running")
	for {
		select {
		case _ = <-ticker.C:
			shouldReset := false
			h.mu.Lock()
			slog.Info("Ticker now checking timeouts", "minDuration", h.gamesPQ.MinDuration())
			fmt.Println(h.gamesPQ.MinDuration())
			for h.gamesPQ.Len() > 0 && h.gamesPQ.MinDuration() <= 0 {
				shouldReset = true
				game := heap.Pop(h.gamesPQ).(*liveGame)
				if game.BlackTime <= 0 {
					game.game.Resign(chess.Black)
				} else {
					game.game.Resign(chess.White)
				}
				game.EndGame(models.WinningReasonTimeout)
			}
			slog.Info(
				"Ticker finished checking",
				"shouldReset",
				shouldReset && h.gamesPQ.Len() != 0,
			)
			if h.gamesPQ.Len() == 0 {
				slog.Info("Resetting ticker to 1 hour")
				ticker.Reset(time.Hour)
			} else if shouldReset {
				newMinDuration := h.gamesPQ.MinDuration()
				slog.Info("Resetting ticker to", "minDuration", newMinDuration)
				ticker.Reset(newMinDuration)
			}
			h.mu.Unlock()
		case <-h.wakeTimer:
			h.mu.Lock()
			h.resetTicker(ticker)
			h.mu.Unlock()
		}
	}
}
