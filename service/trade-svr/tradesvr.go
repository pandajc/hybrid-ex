package main

import (
	"context"
	"log"

	"hybrid-ex/service/trade-svr/internal/di"
)

func main() {
	application, err := di.InitializeApp()
	if err != nil {
		log.Fatalf("initialize trade-svr: %v", err)
	}
	ctx := context.Background()
	if err := application.Run(ctx); err != nil {
		log.Fatalf("run trade-svr: %v", err)
	}
}
