package main

import (
	"context"
	"log"

	"hybrid-ex/service/trade-svr/internal/di"
)

func main() {
	ctx := context.Background()
	application, err := di.InitializeApp(ctx)
	if err != nil {
		log.Fatalf("initialize trade-svr: %v", err)
	}
	if err := application.Run(ctx); err != nil {
		log.Fatalf("run trade-svr: %v", err)
	}
}
