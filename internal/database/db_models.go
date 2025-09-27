package database

import (
	"better-mchess-backend/internal/models"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

type User struct {
	gorm.Model
	ID           string `gorm:"primarykey; type:uuid; default:gen_random_uuid()"`
	Username     string `gorm:"unique;not null"`
	FirstName    string `gorm:"not null"`
	LastName     string `gorm:"not null"`
	Email        string `gorm:"not null"`
	PasswordHash string `gorm:"not null"`

	WhiteGames []Game `gorm:"constraint:OnDelete:CASCADE;foreignKey:WhiteUserID"`
	BlackGames []Game `gorm:"constraint:OnDelete:CASCADE;foreignKey:BlackUserID"`

	RefreshTokens []RefreshToken
}

func (u *User) ToModel() *models.UserEntity {
	return &models.UserEntity{
		ID:        u.ID,
		Username:  u.Username,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Email:     u.Email,
		Password:  u.PasswordHash,
	}
}

func UserFromModel(u *models.UserEntity) *User {
	return &User{
		ID:           u.ID,
		Username:     u.Username,
		FirstName:    u.FirstName,
		LastName:     u.LastName,
		Email:        u.Email,
		PasswordHash: u.Password,
	}
}

type RefreshToken struct {
	gorm.Model
	ID         string    `gorm:"primarykey; type:uuid;default:gen_random_uuid()"`
	Token      string    `gorm:"uniqueIndex;not null"`
	UserID     string    `gorm:"index;not null;"`
	ExpiresAt  time.Time `gorm:"index;not null"`
	IssuedAt   time.Time `gorm:"not null"`
	DeviceInfo string
	Revoked    bool `gorm:"default:false"`

	User User `gorm:"constraint:OnDelete:CASCADE"`
}

func (r *RefreshToken) ToModel() *models.RefreshTokenEntity {
	return &models.RefreshTokenEntity{
		ID:         r.ID,
		Token:      r.Token,
		UserID:     r.UserID,
		ExpiresAt:  r.ExpiresAt,
		IssuedAt:   r.IssuedAt,
		DeviceInfo: r.DeviceInfo,
		Revoked:    r.Revoked,
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
	}
}

func RefreshTokenFromModel(r *models.RefreshTokenEntity) *RefreshToken {
	refreshToken := RefreshToken{
		ID:         r.ID,
		Token:      r.Token,
		UserID:     r.UserID,
		ExpiresAt:  r.ExpiresAt,
		IssuedAt:   r.IssuedAt,
		DeviceInfo: r.DeviceInfo,
		Revoked:    r.Revoked,
	}
	refreshToken.CreatedAt = r.CreatedAt
	refreshToken.UpdatedAt = r.UpdatedAt
	return &refreshToken
}

type Game struct {
	gorm.Model
	ID            string        `gorm:"primarykey; type:uuid;default:gen_random_uuid()"`
	WhiteUserID   string        `gorm:"not null;"`
	BlackUserID   string        `gorm:"not null;"`
	TimeFormat    string        `gorm:"not null;"`
	Moves         []models.Move `gorm:"serializer:json"`
	HasCompleted  bool          `gorm:"not null;default:false"`
	Outcome       *string
	WinningReason *models.WinningReasonString

	WhiteUser User `gorm:"foreignkey:WhiteUserID;references:ID"`
	BlackUser User `gorm:"foreignkey:BlackUserID;references:ID"`
}

func (g *Game) GetTimeFormat() (time.Duration, time.Duration, error) {
	timeSegments := strings.Split(g.TimeFormat, ":")
	if len(timeSegments) != 2 {
		return 0, 0, fmt.Errorf("invalid time format: %s", g.TimeFormat)
	}

	initialTime, err := time.ParseDuration(timeSegments[0] + "m")
	if err != nil {
		return 0, 0, err
	}

	incrementTime, err := time.ParseDuration(timeSegments[1] + "s")
	if err != nil {
		return 0, 0, err
	}

	return initialTime, incrementTime, nil
}

func (g *Game) ToModel() *models.GameEntity {
	gameEntity := &models.GameEntity{
		ID:            g.ID,
		WhiteUserID:   g.WhiteUserID,
		BlackUserID:   g.BlackUserID,
		TimeFormat:    g.TimeFormat,
		HasCompleted:  g.HasCompleted,
		Outcome:       g.Outcome,
		WinningReason: g.WinningReason,
		WhiteUsername: g.WhiteUser.Username,
		BlackUsername: g.BlackUser.Username,

		CreatedAt: g.CreatedAt,
		UpdatedAt: g.UpdatedAt,
		DeletedAt: &g.DeletedAt.Time,
	}

	gameEntity.Moves = make([]models.Move, len(g.Moves))
	for i, dbMove := range g.Moves {
		gameEntity.Moves[i] = models.Move{
			BeforeFEN: dbMove.BeforeFEN,
			AfterFEN:  dbMove.AfterFEN,
			Color:     dbMove.Color,
			Piece:     dbMove.Piece,
			From:      dbMove.From,
			To:        dbMove.To,
			San:       dbMove.San,
			Lan:       dbMove.Lan,
		}
	}

	return gameEntity
}

// GameFromModel converts a models.GameEntity struct to a database.Game struct.
func GameFromModel(g *models.GameEntity) *Game {
	game := &Game{
		ID:            g.ID,
		WhiteUserID:   g.WhiteUserID,
		BlackUserID:   g.BlackUserID,
		TimeFormat:    g.TimeFormat,
		HasCompleted:  g.HasCompleted,
		Outcome:       g.Outcome,
		WinningReason: g.WinningReason,
	}

	game.Moves = make([]models.Move, len(g.Moves))
	for i, modelMove := range g.Moves {
		game.Moves[i] = models.Move{
			BeforeFEN: modelMove.BeforeFEN,
			AfterFEN:  modelMove.AfterFEN,
			Color:     modelMove.Color,
			Piece:     modelMove.Piece,
			From:      modelMove.From,
			To:        modelMove.To,
			San:       modelMove.San,
			Lan:       modelMove.Lan,
		}
	}

	return game
}
