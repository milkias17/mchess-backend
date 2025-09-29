package services

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"better-mchess-backend/internal/repositories"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/corentings/chess/v2"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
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

type liveGame struct {
	mu           sync.Mutex     `json:"-"`
	Id           string         `json:"id"`
	HasBegun     bool           `json:"has_begun"`
	TotalTime    time.Duration  `json:"total_time"`
	Increment    time.Duration  `json:"increment"`
	LastMoveTime time.Time      `json:"last_move_time"`
	WhiteTime    time.Duration  `json:"white_time"`
	BlackTime    time.Duration  `json:"black_time"`
	CurrentTurn  string         `json:"current_turn"`
	WhiteId      string         `json:"white_id"`
	BlackId      string         `json:"black_id"`
	whiteClient  *Client        `json:"-"`
	blackClient  *Client        `json:"-"`
	spectators   []*Client      `json:"-"`
	Moves        []*models.Move `json:"moves,omitempty"`
	hub          *Hub           `json:"-"`
	game         *chess.Game    `json:"-"`
	createdAt    time.Time      `json:"-"`
}

func (lg *liveGame) MarshalJSON() ([]byte, error) {
	lg.mu.Lock()
	defer lg.mu.Unlock()

	type Alias liveGame

	obj, err := json.Marshal(&struct {
		*Alias
		TotalTimeMs int64 `json:"total_time_ms"`
		IncrementMs int64 `json:"increment_ms"`
		WhiteTimeMs int64 `json:"white_time_ms"`
		BlackTimeMs int64 `json:"black_time_ms"`
	}{
		Alias:       (*Alias)(lg),
		TotalTimeMs: lg.TotalTime.Milliseconds(),
		IncrementMs: lg.Increment.Milliseconds(),
		WhiteTimeMs: lg.WhiteTime.Milliseconds(),
		BlackTimeMs: lg.BlackTime.Milliseconds(),
	})
	if err != nil {
		return nil, err
	}
	return obj, nil
}

func (g *liveGame) hasGameStarted() bool {
	return g.WhiteId != "" && g.BlackId != ""
}

func (g *liveGame) AddClient(client *Client) {
	g.mu.Lock()
	defer g.mu.Unlock()

	gameStartedBefore := g.hasGameStarted()

	slog.Info("Adding client", "userId", client.UserId, "blackId", g.BlackId)
	if g.WhiteId == client.UserId {
		slog.Info("Adding white client", "userId", client.UserId)
		g.whiteClient = client
		client.Send <- ChessMessage{
			Type: "game_started",
			Data: g,
		}
	} else if g.BlackId == client.UserId {
		slog.Info("Adding black client", "userId", client.UserId)
		g.blackClient = client
		client.Send <- ChessMessage{
			Type: "game_started",
			Data: g,
		}
	} else if g.WhiteId != "" && g.BlackId != "" {
		slog.Info("Adding spectator", "userId", client.UserId)
		g.spectators = append(g.spectators, client)
	} else if g.WhiteId == "" && g.BlackId == "" {
		slog.Info("Adding random client", "userId", client.UserId)
		randNum := rand.Intn(2)
		if randNum == 0 {
			g.WhiteId = client.UserId
			g.whiteClient = client
		} else {
			g.BlackId = client.UserId
			g.blackClient = client
		}
	} else if g.WhiteId == "" {
		slog.Info("Setting white client", "userId", client.UserId)
		g.WhiteId = client.UserId
		g.whiteClient = client
	} else {
		slog.Info("Setting black client", "userId", client.UserId)
		g.BlackId = client.UserId
		g.blackClient = client
	}

	if !gameStartedBefore && g.hasGameStarted() {
		slog.Info("Broadcasting game started", "gameId", g.Id)
		if g.hub == nil {
			slog.Error("Hub is nil", "gameId", g.Id)
			return
		}
		if g.hub.playersBroadcast == nil {
			slog.Error("playersBroadcast is nil", "gameId", g.Id)
			return
		}

		g.HasBegun = true
		g.LastMoveTime = time.Now()
		g.hub.playersBroadcast <- &BroadcastMessage{
			GameId: g.Id,
			Data: ChessMessage{
				Type: "game_started",
				Data: g,
			},
		}
		slog.Info("Broadcasting game sent", "gameId", g.Id)

	}
}

func (g *liveGame) RemoveClient(client *Client) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.whiteClient == client {
		g.whiteClient = nil
	}
	if g.blackClient == client {
		g.blackClient = nil
	}
	for i, spectator := range g.spectators {
		if spectator == client {
			g.spectators = append(g.spectators[:i], g.spectators[i+1:]...)
			break
		}
	}
}

func (g *liveGame) HandleMessage(client *Client, msg ChessMessage) error {
	slog.Info("Handling", "message type", msg.Type)
	switch msg.Type {
	case "move":
		var move models.Move

		jsonBytes, err := json.Marshal(msg.Data)
		if err != nil {
			slog.Error("invalid move data: %v", msg.Data)
			return apperrs.ErrBadRequestBody
		}

		err = json.Unmarshal(jsonBytes, &move)

		if err != nil {
			slog.Error("invalid move data: %v", msg.Data)
			return apperrs.ErrBadRequestBody
		}

		return g.HandleMove(client, &move)
	case "resignation":
		slog.Info("Resignation", "gameId", g.Id)
		g.mu.Lock()

		switch client.UserId {
		case g.WhiteId:
			g.game.Resign(chess.White)
		case g.BlackId:
			g.game.Resign(chess.Black)
		}

		g.mu.Unlock()
		g.EndGame(models.WinningReasonResignation)
	}

	return nil
}

func (g *liveGame) HandleMove(client *Client, move *models.Move) error {
	curTime := time.Now()

	var clientId string
	if g.CurrentTurn == "white" {
		clientId = g.WhiteId
	} else {
		clientId = g.BlackId
	}

	slog.Info(
		"Move Info",
		"current_turn",
		g.CurrentTurn,
		g.CurrentTurn+" id",
		clientId,
		"ClientId",
		client.UserId,
	)
	if (g.CurrentTurn == "white" && g.WhiteId != client.UserId) ||
		(g.CurrentTurn == "black" && g.BlackId != client.UserId) {
		if g.CurrentTurn == "white" {
			slog.Error(
				"bad request",
				"current_turn",
				g.CurrentTurn,
				"client_user_id",
				client.UserId,
				"required_user_id",
				g.WhiteId,
			)
		} else {
			slog.Error(
				"bad request",
				"current_turn",
				g.CurrentTurn,
				"client_user_id",
				client.UserId,
				"required_user_id",
				g.BlackId,
			)
		}
		return apperrs.ErrBadRequestBody
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	err := g.game.PushNotationMove(move.San, chess.AlgebraicNotation{}, nil)
	if err != nil {
		slog.Error("Error pushing move", "err", err)
		return apperrs.ErrBadRequestBody
	}

	g.Moves = append(g.Moves, move)
	elapsedTime := curTime.Sub(g.LastMoveTime)
	if g.CurrentTurn == "white" {
		g.CurrentTurn = "black"
		g.WhiteTime -= elapsedTime
		g.WhiteTime += g.Increment
		g.LastMoveTime = curTime
		if g.blackClient == nil {
			slog.Error("No Black Client when making move", "blackClient", g.blackClient)
			return apperrs.ErrBadRequestBody
		}
	} else {
		g.CurrentTurn = "white"
		g.BlackTime -= elapsedTime
		g.BlackTime += g.Increment
		g.LastMoveTime = curTime
		if g.whiteClient == nil {
			slog.Error("No White Client when making move", "whiteClient", g.whiteClient)
			return apperrs.ErrBadRequestBody
		}
		g.whiteClient.Send <- ChessMessage{
			Type: "move",
			Game: g,
			Data: move,
		}
	}

	g.hub.playersBroadcast <- &BroadcastMessage{
		GameId: g.Id,
		Data: ChessMessage{
			Type: "move",
			Game: g,
			Data: move,
		},
	}

	if outcome := g.game.Outcome(); outcome != chess.NoOutcome {
		slog.Info("Game ended", "gameId", g.Id, "outcome", outcome)
		g.EndGame(models.WinningReasonCheckmate)
	}

	return nil
}

func (g *liveGame) EndGame(reason models.WinningReasonString) *models.GameEntity {
	outcome := g.game.Outcome()
	if outcome == chess.NoOutcome {
		slog.Error("End game called when game hasn't ended yet", "outcome", outcome)
	}

	timeFormat := fmt.Sprintf("%.2f+%.1f", g.TotalTime.Minutes(), g.Increment.Seconds())
	gameMoves := make([]models.Move, len(g.Moves))
	for i, move := range g.Moves {
		if move != nil {
			gameMoves[i] = *move
		}
	}

	outcomeString := outcome.String()
	gameEntity := models.GameEntity{
		WhiteUserID:   g.WhiteId,
		BlackUserID:   g.BlackId,
		TimeFormat:    timeFormat,
		Moves:         gameMoves,
		HasCompleted:  true,
		Outcome:       &outcomeString,
		WinningReason: &reason,
		CreatedAt:     g.createdAt,
	}

	dbGameEntity, err := g.hub.gameService.CreateGame(&gameEntity)
	if err != nil {
		slog.Error("Error creating game", "err", err)
	}

	g.hub.playersBroadcast <- &BroadcastMessage{
		GameId: g.Id,
		Data: ChessMessage{
			Type: "game_ended",
			Data: dbGameEntity,
		},
	}

	return dbGameEntity
}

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
