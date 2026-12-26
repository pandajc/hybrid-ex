// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Script} from "forge-std/Script.sol";
import {console2} from "forge-std/Test.sol";
import {Vault} from "../src/Vault.sol";
import {Settle} from "../src/Settle.sol";
import {TokenA, TokenB, TokenC, TokenD} from "../src/Token.sol";

/// 开发环境一键部署:TokenA-D + Vault + Settle + 互相关联 + token 注册。
/// 全部参数走环境变量,缺省值面向本地 anvil(默认账户 #0):
///   PRIVATE_KEY   部署私钥(缺省为 anvil #0)
///   VAULT_ADDR    已有 Vault 地址则跳过部署直接复用(缺省空=新部署)
///   OPERATOR_ADDR 结算签名 operator(缺省=部署私钥对应地址)
///   FEE_WALLET    手续费钱包(缺省=部署私钥对应地址)
///
/// 本地: cp .env.example contracts/.env 后 forge script script/Deploy.s.sol --broadcast --rpc-url http://127.0.0.1:8545
///       （私钥从 contracts/.env 的 PRIVATE_KEY 读取,脚本不携带任何明文私钥）
/// 链上: PRIVATE_KEY=0x.. OPERATOR_ADDR=0x.. FEE_WALLET=0x.. forge script script/Deploy.s.sol --broadcast --rpc-url $RPC
contract Deploy is Script {

    Vault internal vault;
    Settle internal settle;

    function run() public {
        // 私钥必须由 .env（forge 自动加载 contracts/.env）或环境变量提供
        uint256 deployerKey = vm.envUint("PRIVATE_KEY");
        address deployer = vm.addr(deployerKey);
        address operatorAddr = vm.envOr("OPERATOR_ADDR", deployer);
        address feeWallet = vm.envOr("FEE_WALLET", deployer);

        vm.startBroadcast(deployerKey);

        TokenA tokenA = new TokenA();
        TokenB tokenB = new TokenB();
        TokenC tokenC = new TokenC();
        TokenD tokenD = new TokenD();

        // 复用已有 Vault(如仅重发 Settle),否则新部署
        string memory vaultAddrEnv = vm.envOr("VAULT_ADDR", string(""));
        if (bytes(vaultAddrEnv).length > 0) {
            vault = Vault(payable(vm.parseAddress(vaultAddrEnv)));
        } else {
            vault = new Vault();
        }

        settle = new Settle(operatorAddr, payable(address(vault)), feeWallet);
        // Settle 构造函数不回调 Vault,部署后由 owner 显式绑定
        vault.updateSettleContractAddr(address(settle));

        // 注册进 Vault,AddTokenEvent 由 chain-svr 扫块入 token_tab
        vault.addToken(address(tokenA));
        vault.addToken(address(tokenB));
        vault.addToken(address(tokenC));
        vault.addToken(address(tokenD));

        vm.stopBroadcast();

        // 部署结果打印,供 Go 侧配置文件引用
        console2.log("tokenA", address(tokenA));
        console2.log("tokenB", address(tokenB));
        console2.log("tokenC", address(tokenC));
        console2.log("tokenD", address(tokenD));
        console2.log("vault", address(vault));
        console2.log("settle", address(settle));
        console2.log("operator", operatorAddr);
        console2.log("fee_wallet", feeWallet);
    }
}
