//go:build integration

// 常规提现全链路集成测试（2026-12-25 新开发，此前无集成覆盖）：
// 链上充值入账 → Withdraw RPC（链下 EIP-712 验签 + 冻结 settled_available→frozen，
// 幂等键 withdrawId）→ withdraw_tab PENDING → WithdrawSubmitter：withdrawByAdmin
// 交易（透传用户签名，链上验签 + withdrawId 防重）→ WaitMined SUBMITTED →
// BlockScanner WithdrawByAdminEvent → withdraw_done（key=wallet）→
// WithdrawDoneConsumer 一事务实扣 settled_frozen → DONE 终态。
//
// 失败路径（TestWithdrawRevertUnfreeze）：链下余额 > 链上托管 → 链上 revert →
// FAILED + withdraw_failed → WithdrawFailedConsumer 自动解冻（frozen → available）。
//
// 运行：go test -tags integration ./tests/integration/ -v -run TestWithdraw -count=1
package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"testing"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/contracts/erc20"
	"hybrid-ex/common/contracts/vault"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/service/trade-svr/tradesvrclient"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"google.golang.org/grpc/metadata"
)

// e2eWithdrawID 提现单号：名字确定性派生 32 字节（规范形态经 vault.WithdrawIDHex）
func e2eWithdrawID(name string) [32]byte {
	return sha256.Sum256([]byte(name))
}

// e2eOnChainTokenBalance 读钱包链上 ERC20 余额（人读 decimal）
func e2eOnChainTokenBalance(t *testing.T, cli *ethclient.Client,
	token common.Address, wallet string) *big.Int {
	t.Helper()
	caller, err := erc20.NewIERC20MetadataCaller(token, cli)
	if err != nil {
		t.Fatalf("new erc20 caller: %v", err)
	}
	bal, err := caller.BalanceOf(nil, common.HexToAddress(wallet))
	if err != nil {
		t.Fatalf("balanceOf %s: %v", wallet, err)
	}
	return bal
}

func TestWithdrawEndToEnd(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	if err := lua.LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load lua functions: %v", err)
	}
	cli := newTradeClient(t)

	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	withdrawDAO := dao.NewWithdrawDAO(db)

	ethCli := e2eDial(t)
	deployer := e2eDeployer(t)

	runID := fmt.Sprintf("%d", time.Now().UnixNano())
	carolKey, carol := mustTestWallet("WD_OK_" + runID)

	// ===== 1. 链上充值 50 TOKENB，等扫描链路入账 Redis =====
	e2eFundOnChain(t, ctx, ethCli, deployer, carolKey, e2eTokenB, mustDecimal("50").Shift(18).BigInt())
	waitFor(t, 60*time.Second, "carol deposit credited (TOKENB=50)", func() (bool, error) {
		m := balanceOf(ctx, rdb, carol, "TOKENB")
		return hgetDecimal(m, "settled_available").Equal(mustDecimal("50")), nil
	})

	// ===== 2. Withdraw RPC：EIP-712 签名（canonical 地址 + 最小单位金额）=====
	wdId := e2eWithdrawID("TEST_WITHDRAW_OK_" + runID)
	wdIdHex := vault.WithdrawIDHex(wdId)
	amountWei := mustDecimal("20").Shift(18).BigInt() // 20 TOKENB → 最小单位
	signer := vault.NewWithdrawSigner(carolKey, e2eChainID, e2eVault)
	sig, err := signer.Sign(vault.WithdrawMessage(common.HexToAddress(carol), e2eTokenB, amountWei, wdId, 0))
	if err != nil {
		t.Fatalf("sign withdraw: %v", err)
	}
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", carol))
	resp, err := cli.Withdraw(rpcCtx, &tradesvrclient.WithdrawRequest{
		Token:      "TOKENB",
		Amount:     "20",
		WithdrawId: wdIdHex,
		ExpireAt:   0,
		Signature:  hex.EncodeToString(sig),
	})
	if err != nil {
		t.Fatalf("withdraw rpc: %v", err)
	}
	if resp.Status != "PENDING" {
		t.Fatalf("withdraw resp status = %s, want PENDING", resp.Status)
	}

	// ===== 3. 状态机推进：PENDING → SUBMITTING → SUBMITTED → DONE（事件消费终态）=====
	waitFor(t, 90*time.Second, "withdraw DONE", func() (bool, error) {
		row, err := withdrawDAO.FindById(ctx, wdIdHex)
		if err != nil {
			return false, nil
		}
		return consts.WithdrawStatus(row.Status) == consts.WithdrawStatusDone, nil
	})
	row, err := withdrawDAO.FindById(ctx, wdIdHex)
	if err != nil {
		t.Fatalf("find withdraw: %v", err)
	}
	if row.TxHash == "" {
		t.Fatalf("withdraw tx hash empty")
	}

	// ===== 4. 断言：Redis 实扣（frozen 消耗）+ 链上到账 =====
	m := balanceOf(ctx, rdb, carol, "TOKENB")
	if got := hgetDecimal(m, "settled_available"); !got.Equal(mustDecimal("30")) {
		t.Fatalf("carol settled_available = %s, want 30", got.String())
	}
	if got := hgetDecimal(m, "settled_frozen"); !got.IsZero() {
		t.Fatalf("carol settled_frozen = %s, want 0 (debited by done consumer)", got.String())
	}
	if got := e2eOnChainTokenBalance(t, ethCli, e2eTokenB, carol); got.Cmp(mustDecimal("20").Shift(18).BigInt()) != 0 {
		t.Fatalf("carol on-chain TOKENB = %s, want 20e18", got.String())
	}
	t.Logf("withdraw e2e passed, withdrawId: %s, tx: %s", wdIdHex, row.TxHash)
}

// TestWithdrawRevertUnfreeze 失败路径：链下余额（100）> 链上托管（5）→ 提交 revert
// → FAILED + withdraw_failed → WithdrawFailedConsumer 自动解冻回 settled_available
func TestWithdrawRevertUnfreeze(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	if err := lua.LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load lua functions: %v", err)
	}
	cli := newTradeClient(t)

	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	withdrawDAO := dao.NewWithdrawDAO(db)

	ethCli := e2eDial(t)
	deployer := e2eDeployer(t)

	runID := fmt.Sprintf("%d", time.Now().UnixNano())
	daveKey, dave := mustTestWallet("WD_FAIL_" + runID)

	// ===== 1. 链上托管 5 TOKENB；再 lua.Deposit 95（模拟链下已结算余额大于链上）=====
	e2eFundOnChain(t, ctx, ethCli, deployer, daveKey, e2eTokenB, mustDecimal("5").Shift(18).BigInt())
	waitFor(t, 60*time.Second, "dave deposit credited (TOKENB=5)", func() (bool, error) {
		m := balanceOf(ctx, rdb, dave, "TOKENB")
		return hgetDecimal(m, "settled_available").Equal(mustDecimal("5")), nil
	})
	deposit(t, ctx, rdb, dave, "TOKENB", mustDecimal("95"), "wd_fail_"+runID)

	// ===== 2. 提现 100：冻结通过（链下余额充足），链上必然 revert =====
	wdId := e2eWithdrawID("TEST_WITHDRAW_FAIL_" + runID)
	wdIdHex := vault.WithdrawIDHex(wdId)
	amountWei := mustDecimal("100").Shift(18).BigInt()
	signer := vault.NewWithdrawSigner(daveKey, e2eChainID, e2eVault)
	sig, err := signer.Sign(vault.WithdrawMessage(common.HexToAddress(dave), e2eTokenB, amountWei, wdId, 0))
	if err != nil {
		t.Fatalf("sign withdraw: %v", err)
	}
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", dave))
	resp, err := cli.Withdraw(rpcCtx, &tradesvrclient.WithdrawRequest{
		Token:      "TOKENB",
		Amount:     "100",
		WithdrawId: wdIdHex,
		ExpireAt:   0,
		Signature:  hex.EncodeToString(sig),
	})
	if err != nil {
		t.Fatalf("withdraw rpc: %v", err)
	}
	if resp.Status != "PENDING" {
		t.Fatalf("withdraw resp status = %s, want PENDING", resp.Status)
	}

	// ===== 3. 提交 revert 终态 + 自动解冻 =====
	waitFor(t, 90*time.Second, "withdraw FAILED", func() (bool, error) {
		row, err := withdrawDAO.FindById(ctx, wdIdHex)
		if err != nil {
			return false, nil
		}
		return consts.WithdrawStatus(row.Status) == consts.WithdrawStatusFailed, nil
	})
	row, err := withdrawDAO.FindById(ctx, wdIdHex)
	if err != nil {
		t.Fatalf("find withdraw: %v", err)
	}
	// 估算 revert（余额不足在 eth_estimateGas 阶段失败）交易不会广播，tx hash 为空；
	// 回执 revert（签名非法等）有 tx hash。只强约束失败原因回填
	if row.FailReason == "" {
		t.Fatalf("fail reason empty, tx: %q", row.TxHash)
	}
	// 解冻由 withdraw_failed 消费侧异步完成（FAILED 先置、消费后至），轮询等待
	waitFor(t, 60*time.Second, "dave unfrozen back to available 100", func() (bool, error) {
		m := balanceOf(ctx, rdb, dave, "TOKENB")
		return hgetDecimal(m, "settled_available").Equal(mustDecimal("100")) &&
			hgetDecimal(m, "settled_frozen").IsZero(), nil
	})
	m := balanceOf(ctx, rdb, dave, "TOKENB")
	if got := hgetDecimal(m, "settled_available"); !got.Equal(mustDecimal("100")) {
		t.Fatalf("dave settled_available = %s, want 100 (unfrozen)", got.String())
	}
	// 链上未转出：钱包余额仍为 0（托管 5 原样留在 Vault）
	if got := e2eOnChainTokenBalance(t, ethCli, e2eTokenB, dave); got.Sign() != 0 {
		t.Fatalf("dave on-chain TOKENB = %s, want 0", got.String())
	}
	t.Logf("withdraw revert/unfreeze passed, withdrawId: %s, tx: %s, reason: %s",
		wdIdHex, row.TxHash, row.FailReason)
}
