// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.20;

import {Test} from "forge-std/Test.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {Vault} from "../src/Vault.sol";
import {Settle} from "../src/Settle.sol";
import {ERC20Mock} from "./mocks/ERC20Mock.sol";

/// @dev 重入攻击者:收到 NATIVE 转账时尝试重入 settleTransfer,应被 ReentrancyGuard 拦截
contract ReenterAttacker {
    Vault internal vault;
    bool public reentered;
    bool public guardBlocked;

    constructor(Vault _vault) {
        vault = _vault;
    }

    function depositNative(uint256 amount) external payable {
        require(msg.value == amount, "value mismatch");
        vault.deposit{value: amount}(address(0), amount);
    }

    receive() external payable {
        try vault.settleTransfer(address(0), address(this), address(this), 1, bytes32(0), bytes32(0)) {
            reentered = true;
        } catch (bytes memory reason) {
            guardBlocked = reason.length >= 4
                && bytes4(reason) == ReentrancyGuard.ReentrancyGuardReentrantCall.selector;
        }
    }
}

contract VaultTest is Test {
    Vault internal vault;
    ERC20Mock internal tokenA;
    ERC20Mock internal tokenB;

    address internal alice = makeAddr("alice");
    address internal bob = makeAddr("bob");

    uint256 internal constant AMOUNT = 100 ether;
    uint256 internal constant FORCE_WITHDRAW_DELAY = 3 * 24 * 3600;

    function setUp() public {
        vault = new Vault(); // owner = address(this)
        tokenA = new ERC20Mock();
        tokenB = new ERC20Mock();
        vault.addToken(address(tokenA));
        vault.addToken(address(tokenB));
        vault.addToken(address(0)); // NATIVE
    }

    // ======== deposit ========

    function test_Deposit_Native() public {
        vm.deal(alice, AMOUNT);
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.DepositEvent(alice, address(0), AMOUNT);
        vm.prank(alice);
        vault.deposit{value: AMOUNT}(address(0), AMOUNT);

        assertEq(vault.getTokenBalance(alice, address(0)), AMOUNT);
        assertEq(address(vault).balance, AMOUNT);
    }

    function test_Deposit_ERC20() public {
        tokenA.mint(alice, AMOUNT);
        vm.startPrank(alice);
        tokenA.approve(address(vault), AMOUNT);
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.DepositEvent(alice, address(tokenA), AMOUNT);
        vault.deposit(address(tokenA), AMOUNT);
        vm.stopPrank();

        assertEq(vault.getTokenBalance(alice, address(tokenA)), AMOUNT);
        assertEq(tokenA.balanceOf(address(vault)), AMOUNT);
    }

    function testFuzz_Deposit_ERC20(uint256 amount) public {
        amount = bound(amount, 1, 1_000_000 ether);
        tokenB.mint(alice, amount);
        vm.startPrank(alice);
        tokenB.approve(address(vault), amount);
        vault.deposit(address(tokenB), amount);
        vm.stopPrank();

        assertEq(vault.getTokenBalance(alice, address(tokenB)), amount);
        assertEq(tokenB.balanceOf(address(vault)), amount);
    }

    function test_RevertIf_Deposit_NativeValueMismatch() public {
        vm.deal(alice, AMOUNT + 1);
        vm.prank(alice);
        vm.expectRevert(bytes("invalid value"));
        vault.deposit{value: AMOUNT + 1}(address(0), AMOUNT);
    }

    function test_RevertIf_Deposit_ERC20WithValue() public {
        vm.deal(alice, 1);
        vm.prank(alice);
        vm.expectRevert(bytes("value must be zero"));
        vault.deposit{value: 1}(address(tokenA), AMOUNT);
    }

    function test_RevertIf_Deposit_UnsupportedToken() public {
        ERC20Mock unsupported = new ERC20Mock();
        vm.expectRevert(Vault.NotSupportedToken.selector);
        vault.deposit(address(unsupported), 1);
    }

    function test_RevertIf_Deposit_ZeroAmount() public {
        vm.expectRevert(bytes("invalid amount"));
        vault.deposit(address(tokenA), 0);
    }

    // ======== addToken (only admin) ========

    function test_AddToken() public {
        ERC20Mock tokenC = new ERC20Mock();
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.AddTokenEvent(address(tokenC));
        vault.addToken(address(tokenC));

        assertEq(vault.tokenCount(), 4);
        assertEq(vault.getAllTokens().length, 4);
        assertEq(vault.getAllTokens()[3], address(tokenC));
    }

    function test_AddToken_DuplicatedIsNoop() public {
        vault.addToken(address(tokenA)); // 重复添加
        assertEq(vault.tokenCount(), 3);
    }

    function test_RevertIf_AddToken_NotOwner() public {
        ERC20Mock tokenC = new ERC20Mock();
        vm.prank(alice);
        vm.expectRevert(abi.encodeWithSelector(Ownable.OwnableUnauthorizedAccount.selector, alice));
        vault.addToken(address(tokenC));
    }

    // ======== withdrawByAdmin (only admin) ========

    function _depositFor(address user) internal {
        tokenA.mint(user, AMOUNT);
        vm.startPrank(user);
        tokenA.approve(address(vault), AMOUNT);
        vault.deposit(address(tokenA), AMOUNT);
        vm.stopPrank();
        vm.deal(user, AMOUNT);
        vm.prank(user);
        vault.deposit{value: AMOUNT}(address(0), AMOUNT);
    }

    function test_WithdrawByAdmin_ERC20() public {
        _depositFor(alice);
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.WithdrawByAdminEvent(alice, address(tokenA), AMOUNT);
        vault.withdrawByAdmin(alice, address(tokenA), AMOUNT);

        assertEq(vault.getTokenBalance(alice, address(tokenA)), 0);
        assertEq(tokenA.balanceOf(alice), AMOUNT);
    }

    function test_WithdrawByAdmin_Native() public {
        _depositFor(alice);
        vault.withdrawByAdmin(alice, address(0), AMOUNT);

        assertEq(vault.getTokenBalance(alice, address(0)), 0);
        assertEq(alice.balance, AMOUNT);
        assertEq(address(vault).balance, 0);
    }

    function test_RevertIf_WithdrawByAdmin_NotOwner() public {
        vm.prank(alice);
        vm.expectRevert(abi.encodeWithSelector(Ownable.OwnableUnauthorizedAccount.selector, alice));
        vault.withdrawByAdmin(alice, address(tokenA), 1);
    }

    function test_RevertIf_WithdrawByAdmin_UnsupportedToken() public {
        ERC20Mock unsupported = new ERC20Mock();
        vm.expectRevert(Vault.NotSupportedToken.selector);
        vault.withdrawByAdmin(alice, address(unsupported), 1);
    }

    function test_RevertIf_WithdrawByAdmin_ZeroAmount() public {
        vm.expectRevert(bytes("invalid amount"));
        vault.withdrawByAdmin(alice, address(tokenA), 0);
    }

    function test_RevertIf_WithdrawByAdmin_InsufficientBalance() public {
        vm.expectRevert(
            abi.encodeWithSelector(Vault.InsufficientBalance.selector, address(tokenA), AMOUNT, 0)
        );
        vault.withdrawByAdmin(alice, address(tokenA), AMOUNT);
    }

    // ======== applyForceWithdraw / forceWithdraw ========

    function test_ApplyForceWithdraw() public {
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.ApplyForceWithdrawEvent(alice);
        vm.prank(alice);
        vault.applyForceWithdraw();

        vm.prank(alice);
        vm.expectRevert(Vault.DuplicatedForceWithdrawApply.selector);
        vault.applyForceWithdraw();
    }

    function test_RevertIf_ForceWithdraw_NotApplied() public {
        vm.prank(alice);
        vm.expectRevert(Vault.NotAppliedForceWithdraw.selector);
        vault.forceWithdraw();
    }

    function test_RevertIf_ForceWithdraw_NotReachDelay() public {
        vm.prank(alice);
        vault.applyForceWithdraw();

        vm.warp(block.timestamp + FORCE_WITHDRAW_DELAY - 1);
        vm.prank(alice);
        vm.expectRevert(Vault.NotReachAllowForceWithdrawTime.selector);
        vault.forceWithdraw();
    }

    function test_ForceWithdraw_AllSupportedTokens() public {
        _depositFor(alice);

        vm.prank(alice);
        vault.applyForceWithdraw();
        vm.warp(block.timestamp + FORCE_WITHDRAW_DELAY);

        uint256 nativeBefore = alice.balance;
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.ForceWithdrawEvent(alice);
        vm.prank(alice);
        vault.forceWithdraw();

        assertEq(vault.getTokenBalance(alice, address(tokenA)), 0);
        assertEq(vault.getTokenBalance(alice, address(tokenB)), 0);
        assertEq(vault.getTokenBalance(alice, address(0)), 0);
        assertEq(tokenA.balanceOf(alice), AMOUNT);
        assertEq(alice.balance, nativeBefore + AMOUNT);

        // 已重置申请状态:可再次申请,但不能立即强提
        vm.prank(alice);
        vault.applyForceWithdraw();
        vm.prank(alice);
        vm.expectRevert(Vault.NotReachAllowForceWithdrawTime.selector);
        vault.forceWithdraw();
    }

    function test_ForceWithdraw_ZeroBalanceStillOk() public {
        vm.prank(alice);
        vault.applyForceWithdraw();
        vm.warp(block.timestamp + FORCE_WITHDRAW_DELAY);

        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.ForceWithdrawEvent(alice);
        vm.prank(alice);
        vault.forceWithdraw();

        assertEq(tokenA.balanceOf(alice), 0);
        assertEq(alice.balance, 0);
    }

    // ======== settleTransfer (only settle contract) ========

    function test_SettleTransfer() public {
        Settle settle = new Settle(makeAddr("operator"), payable(address(vault)), makeAddr("feeWallet"));
        vault.updateSettleContractAddr(address(settle));
        _depositFor(alice);

        bytes32 settleId = bytes32(uint256(1));
        bytes32 tradeId = bytes32(uint256(2));
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.SettleTransferEvent(alice, bob, address(tokenA), AMOUNT / 2, settleId, tradeId);
        vm.prank(address(settle));
        vault.settleTransfer(address(tokenA), alice, bob, AMOUNT / 2, settleId, tradeId);

        assertEq(vault.getTokenBalance(alice, address(tokenA)), AMOUNT / 2);
        assertEq(vault.getTokenBalance(bob, address(tokenA)), AMOUNT / 2);
    }

    function test_RevertIf_SettleTransfer_NotSettleContract() public {
        vm.prank(alice);
        vm.expectRevert(bytes("invalid caller"));
        vault.settleTransfer(address(tokenA), alice, bob, 1, bytes32(0), bytes32(0));
    }

    function test_RevertIf_SettleTransfer_InsufficientBalance() public {
        Settle settle = new Settle(makeAddr("operator"), payable(address(vault)), makeAddr("feeWallet"));
        vault.updateSettleContractAddr(address(settle));

        vm.prank(address(settle));
        vm.expectRevert(
            abi.encodeWithSelector(Vault.InsufficientBalance.selector, address(tokenA), 1, 0)
        );
        vault.settleTransfer(address(tokenA), alice, bob, 1, bytes32(0), bytes32(0));
    }

    function test_UpdateSettleContractAddr() public {
        address oldAddr = vault.settleContractAddr();
        Settle newSettle = new Settle(makeAddr("operator"), payable(address(vault)), makeAddr("feeWallet"));
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.SettleContractAddrUpdateEvent(address(newSettle), oldAddr);
        vault.updateSettleContractAddr(address(newSettle));
        assertEq(vault.settleContractAddr(), address(newSettle));
    }

    function test_RevertIf_UpdateSettleContractAddr_ZeroAddress() public {
        vm.expectRevert(bytes("invalid address"));
        vault.updateSettleContractAddr(address(0));
    }

    function test_RevertIf_UpdateSettleContractAddr_NotOwner() public {
        vm.prank(alice);
        vm.expectRevert(abi.encodeWithSelector(Ownable.OwnableUnauthorizedAccount.selector, alice));
        vault.updateSettleContractAddr(alice);
    }

    // ======== reentrancy ========

    function test_ReentrancyGuard_BlocksSettleTransferDuringNativeWithdraw() public {
        ReenterAttacker attacker = new ReenterAttacker(vault);
        attacker.depositNative{value: AMOUNT}(AMOUNT);
        assertEq(vault.getTokenBalance(address(attacker), address(0)), AMOUNT);

        vault.withdrawByAdmin(address(attacker), address(0), AMOUNT);

        assertFalse(attacker.reentered());
        assertTrue(attacker.guardBlocked());
        assertEq(address(attacker).balance, AMOUNT);
        assertEq(vault.getTokenBalance(address(attacker), address(0)), 0);
    }
}
