package app

import (
	"context"
	"os"
	"os/signal"

	"price_parser/config"
	"price_parser/internal/fetch"
	"price_parser/internal/httpclient"
	"price_parser/pkg/logger"
)

func Run(cfg *config.Config, log logger.Interface) {
	client := httpclient.NewResty(cfg)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if err := fetch.Run(ctx, cfg, client, log); err != nil {
		log.Fatal("fetch: %s", err)
	}

	log.Info("ok, written: %s", cfg.Output.Path)
}
