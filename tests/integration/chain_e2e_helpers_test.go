//go:build integration

// 链上 E2E 测试共享助手：直连 anvil、链上充值入账（deployer 转币给测试钱包 →
// 钱包 approve → deposit → DepositEvent → chain-svr 扫块 → balance_flow →
// trade-svr 入账 settled_available）与交易回执等待。
// 结算上链（settle_e2e_test.go）与常规提现（withdraw_e2e_test.go）两个用例共用。
// 与既有用例的差异：测试资金走链上充值入口而非直接 lua.Deposit——充值链路本身
// 纳入覆盖；提现 revert 场景需要「链下余额 > 链上托管」，差额部分再用 lua.Deposit 补。
//
// 前置：三服务已运行，anvil 已部署 Vault/Settle（地址与 testSigVaultAddr 同源），
// deployer = anvil #0（根 .env OPERATOR_PRIVATE_KEY，TokenA-D 各持 10 亿）。
package integration

import (
	"context"
	"crypto/ecdsa"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"hybrid-ex/common/contracts/erc20"
	"hybrid-ex/common/contracts/vault"
	"hybrid-ex/common/envcfg"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// e2e 链参数：本地 anvil（与 tradesvr.yaml Sig / chainsvr.yaml 一致，重部署同步更新）
var (
	e2eRPC     = "http://127.0.0.1:8545"
	e2eChainID = big.NewInt(31337)
	// e2eVault 与 testSigVaultAddr 同值（复用既有常量保持单一来源）
	e2eVault  = common.HexToAddress(testSigVaultAddr)
	e2eTokenA = common.HexToAddress("0x5FbDB2315678afecb367f032d93F642f64180aa3")
	e2eTokenB = common.HexToAddress("0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512")
)

// e2eDeployer 部署者私钥（anvil #0 = operator = fee wallet）：从根 .env 读取，
// 缺失报错提示 cp .env.example
func e2eDeployer(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	if err := envcfg.Load(); err != nil {
		t.Fatalf("load .env: %v", err)
	}
	keyHex := strings.TrimPrefix(os.Getenv("OPERATOR_PRIVATE_KEY"), "0x")
	key, err := crypto.HexToECDSA(keyHex)
	if err != nil {
		t.Fatalf("parse deployer key: %v", err)
	}
	return key
}

// e2eDial 直连链 RPC
func e2eDial(t *testing.T) *ethclient.Client {
	t.Helper()
	cli, err := ethclient.Dial(e2eRPC)
	if err != nil {
		t.Fatalf("dial chain %s: %v", e2eRPC, err)
	}
	return cli
}

// e2eWaitReceipt 轮询交易回执（revert 即 Fatal）
func e2eWaitReceipt(t *testing.T, ctx context.Context, cli *ethclient.Client,
	tx *types.Transaction, what string) *types.Receipt {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		rc, err := cli.TransactionReceipt(ctx, tx.Hash())
		if err == nil && rc != nil {
			if rc.Status != 1 {
				t.Fatalf("%s: tx reverted, tx: %s", what, tx.Hash().Hex())
			}
			return rc
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("%s: timeout waiting receipt, tx: %s", what, tx.Hash().Hex())
	return nil
}

// e2eSendETH deployer 原生转账（给测试钱包付 gas）
func e2eSendETH(t *testing.T, ctx context.Context, cli *ethclient.Client,
	fromKey *ecdsa.PrivateKey, to common.Address, value *big.Int) {
	t.Helper()
	from := crypto.PubkeyToAddress(fromKey.PublicKey)
	nonce, err := cli.PendingNonceAt(ctx, from)
	if err != nil {
		t.Fatalf("pending nonce: %v", err)
	}
	tx := types.NewTransaction(nonce, to, value, 21000, big.NewInt(1_000_000_000), nil)
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(e2eChainID), fromKey)
	if err != nil {
		t.Fatalf("sign eth transfer: %v", err)
	}
	if err = cli.SendTransaction(ctx, signed); err != nil {
		t.Fatalf("send eth transfer: %v", err)
	}
	e2eWaitReceipt(t, ctx, cli, signed, "eth transfer")
}

// e2eFundOnChain 链上充值三步（每步等回执）：deployer → 钱包转币，钱包 approve
// Vault，钱包 deposit（发 DepositEvent，chain-svr 扫块后经 balance_flow 入账 Redis）。
// gas 由 deployer 先转 1 ETH 资助
func e2eFundOnChain(t *testing.T, ctx context.Context, cli *ethclient.Client,
	deployer, wallet *ecdsa.PrivateKey, token common.Address, amount *big.Int) {
	t.Helper()
	to := crypto.PubkeyToAddress(wallet.PublicKey)
	e2eSendETH(t, ctx, cli, deployer, to, big.NewInt(1_000_000_000_000_000_000))

	erc20T, err := erc20.NewIERC20MetadataTransactor(token, cli)
	if err != nil {
		t.Fatalf("new erc20 transactor: %v", err)
	}
	opts, err := bind.NewKeyedTransactorWithChainID(deployer, e2eChainID)
	if err != nil {
		t.Fatalf("new deployer opts: %v", err)
	}
	tx, err := erc20T.Transfer(opts, to, amount)
	if err != nil {
		t.Fatalf("erc20 transfer: %v", err)
	}
	e2eWaitReceipt(t, ctx, cli, tx, "erc20 transfer")

	wOpts, err := bind.NewKeyedTransactorWithChainID(wallet, e2eChainID)
	if err != nil {
		t.Fatalf("new wallet opts: %v", err)
	}
	tx, err = erc20T.Approve(wOpts, e2eVault, amount)
	if err != nil {
		t.Fatalf("erc20 approve: %v", err)
	}
	e2eWaitReceipt(t, ctx, cli, tx, "erc20 approve")

	vaultT, err := vault.NewVaultTransactor(e2eVault, cli)
	if err != nil {
		t.Fatalf("new vault transactor: %v", err)
	}
	tx, err = vaultT.Deposit(wOpts, token, amount)
	if err != nil {
		t.Fatalf("vault deposit: %v", err)
	}
	e2eWaitReceipt(t, ctx, cli, tx, "vault deposit")
}
