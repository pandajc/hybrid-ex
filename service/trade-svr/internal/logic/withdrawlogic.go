// withdrawlogic.go 常规提现 RPC：用户 EIP-712 Withdraw 授权签名 → 链下验签
// （恢复地址 == metadata wallet）→ 冻结 settled_available（pending 未上链不可提）→
// 同一事务落提现单（PENDING，chain-svr 提交器的任务队列）+ WITHDRAW_FREEZE 流水。
// 后续链上提交与事件实扣由 chain-svr 提交器 / BlockScanner + 本服务消费侧异步完成。
package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/contracts/vault"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/ethereum/go-ethereum/common"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

// WithdrawLogic 常规提现：验签 → 冻结 → 提现单/冻结流水落库（一事务）。
// 验签不走 sigverify 拦截器（Order/CancelOrder 域与 Withdraw 域不同，且需要
// token 地址映射做 canonical 入签值），在 logic 内完成
type WithdrawLogic struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tokenDAO dao.TokenDAO
}

func NewWithdrawLogic(ctx context.Context, svcCtx *svc.ServiceContext, tokenDAO dao.TokenDAO) *WithdrawLogic {
	return &WithdrawLogic{ctx: ctx, svcCtx: svcCtx, tokenDAO: tokenDAO}
}

// 业务失败哨兵（事务闭包内返回触发回滚，调用方映射为用户可感知的拒绝）
var (
	// errWithdrawDuplicate 提现单号已存在：重复请求，幂等返回现有单状态
	errWithdrawDuplicate = errors.New("withdraw id exists")
	// errWithdrawInsufficient settled_available 不足以覆盖提现额
	errWithdrawInsufficient = errors.New("withdraw insufficient settled balance")
)

// Withdraw 处理一笔常规提现申请
func (l *WithdrawLogic) Withdraw(in *trade_svr.WithdrawRequest) (*trade_svr.WithdrawResponse, error) {
	wallet, err := WalletFromContext(l.ctx)
	if err != nil {
		return nil, err
	}
	if err := validateWithdraw(in); err != nil {
		return nil, err
	}
	wallet = strings.ToLower(wallet)
	withdrawId, err := vault.ParseWithdrawID(in.WithdrawId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid withdraw_id: %v", err)
	}
	withdrawIdHex := vault.WithdrawIDHex(withdrawId)

	// token 符号 → (链上地址, 精度)：canonical 入签值与链上最小单位换算的依据
	decimals, tokenAddr, err := l.tokenInfo(in.Token)
	if err != nil {
		return nil, err
	}

	amount, err := decimal.NewFromString(in.Amount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid amount %q: %v", in.Amount, err)
	}
	if amount.Sign() <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "amount must be positive, got %s", in.Amount)
	}

	// 人读金额 → 链上最小单位（超精度 dust 截断，与充值入账口径一致），
	// 冻结额按最小单位反推的人读值（与签名覆盖值精确一致）
	minimal := amount.Shift(int32(decimals)).Truncate(0)
	if minimal.Sign() <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "amount rounds to zero at %d decimals", decimals)
	}
	freezeAmount := minimal.Shift(int32(-decimals))

	// 过期检查（链上也会强制；此处提前拒绝避免白冻结一轮）
	if in.ExpireAt != 0 && time.Now().Unix() >= in.ExpireAt {
		return nil, status.Errorf(codes.InvalidArgument, "signature expired at %d, now %d", in.ExpireAt, time.Now().Unix())
	}

	// 链下验签：恢复地址 == metadata wallet。签名覆盖 withdrawId/token/amount/expireAt，
	// 请求参数不可篡改；同一签名原样透传 chain-svr 提交 withdrawByAdmin 链上验签
	userAddr := common.HexToAddress(wallet)
	msg := vault.WithdrawMessage(userAddr, tokenAddr, minimal.BigInt(), withdrawId, in.ExpireAt)
	recovered, err := l.svcCtx.VaultSigner.Recover(msg, common.FromHex(in.Signature))
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "invalid signature: %v", err)
	}
	if recovered != userAddr {
		return nil, status.Errorf(codes.Unauthenticated, "signature signer %s mismatch wallet %s", recovered.Hex(), wallet)
	}

	// 一个 DB 事务：提现单占位 → 冻结流水占位 → Redis 冻结 → 提交/回滚。
	//   - 占位冲突：重复请求，返回 DUPLICATE + 现有单状态（幂等）
	//   - 余额不足：回滚占位（提现单/流水都不落库），返回余额不足拒绝
	//   - 瞬时错误：回滚占位，客户端重试（Redis 幂等键兜底「冻结已执行但提交失败」窗口）
	txErr := l.svcCtx.Db.WithContext(l.ctx).Transaction(func(tx *gorm.DB) error {
		inserted, err := dao.NewWithdrawDAO(tx).InsertClaim(l.ctx, &dao.Withdraw{
			WithdrawID: withdrawIdHex,
			Wallet:     wallet,
			Token:      in.Token,
			Amount:     freezeAmount,
			ExpireAt:   in.ExpireAt,
			Signature:  in.Signature,
			Status:     int16(consts.WithdrawStatusPending),
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		})
		if err != nil {
			return err
		}
		if !inserted {
			return errWithdrawDuplicate
		}
		// 冻结流水与提现单同事务：冻结时 available 减少必须留痕（对账/解冻回补的依据）
		flow := &dao.BalanceFlow{
			Wallet:      wallet,
			Token:       in.Token,
			Amount:      freezeAmount.Neg(),
			BizType:     string(consts.BalanceFlowTypeWithdrawFreeze),
			BizNo:       withdrawIdHex,
			TxHash:      "",
			BlockNumber: 0,
			CreatedAt:   time.Now(),
		}
		if _, err := dao.NewBalanceFlowDAO(tx).InsertClaim(l.ctx, flow); err != nil {
			return err
		}
		// Redis 冻结 settled_available → settled_frozen（幂等键 = withdrawId）
		balKey := fmt.Sprintf(consts.RedisKeyBalance, wallet, in.Token)
		freezeErr := lua.Freeze(l.ctx, l.svcCtx.Rdb, balKey, lua.FieldSettledAvailable, freezeAmount, withdrawIdHex, l.svcCtx.Config.Clear.IdemTTL)
		if freezeErr != nil {
			if errors.Is(freezeErr, lua.ErrInsufficientBalance) {
				return errWithdrawInsufficient
			}
			return fmt.Errorf("freeze for withdraw %s: %w", withdrawIdHex, freezeErr)
		}
		return nil
	})

	switch {
	case errors.Is(txErr, errWithdrawDuplicate):
		// 重复请求：返回现有单的当前状态（幂等，多次请求一致）
		row, ferr := dao.NewWithdrawDAO(l.svcCtx.Db).FindById(l.ctx, withdrawIdHex)
		if ferr != nil {
			return nil, status.Errorf(codes.Internal, "find withdraw %s: %v", withdrawIdHex, ferr)
		}
		logc.Infof(l.ctx, "withdraw duplicate request, wallet: %v, withdrawId: %v, status: %v",
			wallet, withdrawIdHex, consts.WithdrawStatus(row.Status).String())
		return &trade_svr.WithdrawResponse{WithdrawId: withdrawIdHex,
			Status: consts.WithdrawStatus(row.Status).String()}, nil
	case errors.Is(txErr, errWithdrawInsufficient):
		logc.Infof(l.ctx, "withdraw rejected insufficient balance, wallet: %v, token: %v, amount: %v, withdrawId: %v",
			wallet, in.Token, in.Amount, withdrawIdHex)
		return nil, status.Error(codes.FailedPrecondition, "insufficient balance")
	}
	if txErr != nil {
		return nil, status.Errorf(codes.Internal, "create withdraw: %v", txErr)
	}

	logc.Infof(l.ctx, "withdraw created, wallet: %v, token: %v, amount: %v, withdrawId: %v, expireAt: %v",
		wallet, in.Token, freezeAmount.String(), withdrawIdHex, in.ExpireAt)
	return &trade_svr.WithdrawResponse{WithdrawId: withdrawIdHex, Status: consts.WithdrawStatusPending.String()}, nil
}

// tokenInfo token 符号 → (精度, 链上地址)。未入库 symbol 是确定性拒绝
// （canonical 入签值与链上提交都依赖地址映射，无法兜底）
func (l *WithdrawLogic) tokenInfo(symbol string) (int, common.Address, error) {
	tokens, err := l.tokenDAO.FindAll(l.ctx)
	if err != nil {
		return 0, common.Address{}, status.Errorf(codes.Internal, "load tokens: %v", err)
	}
	for _, t := range tokens {
		if t.Symbol == symbol {
			return int(t.Decimals), common.HexToAddress(t.Address), nil
		}
	}
	return 0, common.Address{}, status.Errorf(codes.InvalidArgument, "token %q not onboarded", symbol)
}

// validateWithdraw 请求字段非空校验（金额合法性/单号解析/验签在主流程做）
func validateWithdraw(in *trade_svr.WithdrawRequest) error {
	if in.Token == "" {
		return status.Error(codes.InvalidArgument, "token is required")
	}
	if in.Amount == "" {
		return status.Error(codes.InvalidArgument, "amount is required")
	}
	if in.WithdrawId == "" {
		return status.Error(codes.InvalidArgument, "withdraw_id is required")
	}
	if in.Signature == "" {
		return status.Error(codes.InvalidArgument, "signature is required")
	}
	return nil
}
