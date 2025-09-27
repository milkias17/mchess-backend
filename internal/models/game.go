package models

import "time"

type Move struct {
	BeforeFEN string `json:"before"`
	AfterFEN  string `json:"after"`
	Color     string `json:"color"`
	Piece     string `json:"piece"`
	From      string `json:"from"`
	To        string `json:"to"`
	San       string `json:"san"`
	Lan       string `json:"lan"`
}

type WinningReasonString string

const (
	WinningReasonCheckmate   WinningReasonString = "checkmate"
	WinningReasonResignation WinningReasonString = "resignation"
	WinningReasonTimeout     WinningReasonString = "timeout"
)

type GameEntity struct {
	ID            string               `json:"id"`
	WhiteUserID   string               `json:"white_user_id"`
	BlackUserID   string               `json:"black_user_id"`
	TimeFormat    string               `json:"time_format"`
	Moves         []Move               `json:"moves"`
	HasCompleted  bool                 `json:"has_completed"`
	Outcome       *string              `json:"winner,omitempty"`
	WinningReason *WinningReasonString `json:"winning_reason,omitempty"`
	WhiteUsername string               `json:"white_username"`
	BlackUsername string               `json:"black_username"`

	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

type GameStats struct {
	Wins   int64 `json:"wins"`
	Losses int64 `json:"losses"`
	Draws  int64 `json:"draws"`
}
