# hybrid-ex

Hybrid exchange：链下 matching engine（match-svr）+ 链上结算（trade-svr / chain-svr / Vault contract）。

> Foundry 工具链的详细用法见 [contracts/README.md](contracts/README.md)。

## Contract ABI 与 Go 绑定生成

Contract 改完后需要用 go-ethereum 的 abigen 重新生成 Go 绑定，流程如下。

### 环境要求

- Foundry：solc 由 `forge build` 自动下载管理，无需单独安装。
- go-ethereum 与 abigen **版本必须一致**，否则生成的绑定可能编译不过：

```bash
go get github.com/ethereum/go-ethereum@latest
GETH_VER=$(grep 'github.com/ethereum/go-ethereum ' go.mod | awk '{print $2}')
go install github.com/ethereum/go-ethereum/cmd/abigen@$GETH_VER
```

### 生成步骤（在 contracts/ 目录下执行）

```bash
# 1. 编译 contract（产物在 out/<Contract>.sol/<Contract>.json，已含 abi 和 bytecode）
forge build

# 2. 导出 ABI（forge inspect --json 输出纯 JSON，无需 jq）
forge inspect --json Vault abi > out/abi/Vault.abi

# 3. 生成 Go 绑定（目标目录必须先存在，abigen 不会自动创建）
mkdir -p ../common/contracts/vault
abigen --abi out/abi/Vault.abi --pkg vault --type Vault \
       --out ../common/contracts/vault/vault.go

# 4. 整理依赖并验证编译
cd ..
go mod tidy
go build ./common/contracts/...
```

### 注意事项

- **每次 contract 改动后重跑第 2、3 步**；生成的绑定文件不要手改，重新生成会覆盖。
- 绑定统一放在 `common/contracts/<contract 小写名>/`，一个 contract 一个子包。
- 需要在 Go 侧部署 contract 时，额外导出字节码并在 abigen 加 `--bin`（会生成 `DeployVault()` 函数）：

  ```bash
  forge inspect --json Vault bytecode > out/abi/Vault.bin
  abigen --abi out/abi/Vault.abi --bin out/abi/Vault.bin \
         --pkg vault --type Vault --out ../common/contracts/vault/vault.go
  ```

- 新增 contract（如 Token.sol）时，把上面命令里的 `Vault` 换成对应名字，`--pkg` 用小写。
- out/ 下目录繁多（含依赖 contract 的编译产物），ABI 统一导出到 `out/abi/` 便于区分。
