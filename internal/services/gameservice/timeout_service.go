package gameservice

import (
	"better-mchess-backend/internal/models"
	"container/heap"
	"fmt"
	"log/slog"
	"time"

	"github.com/corentings/chess/v2"
)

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

func (h *Hub) resetTicker(ticker *time.Ticker) {
	newMinDuration := h.gamesPQ.MinDuration()
	slog.Info("Timer waked up", "duration", newMinDuration)

	if newMinDuration <= 0 {
		ticker.Reset(1)
	} else {
		ticker.Reset(newMinDuration)
	}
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
			slog.Info("Ticker now checking timeouts", "minDuration", h.gamesPQ.MinDuration(), "gamesPQ", h.gamesPQ)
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
