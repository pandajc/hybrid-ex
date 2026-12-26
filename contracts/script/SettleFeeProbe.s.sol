// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Script} from "forge-std/Script.sol";
import {console2} from "forge-std/Test.sol";
import {Vault} from "../src/Vault.sol";
import {Settle} from "../src/Settle.sol";
import {TokenA, TokenB} from "../src/Token.sol";

/// 手续费上链的功能探测（本地 anvil）：真实走一遍「充值 → 组批 → operator EIP-712
/// 签名 → batchSettle → feeBalances 记账」，验证部署的 Settle 是「费用按各边收到
/// token 划转」的新版本（buy 场景 makerFee 记 base、takerFee 记 quote）。
///
/// 运行： forge script script/SettleFeeProbe.s.sol --broadcast --rpc-url http://127.0.0.1:8545
/// 前置： Deploy.s.sol 已部署（地址与下方常量一致，重部署后同步更新）；
///        operator = 部署者（anvil #0，Deploy.s.sol 缺省）
contract SettleFeeProbe is Script {
    // 私钥从 contracts/.env 读取（forge 自动加载），键见仓库根 .env.example

    address constant VAULT_ADDR = 0xDc64a140Aa3E981100a9becA4E685f962f0cF6C9;
    address constant SETTLE_ADDR = 0x5FC8d32690cc91D4c39d9d3abcBD16989F875707;
    address constant TOKENA_ADDR = 0x5FbDB2315678afecb367f032d93F642f64180aa3;
    address constant TOKENB_ADDR = 0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512;

    uint256 internal constant BASE_AMOUNT = 1 ether;    // buy：taker -> maker
    uint256 internal constant QUOTE_AMOUNT = 100 ether; // buy：maker -> taker
    uint256 internal constant MAKER_FEE = 0.001 ether;  // 记 base（maker 买收到 base）
    uint256 internal constant TAKER_FEE = 2 ether;      // 记 quote（taker 卖收到 quote）

    // TRADE/BATCH_TYPEHASH 与 Settle.sol 逐字一致
    bytes32 internal constant TRADE_TYPEHASH = keccak256(
        "Trade(bytes32 tradeId,address maker,address taker,address baseToken,address quoteToken,uint256 baseAmount,uint256 quoteAmount,uint256 makerFee,uint256 takerFee,bool isBuy)"
    );
    bytes32 internal constant BATCH_TYPEHASH =
        keccak256("SettlementBatch(bytes32 batchId,bytes32 tradesHash,uint256 timestamp)");

    function run() public {
        uint256 key0 = vm.envUint("ANVIL_KEY_0");
        uint256 keyMaker = vm.envUint("PROBE_MAKER_KEY");
        uint256 keyTaker = vm.envUint("PROBE_TAKER_KEY");
        address maker = vm.addr(keyMaker);
        address taker = vm.addr(keyTaker);
        Vault vault = Vault(payable(VAULT_ADDR));
        Settle settle = Settle(SETTLE_ADDR);
        TokenA tokenA = TokenA(TOKENA_ADDR);
        TokenB tokenB = TokenB(TOKENB_ADDR);

        // 1. deployer(#0) 分发测试资金，并给 maker/taker 注 gas 费（非 anvil 预付账户）
        vm.startBroadcast(key0);
        (bool okM,) = maker.call{value: 0.1 ether}("");
        require(okM, "fund maker gas");
        (bool okT,) = taker.call{value: 0.1 ether}("");
        require(okT, "fund taker gas");
        tokenA.transfer(taker, 10 ether);
        tokenB.transfer(maker, 1000 ether);
        vm.stopBroadcast();

        // 2. maker 充值 quote、taker 充值 base（各自 key 广播）
        vm.startBroadcast(keyMaker);
        tokenB.approve(VAULT_ADDR, type(uint256).max);
        vault.deposit(TOKENB_ADDR, QUOTE_AMOUNT);
        vm.stopBroadcast();
        vm.startBroadcast(keyTaker);
        tokenA.approve(VAULT_ADDR, type(uint256).max);
        vault.deposit(TOKENA_ADDR, 10 ether);
        vm.stopBroadcast();

        // 3. 组批（1 笔 buy trade）：费用按收到 token（maker 买费记 base）
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        trades[0] = Settle.Trade({
            tradeId: bytes32(uint256(9001)),
            maker: maker,
            taker: taker,
            baseToken: TOKENA_ADDR,
            quoteToken: TOKENB_ADDR,
            baseAmount: BASE_AMOUNT,
            quoteAmount: QUOTE_AMOUNT,
            makerFee: MAKER_FEE,
            takerFee: TAKER_FEE,
            isBuy: true
        });
        Settle.SettlementBatch memory batch = Settle.SettlementBatch({
            batchId: bytes32(uint256(9002)),
            trades: trades,
            timestamp: block.timestamp,
            operatorSig: ""
        });
        batch.operatorSig = _signBatch(batch);

        // 4. operator 提交上链
        vm.startBroadcast(key0);
        settle.batchSettle(batch);
        vm.stopBroadcast();

        // 5. 断言费用记账：makerFee 落 base、takerFee 落 quote（新口径）
        uint256 feeA = settle.getFeeBalance(TOKENA_ADDR);
        uint256 feeB = settle.getFeeBalance(TOKENB_ADDR);
        console2.log("feeBalances(tokenA) expect 0.001e18:", feeA);
        console2.log("feeBalances(tokenB) expect 2e18   :", feeB);
        require(feeA == MAKER_FEE, "maker fee not in base token");
        require(feeB == TAKER_FEE, "taker fee not in quote token");
        require(vault.getTokenBalance(maker, TOKENA_ADDR) == BASE_AMOUNT - MAKER_FEE, "maker base balance");
        require(vault.getTokenBalance(taker, TOKENB_ADDR) == QUOTE_AMOUNT - TAKER_FEE, "taker quote balance");
        console2.log("FEE FLOW VERIFIED: new Settle (fee by received token) is LIVE");
    }

    // _signBatch 按 Settle 合约的 EIP-712("Settle","1.0") 规则对 batch 签名
    // （anvil #0 私钥 = 部署时配置的 operator）
    function _signBatch(Settle.SettlementBatch memory b) internal view returns (bytes memory) {
        uint256 key0 = vm.envUint("ANVIL_KEY_0");
        bytes32[] memory hs = new bytes32[](b.trades.length);
        for (uint256 i = 0; i < b.trades.length; i++) {
            Settle.Trade memory t = b.trades[i];
            hs[i] = keccak256(
                abi.encode(
                    TRADE_TYPEHASH,
                    t.tradeId, t.maker, t.taker, t.baseToken, t.quoteToken,
                    t.baseAmount, t.quoteAmount, t.makerFee, t.takerFee, t.isBuy
                )
            );
        }
        bytes32 tradesHash = keccak256(abi.encodePacked(hs));
        bytes32 domain = keccak256(
            abi.encode(
                keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"),
                keccak256(bytes("Settle")),
                keccak256(bytes("1.0")),
                block.chainid,
                SETTLE_ADDR
            )
        );
        bytes32 structHash = keccak256(abi.encode(BATCH_TYPEHASH, b.batchId, tradesHash, b.timestamp));
        bytes32 digest = keccak256(abi.encodePacked("\x19\x01", domain, structHash));
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(key0, digest);
        return abi.encodePacked(r, s, v);
    }
}
