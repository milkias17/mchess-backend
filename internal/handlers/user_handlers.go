package handlers

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"better-mchess-backend/internal/services"
	"net/http"

	"github.com/labstack/echo/v4"
)

type UserHandler struct {
	userService services.UserService
}

func NewUserHandler(userService services.UserService) *UserHandler {
	return &UserHandler{
		userService: userService,
	}
}

func (h *UserHandler) RegisterSignUpRoute(e *echo.Group) {
	e.POST("", h.CreateUser)
}

func (h *UserHandler) RegisterRoutes(e *echo.Group) {
	e.GET("/:id", h.GetUserByID)
	e.PUT("/:id", h.UpdateUser)
	e.DELETE("/:id", h.DeleteUser)
}

func (h *UserHandler) GetUserByID(c echo.Context) error {
	id := c.Param("id")

	if id == "" {
		return c.String(http.StatusBadRequest, "Missing user ID")
	}

	user, err := h.userService.GetUser(id)
	if err != nil {
		return err
	}

	if user == nil {
		return apperrs.ErrUserNotFound
	}

	return c.JSON(http.StatusOK, user)
}

func (h *UserHandler) CreateUser(c echo.Context) error {
	user := new(models.UserEntity)
	if err := c.Bind(user); err != nil {
		return err
	}
	user, err := h.userService.CreateUser(user)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, user)
}

func (h *UserHandler) UpdateUser(c echo.Context) error {
	id := c.Param("id")
	if id == "" {
		return c.String(http.StatusBadRequest, "Missing user ID")
	}

	user := new(models.UserEntity)
	if err := c.Bind(user); err != nil {
		return err
	}
	user.ID = id

	err := h.userService.UpdateUser(user)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, user)
}

func (h *UserHandler) DeleteUser(c echo.Context) error {
	id := c.Param("id")

	if id == "" {
		return c.String(http.StatusBadRequest, "Missing user ID")
	}

	err := h.userService.DeleteUser(id)
	if err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}

// --- Example main function setup ---

/*
func main() {
	e := echo.New()

	// 1. Setup GORM DB connection (as shown in previous examples)
	// db, err := gorm.Open(...)
	// if err != nil { panic(...) }

	// 2. Create Repository instance
	// userRepo := repository.NewUserRepository(db)

	// 3. Create Service instance, injecting the repository
	// userService := services.NewUserService(userRepo)

	// 4. Create Handler instance, injecting the service
	// userHandler := NewUserHandler(userService)

	// 5. Create an Echo group for /users routes
	// userGroup := e.Group("/users")

	// 6. Register user routes using the handler method
	// userHandler.RegisterRoutes(userGroup)

	// Start the server
	// e.Logger.Fatal(e.Start(":1323"))
}
*/
