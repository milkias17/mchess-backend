package gameservice

import (
	"log/slog"

	"github.com/gorilla/websocket"
)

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
