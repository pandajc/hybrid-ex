package main

import (
	"context"
	"log"

	"hybrid-ex/service/chain-svr/internal/di"
)

func main() {
	ctx := context.Background()
	application, err := di.InitializeApp(ctx)
	if err != nil {
		log.Fatalf("initialize chain-svr: %v", err)
	}
	if err := application.Run(ctx); err != nil {
		log.Fatalf("run chain-svr: %v", err)
	}
}
