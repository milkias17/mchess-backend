package gameservice

import (
	"log/slog"
	"strings"
	"time"
)

type ChessMessage struct {
	Type string      `json:"type"`
	Game *liveGame   `json:"game"`
	Data interface{} `json:"data"`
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

type BroadcastMessage struct {
	GameId string
	Data   ChessMessage
}

type RegisterClientRequest struct {
	Client     *Client
	GameConfig *GameConfig
}
