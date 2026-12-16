package app

import (
	"context"
	"hybrid-ex/service/match-svr/internal/logic"
	"hybrid-ex/service/match-svr/internal/svc"
	"maps"
)

type App struct {
	svcCtx            *svc.ServiceContext
	matchConsumer     *logic.MatchConsumer
	snapshotProcessor *logic.SnapshotProcessor
	matchEnginePool   *logic.MatchEnginePool
}

func NewApp(ctx context.Context, svcCtx *svc.ServiceContext) *App {
	snapshotProcessor := logic.NewSnapshotProcessor(svcCtx)
	matchEnginePool, err := logic.NewMatchEnginePool(ctx, svcCtx, snapshotProcessor)
	if err != nil {
		panic(err)
	}
	markets := svcCtx.Config.Markets
	offsetsMap := make(map[string]map[int]string)
	for _, marketConf := range markets {
		orderBookSnapshot, err := snapshotProcessor.Restore(ctx, marketConf.Market)
		if err != nil {
			panic(err)
		}
		if orderBookSnapshot != nil {
			// 融合 offsetsMap：同一 topic 的不同 partition 需要合并
			marketOffsets := orderBookSnapshot.GetOffsetSnapshotMap()
			for topic, partitions := range marketOffsets {
				if offsetsMap[topic] == nil {
					offsetsMap[topic] = make(map[int]string)
				}
				// 合并内层的 partition map
				maps.Copy(offsetsMap[topic], partitions)
			}
		}

	}

	matchConsumer := logic.NewMatchConsumer(ctx, svcCtx, snapshotProcessor, matchEnginePool, offsetsMap)
	return &App{
		svcCtx:            svcCtx,
		matchConsumer:     matchConsumer,
		snapshotProcessor: snapshotProcessor,
		matchEnginePool:   matchEnginePool,
	}
}

func (a *App) Run(ctx context.Context) error {

	a.matchConsumer.Start(ctx)
	// Start 内部 for range ticker.C 会阻塞当前协程，必须放后台，
	// 否则 main 卡死在这里，gRPC 起不来
	go a.snapshotProcessor.Start()
	return nil
}
