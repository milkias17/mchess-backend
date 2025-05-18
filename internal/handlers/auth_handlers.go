package handlers

import (
	"better-mchess-backend/internal/services"

	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
)

type AuthHandler struct {
	authService services.AuthService
}

func NewAuthHandler(authService services.AuthService) *AuthHandler {
	return &AuthHandler{
		authService: authService,
	}
}

func (h *AuthHandler) RegisterRoutes(e *echo.Group) {
	e.POST("/login", h.LoginUser)
	e.POST("/refresh-token", h.RefreshToken)
}

func (h *AuthHandler) RegisterMiddlewares(e *echo.Group) {
	secretKey := services.GetSecretKey()
	e.Use(echojwt.WithConfig(echojwt.Config{
		SigningKey:    secretKey,
		SigningMethod: jwt.SigningMethodHS512.Name,
	}))

}

type loginUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *AuthHandler) LoginUser(c echo.Context) error {
	var req loginUserRequest
	if err := c.Bind(&req); err != nil {
		return c.String(http.StatusBadRequest, "bad request")
	}

	aToken, rToken, err := h.authService.LoginUser(req.Username, req.Password)
	if err != nil {
		return err
	}

	cookie := http.Cookie{
		Name:     "refresh_token",
		Value:    rToken,
		Expires:  time.Now().AddDate(0, 1, 0),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteNoneMode,
		Secure:   true,
	}

	c.SetCookie(&cookie)

	return c.JSON(http.StatusOK, map[string]string{
		"access_token": aToken,
	})
}

type refreshTokenRequest struct {
	UserId string `json:"user_id"`
}

func (h *AuthHandler) RefreshToken(c echo.Context) error {
	var req refreshTokenRequest
	if err := c.Bind(&req); err != nil {
		return c.String(http.StatusBadRequest, "bad request")
	}
	refreshToken, err := c.Cookie("refresh_token")
	if err != nil {
		return c.String(http.StatusBadRequest, "bad request")
	}

	accessToken, err := h.authService.GetAccessToken(req.UserId, refreshToken.Value)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{
		"access_token": accessToken,
	})
}
