package app

import (
	"context"
	"hybrid-ex/service/match-svr/internal/logic"
	"hybrid-ex/service/match-svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logc"
)

type App struct {
	svcCtx            *svc.ServiceContext
	matchConsumer     *logic.MatchConsumer
	snapshotProcessor *logic.SnapshotProcessor
}

func NewApp(ctx context.Context, svcCtx *svc.ServiceContext) *App {
	market := svcCtx.Config.Market
	snapshotProcessor := logic.NewSnapshotProcessor(svcCtx)
	orderBookSnapshot, err := snapshotProcessor.Restore(ctx, market)
	if err != nil {
		panic(err)
	}
	offsetsMap := make(map[string]map[int]string)
	var orderBook *logic.OrderBook
	if orderBookSnapshot == nil {
		logc.Infof(ctx, "no snapshot found, create new order book")
		orderBook = logic.NewOrderBook(market)
	} else {
		orderBook = orderBookSnapshot.ToOrderBook()
		offsetsMap = orderBookSnapshot.GetOffsetSnapshotMap()
	}
	matchConsumer := logic.NewMatchConsumer(ctx, svcCtx, snapshotProcessor, orderBook, offsetsMap)
	return &App{
		svcCtx:            svcCtx,
		matchConsumer:     matchConsumer,
		snapshotProcessor: snapshotProcessor,
	}
}

func (a *App) Run(ctx context.Context) error {

	a.matchConsumer.Start(ctx)
	a.snapshotProcessor.Start()
	return nil
}
