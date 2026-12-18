// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.20;

import {Test} from "forge-std/Test.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {Vault} from "../src/Vault.sol";
import {Settle} from "../src/Settle.sol";
import {ERC20Mock} from "./mocks/ERC20Mock.sol";

contract SettleTest is Test {
    Vault internal vault;
    Settle internal settle;
    ERC20Mock internal tokenA; // base token
    ERC20Mock internal tokenB; // quote token

    address internal operator = makeAddr("operator");
    address internal feeWallet = makeAddr("feeWallet");
    address internal maker = makeAddr("maker");
    address internal taker = makeAddr("taker");

    bytes32 internal constant BATCH_ID = bytes32(uint256(1));
    bytes32 internal constant TRADE_ID = bytes32(uint256(100));
    uint256 internal constant BASE_AMOUNT = 100 ether;
    uint256 internal constant QUOTE_AMOUNT = 2_000 ether;
    uint256 internal constant MAKER_FEE = 2 ether;
    uint256 internal constant TAKER_FEE = 1 ether;
    uint256 internal constant FUND = 1_000_000 ether;

    function setUp() public {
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
        b = Settle.SettlementBatch({
            batchId: BATCH_ID,
            trades: trades,
            timestamp: block.timestamp,
            operatorSig: ""
        });
    }

    // ======== batchSettle ========

    function test_BatchSettle_BuyTrade_WithFees() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        trades[0] = _buyTrade();

        vm.expectEmit(true, true, true, true, address(settle));
        emit Settle.BatchSettleEvent(BATCH_ID, 1, block.timestamp);
        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));

        // base: taker -> maker
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND + BASE_AMOUNT);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND - BASE_AMOUNT);
        // quote: maker -> taker,双边手续费划给 feeWallet
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND - QUOTE_AMOUNT - MAKER_FEE);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND + QUOTE_AMOUNT - TAKER_FEE);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), MAKER_FEE + TAKER_FEE);
        assertEq(settle.getFeeBalance(address(tokenB)), MAKER_FEE + TAKER_FEE);
        assertEq(settle.getFeeBalance(address(tokenA)), 0);
    }

    function test_BatchSettle_SellTrade_WithFees() public {
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        trades[0] = _sellTrade();

        vm.prank(operator);
        settle.batchSettle(_makeBatch(trades));

        // base: maker -> taker
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND - BASE_AMOUNT);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND + BASE_AMOUNT);
        // quote: taker -> maker,双边手续费划给 feeWallet
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND + QUOTE_AMOUNT - MAKER_FEE);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND - QUOTE_AMOUNT - TAKER_FEE);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), MAKER_FEE + TAKER_FEE);
        assertEq(settle.getFeeBalance(address(tokenB)), MAKER_FEE + TAKER_FEE);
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
        vm.prank(maker);
        vm.expectRevert(Settle.NoAuthError.selector);
        settle.batchSettle(_makeBatch(trades));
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
        vm.expectRevert(Settle.DuplicatedBatchError.selector);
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
        vm.expectRevert(Settle.DuplicatedTradeError.selector);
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

        // 新 batchId 但复用已结算的 tradeId
        Settle.SettlementBatch memory batch2 = _makeBatch(trades);
        batch2.batchId = bytes32(uint256(2));
        vm.expectRevert(Settle.DuplicatedTradeError.selector);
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
            abi.encodeWithSelector(Vault.InsufficientBalance.selector, address(tokenB), QUOTE_AMOUNT, 0)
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
            abi.encodeWithSelector(Vault.InsufficientBalance.selector, address(tokenA), BASE_AMOUNT, 0)
        );
        settle.batchSettle(_makeBatch(trades));

        // 整批回滚,不存在部分结算
        assertEq(settle.getFeeBalance(address(tokenB)), 0);
        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND);
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND);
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

        assertEq(vault.getTokenBalance(maker, address(tokenA)), FUND + baseAmount);
        assertEq(vault.getTokenBalance(taker, address(tokenA)), FUND - baseAmount);
        assertEq(vault.getTokenBalance(maker, address(tokenB)), FUND - quoteAmount - makerFee);
        assertEq(vault.getTokenBalance(taker, address(tokenB)), FUND + quoteAmount - takerFee);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), makerFee + takerFee);
        assertEq(settle.getFeeBalance(address(tokenB)), makerFee + takerFee);
    }

    // ======== updateOperator / updateFeeWallet ========

    function test_UpdateOperator_TakesEffect() public {
        address newOperator = makeAddr("newOperator");
        Settle.Trade[] memory trades = new Settle.Trade[](1);
        Settle.Trade memory t = _buyTrade();
        t.makerFee = 0;
        t.takerFee = 0;
        trades[0] = t;

        settle.updateOperator(newOperator);

        // 新 operator 可结算
        vm.prank(newOperator);
        settle.batchSettle(_makeBatch(trades));

        // 旧 operator 失效,同 batchId 再次结算被拒
        vm.prank(operator);
        vm.expectRevert(Settle.NoAuthError.selector);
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

        assertEq(vault.getTokenBalance(newFeeWallet, address(tokenB)), MAKER_FEE + TAKER_FEE);
        assertEq(vault.getTokenBalance(feeWallet, address(tokenB)), 0);
    }
}
