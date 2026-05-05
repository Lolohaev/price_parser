package main

import (
	"price_parser/config"
	"price_parser/internal/app"
	"price_parser/pkg/logger"
)

func main() {
	bootLog := logger.New("info")
	cfg, err := config.NewConfig()
	if err != nil {
		bootLog.Fatal("Config error: %s", err)
	}

	app.Run(cfg, logger.New(cfg.LogLevel))
}
