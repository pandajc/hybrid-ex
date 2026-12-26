// tokens.go token 元数据读取共享助手：token_tab 全量 + NATIVE 内置（零地址）。
// ListTokens 与 GetBalances 共用，保证前端展示的 token 清单与余额查询口径一致
package logic

import (
	"context"

	"hybrid-ex/common/dao"
)

// nativeTokenSymbol 原生链币符号，与 chain-svr block_scanner ethTokenSymbol 同口径
// （原生币充值/提现按该符号记余额，不入 token_tab）
const nativeTokenSymbol = "NATIVE"

// nativeTokenAddress 原生 token 链上地址占位（零地址），与 chain-svr 同口径
const nativeTokenAddress = "0x0000000000000000000000000000000000000000"

// allTokens token 全量列表：NATIVE 内置（零地址，精度 18）排在最前，
// 其后为 token_tab 按 token_id 升序（erc20 经 Vault addToken 上线）
func allTokens(ctx context.Context, tokenDAO dao.TokenDAO) ([]*dao.Token, error) {
	tokens, err := tokenDAO.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	native := &dao.Token{
		Symbol:   nativeTokenSymbol,
		Name:     "Native",
		Address:  nativeTokenAddress,
		Decimals: 18,
	}
	return append([]*dao.Token{native}, tokens...), nil
}
