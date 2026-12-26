package logic

import (
	"context"
	"strings"

	"hybrid-ex/common/dao"
	"hybrid-ex/common/tradesig"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListTokensLogic struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tokenDAO dao.TokenDAO
	logx.Logger
}

func NewListTokensLogic(ctx context.Context, svcCtx *svc.ServiceContext,
	tokenDAO dao.TokenDAO) *ListTokensLogic {
	return &ListTokensLogic{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tokenDAO: tokenDAO,
		Logger:   logx.WithContext(ctx),
	}
}

// ListTokens 已注册 token 元数据（token_tab + NATIVE 内置）与下单 EIP-712
// 签名域参数：前端 dashboard 展示 token 名称/地址/精度，并按同一域签名，
// 域参数不在前端硬编码（随 Vault 部署更新，trade-svr Sig 配置为唯一事实源）
func (l *ListTokensLogic) ListTokens(in *trade_svr.ListTokensReq) (*trade_svr.ListTokensResp, error) {
	tokens, err := allTokens(l.ctx, l.tokenDAO)
	if err != nil {
		return nil, err
	}
	list := make([]*trade_svr.TokenInfo, 0, len(tokens))
	for _, t := range tokens {
		list = append(list, &trade_svr.TokenInfo{
			Symbol:   t.Symbol,
			Name:     t.Name,
			Address:  strings.ToLower(t.Address),
			Decimals: int32(t.Decimals),
		})
	}
	cfg := l.svcCtx.Config.Sig
	name := cfg.DomainName
	if name == "" {
		name = tradesig.DomainName
	}
	version := cfg.DomainVersion
	if version == "" {
		version = tradesig.DomainVersion
	}
	return &trade_svr.ListTokensResp{
		Tokens:        list,
		ChainId:       cfg.ChainID,
		VaultAddr:     cfg.VaultAddr,
		DomainName:    name,
		DomainVersion: version,
	}, nil
}
