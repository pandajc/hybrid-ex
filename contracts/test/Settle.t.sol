// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.20;

import {Test} from "forge-std/Test.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {ECDSA} from "@openzeppelin/contracts/utils/cryptography/ECDSA.sol";
import {Vault} from "../src/Vault.sol";
import {Settle} from "../src/Settle.sol";
import {ERC20Mock} from "./mocks/ERC20Mock.sol";

contract SettleTest is Test {
    Vault internal vault;
    Settle internal settle;
    ERC20Mock internal tokenA; // base token
    ERC20Mock internal tokenB; // quote token

    // operator 必须持私钥以对 batch 做 EIP-712 签名,取 anvil 默认账户 #0/#1
    uint256 internal constant OPERATOR_KEY = 0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80;
    uint256 internal constant NEW_OPERATOR_KEY = 0x59c6995e998f97a5a0034912ca6f1079d568cba0a1ee8a0d584b365dd0dc32b;
    // 非 operator 签名者,用于验证签名主体校验
    uint256 internal constant OTHER_KEY = 0x5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a;

    address internal operator;
    address internal newOperator;
    address internal otherSigner;
    address internal feeWallet = makeAddr("feeWallet");
    address internal maker = makeAddr("maker");
    address internal taker = makeAddr("taker");

    bytes32 internal constant BATCH_ID = bytes32(uint256(1));
    bytes32 internal constant TRADE_ID = bytes32(uint256(100));
    // 与 src/Settle.sol 常量逐字一致;勿经合约实例读取,helper 里的 external call
    // 会吃掉 vm.prank/vm.expectRevert 对下一笔调用的绑定
    bytes32 internal constant TRADE_TYPEHASH = keccak256(
        "Trade(bytes32 tradeId,address maker,address taker,address baseToken,address quoteToken,uint256 baseAmount,uint256 quoteAmount,uint256 makerFee,uint256 takerFee,bool isBuy)"
    );
    bytes32 internal constant BATCH_TYPEHASH =
        keccak256("SettlementBatch(bytes32 batchId,bytes32 tradesHash,uint256 timestamp)");
    uint256 internal constant BASE_AMOUNT = 100 ether;
    uint256 internal constant QUOTE_AMOUNT = 2_000 ether;
    uint256 internal constant MAKER_FEE = 2 ether;
    uint256 internal constant TAKER_FEE = 1 ether;
    uint256 internal constant FUND = 1_000_000 ether;

    function setUp() public {
        operator = vm.addr(OPERATOR_KEY);
        newOperator = vm.addr(NEW_OPERATOR_KEY);
        otherSigner = vm.addr(OTHER_KEY);

        vault = new Vault();
        // feeWallet 由构造器初始化,无需再调 updateFeeWallet
        settle = new Settle(operator, payable(address(vault)), feeWallet);
        vault.updateSettleContractAddr(address(settle));

        tokenA = new ERC20Mock();
        tokenB = new ERC20Mock();
        vault.addToken(address(tokenA));
        vault.addToken(address(tokenB));

        _depositFunds(maker);
        _depositFunds(taker);
    }

    function _depositFunds(address user) internal {
        tokenA.mint(user, FUND);
        tokenB.mint(user, FUND);
        vm.startPrank(user);
        tokenA.approve(address(vault), type(uint256).max);
        tokenB.approve(address(vault), type(uint256).max);
        vault.deposit(address(tokenA), FUND);
        vault.deposit(address(tokenB), FUND);
        vm.stopPrank();
    }

    /// maker 买 base:quote maker->taker,base taker->maker,双边手续费均记在 quote
    function _buyTrade() internal view returns (Settle.Trade memory t) {
        t = Settle.Trade({
            tradeId: TRADE_ID,
            maker: maker,
            taker: taker,
            baseToken: address(tokenA),
            quoteToken: address(tokenB),
            baseAmount: BASE_AMOUNT,
            quoteAmount: QUOTE_AMOUNT,
            makerFee: MAKER_FEE,
            takerFee: TAKER_FEE,
            isBuy: true
        });
    }

    /// maker 卖 base:base maker->taker,quote taker->maker,双边手续费均记在 quote
    function _sellTrade() internal view returns (Settle.Trade memory t) {
        t = Settle.Trade({
            tradeId: TRADE_ID,
            maker: maker,
            taker: taker,
            baseToken: address(tokenA),
            quoteToken: address(tokenB),
            baseAmount: BASE_AMOUNT,
            quoteAmount: QUOTE_AMOUNT,
            makerFee: MAKER_FEE,
            takerFee: TAKER_FEE,
            isBuy: false
        });
    }

    function _makeBatch(Settle.Trade[] memory trades)
        internal
        view
        returns (Settle.SettlementBatch memory b)
    {
        b = _signedBatch(_unsignedBatch(trades), OPERATOR_KEY);
    }

    function _unsignedBatch(Settle.Trade[] memory trades)
        internal
        view
        returns (Settle.SettlementBatch memory b)
    {
        b = Settle.SettlementBatch({
            batchId: BATCH_ID,
            trades: trades,
            timestamp: block.timestamp,
            operatorSig: ""
        });
    }

    /// 按 Settle.sol 的 EIP-712("Settle","1.0") 规则对 batch 全部字段签名,
    /// typehash 读合约公开常量,domain 按 OZ EIP712 规则手动拼装(v5 未暴露 getter)
    function _signedBatch(Settle.SettlementBatch memory b, uint256 signerKey)
        internal
        view
        returns (Settle.SettlementBatch memory)
    {
        bytes32[] memory hs = new bytes32[](b.trades.length);
        for (uint256 i = 0; i < b.trades.length; i++) {
            Settle.Trade memory t = b.trades[i];
            hs[i] = keccak256(
                abi.encode(
                    TRADE_TYPEHASH,
                    t.tradeId,
                    t.maker,
                    t.taker,
                    t.baseToken,
                    t.quoteToken,
                    t.baseAmount,
                    t.quoteAmount,
                    t.makerFee,
                    t.takerFee,
                    t.isBuy
                )
            );
        }
        bytes32 tradesHash = keccak256(abi.encodePacked(hs));

        bytes32 domainSeparator = keccak256(
            abi.encode(
                keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"),
                keccak256(bytes("Settle")),
                keccak256(bytes("1.0")),
                block.chainid,
                address(settle)
            )
        );
        bytes32 structHash = keccak256(abi.encode(BATCH_TYPEHASH, b.batchId, tradesHash, b.timestamp));
        bytes32 digest = keccak256(abi.encodePacked("\x19\x01", domainSeparator, structHash));

        (uint8 v, bytes32 r, bytes32 s) = vm.sign(signerKey, digest);
        b.operatorSig = abi.encodePacked(r, s, v);
        return b;
    }

    // ======== batchSettle ========

    function test_BatchSettle_BuyTrade_WithFees() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        trades[0] = _buyTrade();

        vm.expectEmit(true, true, true, true, address(settle));
        emit Settle.BatchSettleEvent(BATCH_ID, 1, block.timestamp);
        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));

        // base: taker -> maker;maker 费从收到的 base 扣（与链下清算口径一致）
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND + BASE_AMOUNT - MAKER_FEE);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND - BASE_AMOUNT);
        // quote: maker -> taker;taker 费从收到的 quote 扣
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND - QUOTE_AMOUNT);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND + QUOTE_AMOUNT - TAKER_FEE);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenA)), MAKER_FEE);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), TAKER_FEE);
        assertEq(settle.getFeeBalance(address(tokenA)), MAKER_FEE);
        assertEq(settle.getFeeBalance(address(tokenB)), TAKER_FEE);
    }

    function test_BatchSettle_SellTrade_WithFees() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        trades[0] = _sellTrade();

        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));

        // base: maker -> taker;taker 费从收到的 base 扣
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND - BASE_AMOUNT);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND + BASE_AMOUNT - TAKER_FEE);
        // quote: taker -> maker;maker 费从收到的 quote 扣
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND + QUOTE_AMOUNT - MAKER_FEE);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND - QUOTE_AMOUNT);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenA)), TAKER_FEE);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), MAKER_FEE);
        assertEq(settle.getFeeBalance(address(tokenA)), TAKER_FEE);
        assertEq(settle.getFeeBalance(address(tokenB)), MAKER_FEE);
    }

    function test_BatchSettle_SellTrade_NoFees() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        Settle.Trade memory t = _sellTrade();
        t.makerFee = 0;
        t.takerFee = 0;
        trades[0] = t;

        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));

        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND - BASE_AMOUNT);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND + BASE_AMOUNT);
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND + QUOTE_AMOUNT);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND - QUOTE_AMOUNT);
        assertEq(settle.getFeeBalance(address(tokenB)), 0);
    }

    function test_BatchSettle_MultipleTrades() public {
        Settle.Trade[] memory trades = new Settle.Trade[](3);
        // 逐个元素独立构造,避免内存结构体赋值的别名问题
        trades[0] = _buyTrade();
        trades[0].makerFee = 0;
        trades[0].takerFee = 0;
        trades[0].tradeId = bytes32(uint256(101));
        trades[1] = _sellTrade();
        trades[1].makerFee = 0;
        trades[1].takerFee = 0;
        trades[1].tradeId = bytes32(uint256(102));
        trades[2] = _buyTrade();
        trades[2].makerFee = 0;
        trades[2].takerFee = 0;
        trades[2].tradeId = bytes32(uint256(103));

        vm.expectEmit(true, true, true, true, address(settle));
        emit Settle.BatchSettleEvent(BATCH_ID, 3, block.timestamp);
        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));

        // 两买一卖:买 = maker 收 base 付 quote,卖相反,净效应各抵消一笔
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND + BASE_AMOUNT);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND - BASE_AMOUNT);
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND - QUOTE_AMOUNT);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND + QUOTE_AMOUNT);
        assertEq(settle.getFeeBalance(address(tokenB)), 0);
    }

    function test_RevertIf_BatchSettle_EmptyTrades() public {
        Settle.Trade[] memory trades = new Settle.Trade[](0);
        vm.prank(operator);
        vm.expectRevert(bytes("no trades"));
        settle.batchSettle(_makeBatch(trades));
    }

    function test_RevertIf_BatchSettle_NotOperator() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        trades[0] = _buyTrade();
        // batch 由非 operator 私钥签名,recovered 地址不匹配
        vm.prank(maker);
        vm.expectRevert(bytes("invalid operator signature"));
        settle.batchSettle(_signedBatch(_unsignedBatch(trades), OTHER_KEY));
    }

    function test_RevertIf_BatchSettle_EmptySignature() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        trades[0] = _buyTrade();
        vm.prank(operator);
        vm.expectRevert(
            abi.encodeWithSelector(ECDSA.ECDSAInvalidSignatureLength.selector, 0)
        );
        settle.batchSettle(_unsignedBatch(trades));
    }

    // ======== 去重 ========

    function test_RevertIf_BatchSettle_DuplicatedBatchId() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        Settle.Trade memory t = _buyTrade();
        t.makerFee = 0;
        t.takerFee = 0;
        trades[0] = t;

        vm.startPrank(operator);
        settle.batchSettle(_makeBatch(trades));
        vm.expectRevert(abi.encodeWithSelector(Settle.DuplicatedBatchError.selector, BATCH_ID));
        settle.batchSettle(_makeBatch(trades));
        vm.stopPrank();

        // 余额只划转一次
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND + BASE_AMOUNT);
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND - QUOTE_AMOUNT);
    }

    function test_RevertIf_BatchSettle_DuplicatedTradeIdInSameBatch() public {
        Settle.Trade[] memory trades = new Settle.Trade[](2);
        Settle.Trade memory t = _buyTrade();
        t.makerFee = 0;
        t.takerFee = 0;
        trades[0] = t;
        trades[1] = t; // 同一批内重复 tradeId

        vm.prank(operator);
        vm.expectRevert(abi.encodeWithSelector(Settle.DuplicatedBatchTradeError.selector, t.tradeId));
        settle.batchSettle(_makeBatch(trades));

        // 未产生任何划转
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND);
    }

    function test_RevertIf_BatchSettle_DuplicatedTradeIdAcrossBatches() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        Settle.Trade memory t = _buyTrade();
        t.makerFee = 0;
        t.takerFee = 0;
        trades[0] = t;

        vm.startPrank(operator);
        settle.batchSettle(_makeBatch(trades));

        // 新 batchId 但复用已结算的 tradeId;batchId 入签,改动后必须重新签名
        Settle.SettlementBatch memory batch2 = _unsignedBatch(trades);
        batch2.batchId = bytes32(uint256(2));
        batch2 = _signedBatch(batch2, OPERATOR_KEY);
        vm.expectRevert(abi.encodeWithSelector(Settle.DuplicatedTradeError.selector, trades[0].tradeId));
        settle.batchSettle(batch2);
        vm.stopPrank();
    }

    function test_BatchSettle_FailedBatchCanRetry() public {
        // 第一批含无余额 maker,整批回滚且不标记 batchId
        address poor = makeAddr("poor");
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        Settle.Trade memory t = _buyTrade();
        t.makerFee = 0;
        t.takerFee = 0;
        t.maker = poor;
        trades[0] = t;

        vm.startPrank(operator);
        // buy 的第一笔划转是 quote maker->taker,poor 无 quote 余额
        vm.expectRevert(
            abi.encodeWithSelector(Vault.SettleInsufficientBalance.selector, TRADE_ID, poor)
        );
        settle.batchSettle(_makeBatch(trades));

        // 同 batchId 重试,换成有余额的 maker 后成功
        t.maker = maker;
        trades[0] = t;
        settle.batchSettle(_makeBatch(trades));
        vm.stopPrank();

        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND + BASE_AMOUNT);
        assertEq(settle.getFeeBalance(address(tokenB)), 0);
    }

    function test_RevertIf_BatchSettle_InsufficientBalanceIsAtomic() public {
        address poor = makeAddr("poor"); // 未入金用户作为第二笔的 maker
        Settle.Trade[] memory trades = new Settle.Trade[](2);
        trades[0] = _buyTrade();
        trades[1] = _sellTrade();
        trades[1].tradeId = bytes32(uint256(101));
        trades[1].maker = poor;

        vm.prank(operator);
        vm.expectRevert(
            abi.encodeWithSelector(Vault.SettleInsufficientBalance.selector, bytes32(uint256(101)), poor)
        );
        settle.batchSettle(_makeBatch(trades));

        // 整批回滚,不存在部分结算
        assertEq(settle.getFeeBalance(address(tokenB)), 0);
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND);
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND);
    }

    function test_RevertIf_BatchSettle_FeeExceedsReceivedIsAtomic() public {
        // maker 费用超过其收到额度（收到 base = FUND + BASE_AMOUNT）：从收到 token
        // 扣费失败，整批回滚（含已执行的对向划转），不产生部分结算
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        Settle.Trade memory t = _buyTrade();
        t.makerFee = FUND + BASE_AMOUNT + 1 ether;
        t.takerFee = 0;
        trades[0] = t;

        vm.prank(operator);
        // 费用腿余额不足同样抛 SettleInsufficientBalance，from 是费用付款方（maker）
        vm.expectRevert(
            abi.encodeWithSelector(Vault.SettleInsufficientBalance.selector, TRADE_ID, maker)
        );
        settle.batchSettle(_makeBatch(trades));

        // 整批回滚：无余额变动、无批次标记
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND);
        assertEq(settle.getFeeBalance(address(tokenA)), 0);

        // 同 batchId 可重试（批次未标记），正常费用后成功
        Settle.Trade memory t2 = _buyTrade();
        trades[0] = t2;
        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));
        assertEq(vault.getTokenBalance(feeWallet, address(tokenA)), MAKER_FEE);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), TAKER_FEE);
    }

    function testFuzz_BatchSettle_BuyTrade(
        uint256 baseAmount,
        uint256 quoteAmount,
        uint256 makerFee,
        uint256 takerFee
    ) public {
        baseAmount = bound(baseAmount, 1 ether, 100_000 ether);
        quoteAmount = bound(quoteAmount, 1 ether, 100_000 ether);
        makerFee = bound(makerFee, 0, quoteAmount / 2);
        takerFee = bound(takerFee, 0, quoteAmount / 2);

        Settle.Trade[] memory trades = new Settle.Trade[](1);
        Settle.Trade memory t = _buyTrade();
        t.baseAmount = baseAmount;
        t.quoteAmount = quoteAmount;
        t.makerFee = makerFee;
        t.takerFee = takerFee;
        trades[0] = t;

        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));

        // buy：maker 费记收到的 base，taker 费记收到的 quote
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND + baseAmount - makerFee);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND - baseAmount);
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND - quoteAmount);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND + quoteAmount - takerFee);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenA)), makerFee);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), takerFee);
        assertEq(settle.getFeeBalance(address(tokenA)), makerFee);
        assertEq(settle.getFeeBalance(address(tokenB)), takerFee);
    }

    // ======== updateOperator / updateFeeWallet ========

    function test_UpdateOperator_TakesEffect() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        Settle.Trade memory t = _buyTrade();
        t.makerFee = 0;
        t.takerFee = 0;
        trades[0] = t;

        settle.updateOperator(newOperator);

        // 新 operator 的私钥签名可结算
        vm.prank(newOperator);
        settle.batchSettle(_signedBatch(_unsignedBatch(trades), NEW_OPERATOR_KEY));

        // 旧 operator 私钥签名失效,同 batchId 再次结算被拒
        vm.prank(operator);
        vm.expectRevert(bytes("invalid operator signature"));
        settle.batchSettle(_makeBatch(trades));
    }

    function test_RevertIf_UpdateOperator_NotOwner() public {
        vm.prank(operator);
        vm.expectRevert(abi.encodeWithSelector(Ownable.OwnableUnauthorizedAccount.selector, operator));
        settle.updateOperator(operator);
    }

    function test_RevertIf_UpdateOperator_ZeroAddress() public {
        vm.expectRevert(bytes("invalid operator address"));
        settle.updateOperator(address(0));
    }

    function test_RevertIf_UpdateFeeWallet_NotOwner() public {
        vm.prank(operator);
        vm.expectRevert(abi.encodeWithSelector(Ownable.OwnableUnauthorizedAccount.selector, operator));
        settle.updateFeeWallet(operator);
    }

    function test_RevertIf_UpdateFeeWallet_ZeroAddress() public {
        vm.expectRevert(bytes("invalid fee wallet address"));
        settle.updateFeeWallet(address(0));
    }

    function test_UpdateFeeWallet_TakesEffect() public {
        address newFeeWallet = makeAddr("newFeeWallet");
        settle.updateFeeWallet(newFeeWallet);

        Settle.Trade[] memory trades = new Settle.Trade[](1);
        trades[0] = _buyTrade();
        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));

        // buy：maker 费记 base，taker 费记 quote，双币费用都划给新 feeWallet
        assertEq(vault.getTokenBalance(newFeeWallet, address(tokenA)), MAKER_FEE);
        assertEq(vault.getTokenBalance(newFeeWallet, address(tokenB)), TAKER_FEE);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenA)), 0);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), 0);
    }
}
