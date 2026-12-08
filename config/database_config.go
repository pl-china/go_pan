package config

import (
	"context"
	"log/slog"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func InitDb() *gorm.DB {
	dsn, flag := os.LookupEnv("DB_DSN")
	if !flag {
		panic("can not find database dsn")
	}
	// dsn := "host=127.0.0.1 user=postgres password=postgres dbname=gopan port=5433 sslmode=disable TimeZone=Asia/Shanghai"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		slog.Error("can not connect to database", "", err)
		panic("can not connect to database")
	}
	//set pool
	sqlDB, err := db.DB()
	sqlDB.SetMaxIdleConns(10)

	sqlDB.SetMaxOpenConns(100)

	sqlDB.SetConnMaxLifetime(time.Hour)
	ctx, cancle := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancle()
	if err := sqlDB.PingContext(ctx); err != nil {
		slog.Error("can not Ping database", "", err)
		panic("can not connect to database")
	} else {
		slog.Info("database connected")
	}
	return db
}
