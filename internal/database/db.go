package database

import (
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func NewDB() *gorm.DB {
	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Africa/Addis_Ababa",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		os.Getenv("DB_PORT"),
	)
	newLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags), // io writer
		logger.Config{
			SlowThreshold:             time.Second, // Slow SQL threshold
			LogLevel:                  logger.Info, // Log level
			IgnoreRecordNotFoundError: true,        // Ignore ErrRecordNotFound error for logger
			ParameterizedQueries:      true,        // Don't include params in the SQL log
			Colorful:                  true,        // Disable color
		},
	)
	db, err := gorm.Open(
		postgres.Open(dsn),
		&gorm.Config{
			Logger:         newLogger,
			TranslateError: true,
		},
	)
	if err != nil {
		log.Fatalf("Couldn't open db: %v", err)
	}

	sqlDb, err := db.DB()
	if err != nil {
		log.Fatalf("Couldn't open db: %v", err)
	}
	sqlDb.SetMaxOpenConns(10)
	sqlDb.SetMaxIdleConns(100)

	err = db.AutoMigrate(&User{}, &RefreshToken{}, &Game{})
	if err != nil {
		log.Fatal(err)
	}

	log.Println("DB connected")
	return db
}
