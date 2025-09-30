package gameservice

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"container/heap"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"time"

	"github.com/corentings/chess/v2"
)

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
	heapIndex    int            `json:"-"`
}

func (lg *liveGame) GetMinDuration() time.Duration {
	var blackTime time.Duration
	var whiteTime time.Duration

	if lg.CurrentTurn == "white" {
		blackTime = lg.BlackTime
		curTime := time.Now()
		elapsedTime := curTime.Sub(lg.LastMoveTime)
		whiteTime = lg.WhiteTime - elapsedTime
	} else {
		whiteTime = lg.WhiteTime
		curTime := time.Now()
		elapsedTime := curTime.Sub(lg.LastMoveTime)
		blackTime = lg.BlackTime - elapsedTime
	}

	minValue := min(whiteTime, blackTime)
	return max(minValue, 0)
}

func (lg *liveGame) GetLiveTime(color string) time.Duration {
	if color == "white" {
		if lg.CurrentTurn == "black" {
			return lg.WhiteTime
		}

		curTime := time.Now()
		elapsedTime := curTime.Sub(lg.LastMoveTime)
		whiteTime := lg.WhiteTime - elapsedTime
		return whiteTime
	}

	if lg.CurrentTurn == "white" {
		return lg.BlackTime
	}

	curTime := time.Now()
	elapsedTime := curTime.Sub(lg.LastMoveTime)
	blackTime := lg.BlackTime - elapsedTime
	return blackTime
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

func (g *liveGame) updateCurrentTime() {
	slog.Info("Updating Current Time")
	curTime := time.Now()
	elapsedTime := curTime.Sub(g.LastMoveTime)

	if g.CurrentTurn == "white" {
		g.WhiteTime -= elapsedTime
	} else {
		g.BlackTime -= elapsedTime
	}

	g.LastMoveTime = curTime
}

func (g *liveGame) AddClient(client *Client) {
	g.mu.Lock()
	defer g.mu.Unlock()

	gameStartedBefore := g.hasGameStarted()

	slog.Info("Adding client", "userId", client.UserId, "blackId", g.BlackId)
	if g.WhiteId == client.UserId {
		slog.Info("Adding white client", "userId", client.UserId)
		g.whiteClient = client
		if g.HasBegun {
			g.updateCurrentTime()
			client.Send <- ChessMessage{
				Type: "game_started",
				Data: g,
			}
		}
	} else if g.BlackId == client.UserId {
		slog.Info("Adding black client", "userId", client.UserId)
		g.blackClient = client
		if g.HasBegun {
			g.updateCurrentTime()
			client.Send <- ChessMessage{
				Type: "game_started",
				Data: g,
			}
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

		oldMin := g.hub.gamesPQ.Peek()
		heap.Push(g.hub.gamesPQ, g)
		if g.hub.gamesPQ.Peek() != oldMin {
			g.hub.wakeTimer <- struct{}{}
		}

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
			slog.Error("invalid move data", "data", msg.Data)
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
	g.mu.Lock()
	defer g.mu.Unlock()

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
		if g.WhiteTime <= 0 {
			g.game.Resign(chess.White)
			g.EndGame(models.WinningReasonTimeout)
			return nil
		}
		g.LastMoveTime = curTime
		if g.blackClient == nil {
			slog.Error("No Black Client when making move", "blackClient", g.blackClient)
			return apperrs.ErrBadRequestBody
		}
	} else {
		g.CurrentTurn = "white"
		g.BlackTime -= elapsedTime
		g.BlackTime += g.Increment
		if g.BlackTime <= 0 {
			g.game.Resign(chess.Black)
			g.EndGame(models.WinningReasonTimeout)
			return nil
		}
		g.LastMoveTime = curTime
		if g.whiteClient == nil {
			slog.Error("No White Client when making move", "whiteClient", g.whiteClient)
			return apperrs.ErrBadRequestBody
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

	oldMin := g.hub.gamesPQ.Peek()
	heap.Fix(g.hub.gamesPQ, g.heapIndex)
	if g.hub.gamesPQ.Peek() != oldMin {
		g.hub.wakeTimer <- struct{}{}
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
