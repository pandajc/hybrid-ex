package logic

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/contracts/settle"
	"hybrid-ex/common/dao"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
)

// txWaitTimeout batchSettle 交易等待上链确认的超时（anvil 即时出块，真实网络适当放宽）
const txWaitTimeout = 60 * time.Second

// submitBatch 组装 SettlementBatch → operator EIP-712 签名 → 提交 batchSettle 交易
// → 等待上链确认后回写批次提交状态。链上事件流转（BatchSettleEvent → settle_done
// → trade_tab.settle_status=1）由 BlockScanner / trade-svr 消费侧处理
func (s *SettlementScanner) submitBatch(ctx context.Context, batchId string, list []TradeSettlement) {
	batch, err := s.buildBatch(batchId, list)
	if err != nil {
		logc.Errorf(ctx, "settlement build batch err: %v, batchId: %v", err, batchId)
		return
	}
	msg, err := settle.BatchMessage(batch.BatchId, batch.Trades, batch.Timestamp)
	if err != nil {
		logc.Errorf(ctx, "settlement batch message err: %v, batchId: %v", err, batchId)
		return
	}
	sig, err := s.signer.Sign(msg)
	if err != nil {
		logc.Errorf(ctx, "settlement sign batch err: %v, batchId: %v", err, batchId)
		return
	}
	batch.OperatorSig = sig
	opts := *s.txOpts
	opts.Context = ctx
	tx, err := s.transactor.BatchSettle(&opts, batch)
	if err != nil {
		logc.Errorf(ctx, "settlement send tx err: %v, batchId: %v", err, batchId)
		return
	}
	logc.Infof(ctx, "settlement tx sent, batchId: %v, count: %v, tx: %v",
		batchId, len(list), tx.Hash().String())
	// 等待上链确认后回写状态；超时/出错保持待提交，下轮重试（合约 batchId/
	// tradeId 双重幂等兜底；交易已在池中时重发会被 nonce 保护跳过）
	waitCtx, cancel := context.WithTimeout(ctx, txWaitTimeout)
	defer cancel()
	receipt, err := bind.WaitMined(waitCtx, s.client, tx)
	if err != nil {
		logc.Errorf(ctx, "settlement wait mined err: %v, batchId: %v, tx: %v", err, batchId, tx.Hash().String())
		return
	}
	if receipt.Status == 0 {
		// revert 终态：置失败告警人工（重试只会持续 revert 浪费 gas）。常见原因：
		// 链上重复结算（DuplicatedBatch/DuplicatedTrade）、域配置与合约不一致
		logc.Errorf(ctx, "settlement tx reverted, batchId: %v, tx: %v", batchId, tx.Hash().String())
		if err := s.batchDAO.MarkFailed(ctx, batchId, tx.Hash().String()); err != nil {
			logc.Errorf(ctx, "settlement mark failed err: %v, batchId: %v", err, batchId)
		}
		return
	}
	if err := s.batchDAO.MarkSubmitted(ctx, batchId, tx.Hash().String()); err != nil {
		logc.Errorf(ctx, "settlement mark submitted err: %v, batchId: %v", err, batchId)
		return
	}
	logc.Infof(ctx, "settlement batch submitted, batchId: %v, count: %v, block: %v, tx: %v",
		batchId, len(list), receipt.BlockNumber.Int64(), tx.Hash().String())
}

// buildBatch 成交列表 → 链上 SettlementBatch：钱包/token 符号转地址，
// 人读金额按 token 精度换算链上最小单位（见 chainAmount）
func (s *SettlementScanner) buildBatch(batchId string, list []TradeSettlement) (settle.SettleSettlementBatch, error) {
	trades := make([]settle.SettleTrade, 0, len(list))
	for _, t := range list {
		baseAddr, baseDecimals, err := s.tokenContract(t.Base)
		if err != nil {
			return settle.SettleSettlementBatch{}, fmt.Errorf("trade %d base token: %w", t.TradeID, err)
		}
		quoteAddr, quoteDecimals, err := s.tokenContract(t.Quote)
		if err != nil {
			return settle.SettleSettlementBatch{}, fmt.Errorf("trade %d quote token: %w", t.TradeID, err)
		}
		baseAmount, err := chainAmount(t.Amount, baseDecimals)
		if err != nil {
			return settle.SettleSettlementBatch{}, fmt.Errorf("trade %d base amount: %w", t.TradeID, err)
		}
		quoteAmount, err := chainAmount(t.QuoteAmount, quoteDecimals)
		if err != nil {
			return settle.SettleSettlementBatch{}, fmt.Errorf("trade %d quote amount: %w", t.TradeID, err)
		}
		// 费用与链下清算同口径：各边从收到的 token 中扣（合约按 isBuy 推导费用 token），
		// 金额取清算时固化的 maker_fee/taker_fee；换算精度按各边收到 token
		isBuy := consts.OrderSide(t.MakerSide) == consts.OrderSideBid
		makerFeeDecimals, takerFeeDecimals := quoteDecimals, baseDecimals
		if isBuy {
			makerFeeDecimals = baseDecimals  // maker 买收 base
			takerFeeDecimals = quoteDecimals // taker 卖收 quote
		}
		makerFee, err := chainAmount(t.MakerFee, makerFeeDecimals)
		if err != nil {
			return settle.SettleSettlementBatch{}, fmt.Errorf("trade %d maker fee: %w", t.TradeID, err)
		}
		takerFee, err := chainAmount(t.TakerFee, takerFeeDecimals)
		if err != nil {
			return settle.SettleSettlementBatch{}, fmt.Errorf("trade %d taker fee: %w", t.TradeID, err)
		}
		trades = append(trades, settle.SettleTrade{
			TradeId:     settle.TradeIDToBytes32(t.TradeID),
			Maker:       common.HexToAddress(t.MakerWallet),
			Taker:       common.HexToAddress(t.TakerWallet),
			BaseToken:   baseAddr,
			QuoteToken:  quoteAddr,
			BaseAmount:  baseAmount,
			QuoteAmount: quoteAmount,
			MakerFee:    makerFee,
			TakerFee:    takerFee,
		})
	}
	return settle.SettleSettlementBatch{
		BatchId:   common.HexToHash(batchId),
		Trades:    trades,
		Timestamp: big.NewInt(time.Now().Unix()),
	}, nil
}

// loadTokenContracts token 符号 → (链上地址, 精度) 映射：NATIVE = 零地址，
// 其余来自 token_tab（addToken 事件入库）；运行中新增 token 需重启生效
func loadTokenContracts(ctx context.Context, tokenDAO dao.TokenDAO) (map[string]common.Address, map[string]int, error) {
	addrBySym := map[string]common.Address{ethTokenSymbol: {}}
	decBySym := map[string]int{ethTokenSymbol: ethNativeDecimals}
	tokens, err := tokenDAO.FindAll(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("load tokens: %w", err)
	}
	for _, t := range tokens {
		addrBySym[t.Symbol] = common.HexToAddress(t.Address)
		decBySym[t.Symbol] = int(t.Decimals)
	}
	return addrBySym, decBySym, nil
}

// tokenContract token 符号 → (链上合约地址, 精度)；未入库 symbol 报错（组批失败
// 不上链，人工排查 token 数据）
func (s *SettlementScanner) tokenContract(symbol string) (common.Address, int, error) {
	addr, ok := s.tokenAddrBySym[symbol]
	if !ok {
		return common.Address{}, 0, fmt.Errorf("token %q not onboarded", symbol)
	}
	return addr, s.tokenDecimalsBySym[symbol], nil
}

// chainAmount 人读金额 → 链上最小单位（10^decimals），dust 截断：入金侧已按
// 8 位小数截断，截断损耗在入金时已吸收；负数金额直接报错（理论不该出现）
func chainAmount(amount decimal.Decimal, decimals int) (*big.Int, error) {
	if amount.IsNegative() {
		return nil, fmt.Errorf("negative amount %s", amount.String())
	}
	return amount.Shift(int32(decimals)).Truncate(0).BigInt(), nil
}
