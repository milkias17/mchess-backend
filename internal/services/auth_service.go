package services

import (
	apperrs "better-mchess-backend/internal/apperrors"
	"better-mchess-backend/internal/models"
	"better-mchess-backend/internal/repositories"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type TokenVerificationStatus int

const (
	TokenValid TokenVerificationStatus = iota
	TokenNotFound
	TokenExpired
	TokenInvalid
	TokenRevoked
)

type AuthService interface {
	LoginUser(username string, password string) (string, string, error)
	AuthorizeUser(userId string, accessToken string) error
	GetAccessToken(userId string, refreshToken string) (string, bool, error)
	ClearRefreshToken(userId string, refreshToken string) error
}

type authService struct {
	repo        repositories.AuthRepository
	userService UserService
}

func NewAuthService(repo repositories.AuthRepository, userService UserService) *authService {
	return &authService{repo: repo, userService: userService}
}

func hashStringSHA256(s string) string {
	h := sha256.New()
	h.Write([]byte(s))
	hashBytes := h.Sum(nil)
	hashHex := hex.EncodeToString(hashBytes)
	return hashHex
}

func GetSecretKey() []byte {
	envJwtSecretKey := os.Getenv("JWT_SECRET_KEY")

	var secretKey []byte
	if envJwtSecretKey != "" {
		secretKey = []byte(envJwtSecretKey)
	} else {
		secretKey = []byte("secret")
	}

	return secretKey
}

func createToken(claims *jwtCustomClaims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, *claims)

	secretKey := GetSecretKey()
	tokenString, err := token.SignedString(secretKey)
	if err != nil {
		return "", err
	}
	return tokenString, nil
}

func decodeToken(tokenString string) (*jwt.Token, error) {
	return jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		_, ok := token.Method.(*jwt.SigningMethodHMAC)
		if !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return GetSecretKey(), nil
	})
}

func verifyToken(tokenString string) error {
	token, err := decodeToken(tokenString)

	if err != nil {
		return err
	}

	if !token.Valid {
		return fmt.Errorf("invalid token")
	}

	return nil
}

func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}

func VerifyPassword(password, hash string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if err != nil {
		return apperrs.ErrUnauthorized
	}
	return err
}

func generateSecureToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

func (s *authService) validateRefreshToken(
	userId string,
	refreshTokenString string,
) (string, TokenVerificationStatus, error) {
	identifier, secret, err := splitRefreshToken(refreshTokenString)
	if err != nil {
		return "", TokenInvalid, err
	}
	refreshToken, err := s.repo.GetRefreshToken(identifier, userId)
	if err != nil || refreshToken == nil {
		slog.Info(
			"Refresh token not found or error retrieving",
			"userId",
			userId,
			"error",
			err,
			"identifier",
			identifier,
		)
		return "", TokenNotFound, err
	}

	if refreshToken.Revoked {
		slog.Info("Refresh token revoked", "userId", userId)
		return "", TokenRevoked, nil
	}

	if refreshToken.ExpiresAt.Before(time.Now()) {
		slog.Info("Refresh token expired", "userId", userId, "expires_at", refreshToken.ExpiresAt)
		return "", TokenExpired, nil
	}

	if err := VerifyPassword(secret, refreshToken.Token); err != nil {
		slog.Info("Refresh token string verification failed", "userId", userId)
		return "", TokenInvalid, nil
	}

	slog.Info("Refresh token validated successfully", "userId", userId)
	return refreshToken.Token, TokenValid, nil
}

func (s *authService) getExistingRefreshToken(
	userId string,
) (string, TokenVerificationStatus, error) {
	refreshToken, err := s.repo.GetRefreshToken(userId)
	if err != nil || refreshToken == nil {
		return "", TokenNotFound, err
	}

	if refreshToken.Revoked {
		return "", TokenRevoked, nil
	}

	if refreshToken.ExpiresAt.After(time.Now()) {
		return "", TokenExpired, nil
	}

	return refreshToken.Token, TokenValid, nil
}

func validateAccessToken(tokenString string, userId string) (TokenVerificationStatus, error) {
	token, err := decodeToken(tokenString)
	if err != nil {
		return TokenInvalid, err
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return TokenInvalid, fmt.Errorf("invalid token")
	}

	sub, err := claims.GetSubject()
	if err != nil {
		return TokenInvalid, err
	}

	if sub != userId {
		return TokenInvalid, fmt.Errorf("invalid token")
	}

	expiresAt, err := claims.GetExpirationTime()
	if err != nil {
		return TokenInvalid, err
	}

	if expiresAt.After(time.Now()) {
		return TokenInvalid, fmt.Errorf("token expired")
	}

	return TokenValid, nil
}

func createRefreshToken(userId string) (string, string, string, error) {
	identifier := uuid.New().String()

	secret, err := generateSecureToken(32)
	if err != nil {
		return "", "", "", err
	}

	hashedSecret, err := HashPassword(secret)
	if err != nil {
		return "", "", "", err
	}

	fullPlainToken := identifier + "." + secret

	return fullPlainToken, identifier, hashedSecret, nil
}

func createDbRefreshToken(identifier, userId, token string) (*models.RefreshTokenEntity, error) {
	return &models.RefreshTokenEntity{
		ID:         identifier,
		UserID:     userId,
		Token:      token,
		ExpiresAt:  time.Now().AddDate(0, 1, 0),
		IssuedAt:   time.Now(),
		DeviceInfo: "",
		Revoked:    false,
	}, nil
}

func (s *authService) LoginUser(username string, password string) (string, string, error) {
	user, err := s.userService.GetUserByUsername(username)
	if err != nil {
		return "", "", err
	}

	err = VerifyPassword(password, user.Password)
	if err != nil {
		return "", "", err
	}

	clientToken, identifier, hashedRefreshToken, err := createRefreshToken(username)
	if err != nil {
		return "", "", err
	}

	accessToken, err := createAccessToken(user)
	if err != nil {
		return "", "", err
	}

	dbRefreshToken, err := createDbRefreshToken(identifier, user.ID, hashedRefreshToken)
	if err != nil {
		return "", "", err
	}
	s.repo.AddRefreshToken(dbRefreshToken)

	return accessToken, clientToken, nil
}

func (s *authService) AuthorizeUser(userId string, accessToken string) error {
	status, err := validateAccessToken(accessToken, userId)
	if err != nil {
		return err
	}

	if status != TokenValid {
		return apperrs.ErrUnauthorized
	}

	return nil
}

type jwtCustomClaims struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	jwt.RegisteredClaims
}

func splitRefreshToken(refreshToken string) (string, string, error) {
	parts := strings.Split(refreshToken, ".")
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid refresh token format")
	}

	return parts[0], parts[1], nil
}

func createAccessToken(user *models.UserEntity) (string, error) {
	accessTokenClaims := &jwtCustomClaims{
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Email:     user.LastName,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute * 15)),
		},
	}

	accessToken, err := createToken(accessTokenClaims)
	if err != nil {
		return "", err
	}

	return accessToken, nil
}

func (s *authService) ClearRefreshToken(userId string, refreshToken string) error {
	identifier, secret, err := splitRefreshToken(refreshToken)
	if err != nil {
		return apperrs.ErrBadRequestBody
	}

	token, err := s.repo.GetRefreshToken(identifier)

	if VerifyPassword(secret, token.Token) != nil {
		return apperrs.ErrUnauthorized
	}

	s.repo.ClearRefreshToken(token.ID)
	return nil
}

func (s *authService) GetAccessToken(userId string, refreshToken string) (string, bool, error) {
	refreshToken, status, err := s.validateRefreshToken(userId, refreshToken)
	if err != nil {
		return "", false, err
	}

	if status == TokenExpired {
		slog.Info("Clearing expired refresh token", "userId", userId, "refreshToken", refreshToken)
		s.ClearRefreshToken(userId, refreshToken)
		return "", true, apperrs.ErrUnauthorized
	}

	if status != TokenValid {
		slog.Info(
			"Invalid refresh token",
			"userId",
			userId,
			"refreshToken",
			refreshToken,
			"status",
			status,
		)
		return "", true, apperrs.ErrUnauthorized
	}

	user, err := s.userService.GetUser(userId)
	if err != nil {
		return "", false, err
	}

	accessToken, err := createAccessToken(user)
	if err != nil {
		return "", false, err
	}

	return accessToken, false, nil
}
