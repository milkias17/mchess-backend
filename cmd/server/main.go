package main

import (
	"better-mchess-backend/internal/database"
	"better-mchess-backend/internal/handlers"
	"better-mchess-backend/internal/repositories"
	"better-mchess-backend/internal/services"
	"better-mchess-backend/internal/services/gameservice"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func getUser(c echo.Context) error {
	id := c.Param("id")
	return c.String(http.StatusOK, id)
}

func show(c echo.Context) error {
	team := c.QueryParam("team")
	member := c.QueryParam("member")
	return c.String(http.StatusOK, "team:"+team+", member:"+member)
}

func save(c echo.Context) error {
	fmt.Println("IP", c.RealIP())
	name := c.FormValue("name")
	email := c.FormValue("email")
	return c.String(http.StatusOK, "name:"+name+", email:"+email)
}

func imgSave(c echo.Context) error {
	// Get name
	name := c.FormValue("name")
	// Get avatar
	avatar, err := c.FormFile("avatar")
	if err != nil {
		return err
	}

	// Source
	src, err := avatar.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	// Destination
	dst, err := os.Create(avatar.Filename)
	if err != nil {
		return err
	}
	defer dst.Close()

	// Copy
	if _, err = io.Copy(dst, src); err != nil {
		return err
	}

	return c.HTML(http.StatusOK, "<b>Thank you! "+name+"</b>")
}

func main() {
	e := echo.New()
	e.Debug = true

	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:     []string{"http://localhost:3000"},
		AllowCredentials: true,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
	}))
	e.Use(middleware.LoggerWithConfig(middleware.LoggerConfig{
		Format: "uri: ${uri} method: ${method} status: ${status} latency: ${latency}ms header:${header:Authorization}\n",
	}))
	e.Use(middleware.Recover())

	db := database.NewDB()

	userRepo := repositories.NewUserRepository(db)
	userService := services.NewUserService(userRepo)

	authRepo := repositories.NewAuthRepository(db)
	authService := services.NewAuthService(authRepo, userService)
	authHandler := handlers.NewAuthHandler(authService)

	gameGroup := e.Group("/game")
	gameRepo := repositories.NewGameRepository(db)
	gameService := gameservice.NewGameService(gameRepo)
	gameHandler := handlers.NewGameHandler(gameService)
	gameHandler.RegisterRoutes(
		gameGroup,
		authHandler.GetHTTPJWTConfig(),
		authHandler.GetWebSocketJWTConfig(),
	)

	userGroup := e.Group("/user")
	userHandler := handlers.NewUserHandler(userService, gameService)
	userHandler.RegisterSignUpRoute(userGroup)
	authHandler.RegisterMiddlewares(userGroup)

	userHandler.RegisterRoutes(userGroup)

	authGroup := e.Group("/auth")
	authHandler.RegisterRoutes(authGroup)

	e.Logger.Fatal(e.Start(":1323"))
}
