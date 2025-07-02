package handlers

import (
	"better-mchess-backend/internal/services"
	"log"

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
	e.POST("/logout", h.LogoutUser)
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
		SameSite: http.SameSiteLaxMode,
		Secure:   true,
	}

	c.SetCookie(&cookie)

	return c.JSON(http.StatusOK, map[string]string{
		"access_token": aToken,
	})
}

type logoutUserRequest struct {
	UserId string `json:"user_id"`
}

func (h *AuthHandler) LogoutUser(c echo.Context) error {
	var req logoutUserRequest
	if err := c.Bind(&req); err != nil {
		return c.String(http.StatusBadRequest, "bad request")
	}

	refreshToken, err := c.Cookie("refresh_token")
	if err != nil {
		return c.NoContent(http.StatusNoContent)
	}

	err = h.authService.ClearRefreshToken(req.UserId, refreshToken.Value)
	if err != nil {
		return err
	}

	c.SetCookie(&http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Expires:  time.Now().AddDate(0, 1, 0),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteNoneMode,
		Secure:   true,
	})

	return c.NoContent(http.StatusNoContent)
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
		log.Printf("error getting refresh token", err)
		return c.String(http.StatusBadRequest, "bad request")
	}

	accessToken, clearToken, err := h.authService.GetAccessToken(req.UserId, refreshToken.Value)

	if clearToken {
		cookie := http.Cookie{
			Name:     "refresh_token",
			Value:    "",
			Expires:  time.Now().AddDate(0, 1, 0),
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   true,
		}
		c.SetCookie(&cookie)
	}
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{
		"access_token": accessToken,
	})
}
