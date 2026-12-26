package logic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/contracts/settle"
	"hybrid-ex/common/dao"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
)

// txWaitTimeout batchSettle 交易等待上链确认的超时（anvil 即时出块，真实网络适当放宽）
const txWaitTimeout = 60 * time.Second

// submitBatch 组装 SettlementBatch → eth_call 模拟 → operator EIP-712 签名
// → 提交 batchSettle 交易 → 等待上链确认后回写批次提交状态。链上事件流转
// （BatchSettleEvent → settle_done → trade_tab.settle_status=1）由 BlockScanner /
// trade-svr 消费侧处理。
//
// 模拟-剥离循环：模拟 revert 且错误为单笔余额不足（Vault.SettleInsufficientBalance，
// 带 tradeId/from）时，剥离该成交（置 settle_status=2 待人工）重组批次重新模拟；
// 其余 revert 为批次级问题（DuplicatedBatch/域配置/签名错误等）告警人工不重试；
// 瞬时 RPC 故障保留 PREPARED 下轮重试
func (s *SettlementScanner) submitBatch(ctx context.Context, batchId string, list []TradeSettlement) {
	var batch settle.SettleSettlementBatch
	for {
		var err error
		batch, err = s.buildBatch(batchId, list)
		if err != nil {
			logc.Errorf(ctx, "settlement build batch err: %v, batchId: %v", err, batchId)
			return
		}
		// 模拟前先签名：合约 batchSettle 第一步验 operator 签名，空签名会在模拟
		// 阶段直接 ECDSAInvalidSignatureLength(0) revert，永远走不到余额校验。
		// 每轮剥离重组后 buildBatch 重生成 Timestamp，必须重新签名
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
		revertData, simErr := s.simulateBatch(ctx, batch)
		if simErr != nil {
			// 瞬时故障（网络/超时等）：保留待提交，下轮扫描重试
			logc.Errorf(ctx, "settlement simulate err: %v, batchId: %v", simErr, batchId)
			return
		}
		if revertData == nil {
			break // 模拟通过，批次可上链
		}
		kind, id, from := parseSettleRevert(revertData)
		var cause error
		switch kind {
		case revertInsufficient:
			cause = fmt.Errorf("chain insufficient balance, from %s", from.Hex())
		case revertTradeSettled:
			// 已在前序批次结算：settle_done 事件归属未知（或事件丢失），
			// 置失败待人工核对后流转，避免扫描反复扫到
			cause = fmt.Errorf("already settled on chain")
		case revertBatchTradeDup, revertBatchDup:
			// 批次级问题（组批 bug / 重提竞态）：剥离无意义，告警人工
			logc.Errorf(ctx, "ALERT: settlement batch revert %v, batchId: %v, id: 0x%x",
				kind, batchId, id)
			_ = s.batchDAO.MarkFailed(ctx, batchId, "")
			return
		default:
			logc.Errorf(ctx, "ALERT: settlement batch revert with non-trade error, batchId: %v, revert: 0x%x",
				batchId, revertData)
			_ = s.batchDAO.MarkFailed(ctx, batchId, "")
			return
		}
		logc.Errorf(ctx, "settlement revert %v, strip trade, batchId: %v, tradeId: %v",
			kind, batchId, settle.Bytes32ToTradeID(id))
		bad, rest, found := stripTradesById(list, settle.Bytes32ToTradeID(id))
		if !found {
			// 防御：错误 tradeId 不在批次内（组批与模拟间数据错乱），按批次级处理
			logc.Errorf(ctx, "ALERT: settlement revert trade not in batch, batchId: %v, tradeId: %v",
				batchId, settle.Bytes32ToTradeID(id))
			_ = s.batchDAO.MarkFailed(ctx, batchId, "")
			return
		}
		if err := s.tradeDAO.MarkSettleFailed(ctx, bad.TradeID, cause); err != nil {
			logc.Errorf(ctx, "settlement mark trade settle failed err: %v, tradeId: %v", err, bad.TradeID)
			return
		}
		// 原批次标记失败（被剥离后新批次取代的语义，残余成交已转入新批次）
		if err := s.batchDAO.MarkFailed(ctx, batchId, ""); err != nil {
			logc.Errorf(ctx, "settlement mark stripped batch failed err: %v, batchId: %v", err, batchId)
			return
		}
		if len(rest) == 0 {
			return // 整批都是问题单，无残余
		}
		batchId = deriveBatchId(tradeIdListOf(rest))
		if _, err := s.batchDAO.Insert(ctx, &dao.SettleBatch{
			BatchID:  batchId,
			TradeIds: marshalTradeIds(tradeIdListOf(rest)),
			Count:    int32(len(rest)),
		}); err != nil {
			logc.Errorf(ctx, "settlement stripped batch insert err: %v, batchId: %v", err, batchId)
			return
		}
		list = rest
	}

	// 签名已在模拟循环内完成（模拟必须带有效签名才能走到余额校验）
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
		// 模拟通过后仍 revert 属竞态（并发结算等）：告警人工（重试只会持续
		// revert 浪费 gas；单笔问题已在模拟阶段剥离，此处不应再有）
		logc.Errorf(ctx, "ALERT: settlement tx reverted after passing simulation, batchId: %v, tx: %v",
			batchId, tx.Hash().String())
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

// settleABIValue Settle 合约 ABI（SettleABI 为 abigen 导出的 JSON 串，解析
// 一次复用；内嵌 ABI 损坏属构建期错误，panic 快速失败）
var settleABIValue = mustParseSettleABI()

func mustParseSettleABI() abi.ABI {
	parsed, err := abi.JSON(strings.NewReader(settle.SettleABI))
	if err != nil {
		panic(fmt.Errorf("parse settle abi: %w", err))
	}
	return parsed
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
			makerFeeDecimals = baseDecimals
			takerFeeDecimals = quoteDecimals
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

// revert 错误 selector（与 Vault.sol / Settle.sol 错误签名逐字同步；abigen 对
// error 不生成便捷类型，链下按 selector 手工解析静态槽位）。修改合约错误
// 签名时必须同步此处
var (
	settleInsufficientSelector   = settleErrSelector("SettleInsufficientBalance(bytes32,address)")
	duplicatedTradeSelector      = settleErrSelector("DuplicatedTradeError(bytes32)")
	duplicatedBatchTradeSelector = settleErrSelector("DuplicatedBatchTradeError(bytes32)")
	duplicatedBatchSelector      = settleErrSelector("DuplicatedBatchError(bytes32)")
)

func settleErrSelector(sig string) []byte {
	return crypto.Keccak256([]byte(sig))[:4]
}

// settleRevertKind eth_call revert data 的错误分类（链下针对性处理的依据）
type settleRevertKind int

const (
	// revertOther 批次级未知错误（域配置/operator 签名等）：告警人工，不重试
	revertOther settleRevertKind = iota
	// revertInsufficient 单笔划转余额不足：剥离该笔重组批（其余照常结算）
	revertInsufficient
	// revertTradeSettled 单笔已在前序批次链上结算：剥离该笔（置失败待人工核对
	// settle_done 事件归属）
	revertTradeSettled
	// revertBatchTradeDup 批内重复 tradeId（组批 bug）：批次级告警
	revertBatchTradeDup
	// revertBatchDup 批次重复（多为 MarkSubmitted 写库失败后的重提竞态）：
	// 批次级告警，成交由 settle_done 事件消费侧兜底
	revertBatchDup
)

func (k settleRevertKind) String() string {
	switch k {
	case revertInsufficient:
		return "insufficient_balance"
	case revertTradeSettled:
		return "trade_settled"
	case revertBatchTradeDup:
		return "batch_trade_duplicated"
	case revertBatchDup:
		return "batch_duplicated"
	}
	return "other"
}

// simulateBatch eth_call 模拟 batchSettle（从 txOpts.From 发起，与真实交易同
// 身份同状态，不发交易不花 gas）：revertData 为 nil 表示可执行；非 nil 是链上
// revert 原始数据（4 字节 selector + ABI 参数，用 parseSettleInsufficient 解析
// 单笔余额不足）；simErr 为 RPC 等瞬时故障（此时 revertData 恒 nil）
func (s *SettlementScanner) simulateBatch(ctx context.Context, batch settle.SettleSettlementBatch) ([]byte, error) {
	data, err := settleABIValue.Pack("batchSettle", batch)
	if err != nil {
		return nil, fmt.Errorf("pack batchSettle: %w", err)
	}
	msg := ethereum.CallMsg{
		From: s.txOpts.From,
		To:   &s.settleAddr,
		Data: data,
	}
	if _, err := s.client.CallContract(ctx, msg, nil); err != nil {
		if rd := revertDataOf(err); rd != nil {
			return rd, nil
		}
		return nil, err
	}
	return nil, nil
}

// revertDataOf 从 eth_call 错误提取 revert data：geth/anvil 的 revert 以
// rpc.DataError 返回（message 含 execution reverted，ErrorData 为 0x 开头
// hex）；非 revert（网络/超时等）返回 nil
func revertDataOf(err error) []byte {
	if err == nil {
		return nil
	}
	var de rpc.DataError
	if !errors.As(err, &de) {
		return nil
	}
	raw, ok := de.ErrorData().(string)
	if !ok {
		return nil
	}
	data, err := hexutil.Decode(raw)
	if err != nil {
		return nil
	}
	return data
}

// parseSettleRevert 按 4 字节 selector 解析 revert data 并解出参数：首参数
// bytes32（tradeId 或 batchId）与第二参数 address（仅余额不足错误有）。
// 静态槽布局：4 + 32(+32)，手工解码；未识别 selector 返回 revertOther
func parseSettleRevert(data []byte) (kind settleRevertKind, id [32]byte, from common.Address) {
	switch {
	case len(data) == 4+64 && bytes.Equal(data[:4], settleInsufficientSelector):
		copy(id[:], data[4:36])
		return revertInsufficient, id, common.BytesToAddress(data[48:68])
	case len(data) == 4+32 && bytes.Equal(data[:4], duplicatedTradeSelector):
		copy(id[:], data[4:36])
		return revertTradeSettled, id, common.Address{}
	case len(data) == 4+32 && bytes.Equal(data[:4], duplicatedBatchTradeSelector):
		copy(id[:], data[4:36])
		return revertBatchTradeDup, id, common.Address{}
	case len(data) == 4+32 && bytes.Equal(data[:4], duplicatedBatchSelector):
		copy(id[:], data[4:36])
		return revertBatchDup, id, common.Address{}
	}
	return revertOther, [32]byte{}, common.Address{}
}

// stripTradesById 从批次剥离指定成交（模拟 revert 定位的余额不足单笔）：
// 返回剥离的成交与剩余列表（保持原顺序）；tradeId 不在列表时 found=false
func stripTradesById(list []TradeSettlement, tradeId int64) (removed TradeSettlement, rest []TradeSettlement, found bool) {
	for i, t := range list {
		if t.TradeID == tradeId {
			rest = make([]TradeSettlement, 0, len(list)-1)
			rest = append(rest, list[:i]...)
			rest = append(rest, list[i+1:]...)
			return t, rest, true
		}
	}
	return TradeSettlement{}, list, false
}
