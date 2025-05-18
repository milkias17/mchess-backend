package errors

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

var (
	ErrUserNotFound      = echo.NewHTTPError(http.StatusNotFound, "User not found")
	ErrUserAlreadyExists = echo.NewHTTPError(http.StatusConflict, "User already exists")
	ErrDatabaseError     = echo.NewHTTPError(http.StatusInternalServerError, "Database error")
	ErrUnauthorized      = echo.NewHTTPError(http.StatusUnauthorized, "Unauthorized")
	ErrBadRequestBody    = echo.NewHTTPError(http.StatusBadRequest, "Bad request body")
)
