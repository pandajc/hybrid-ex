// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.20;

import {Test} from "forge-std/Test.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {Vault} from "../src/Vault.sol";
import {Settle} from "../src/Settle.sol";
import {ERC20Mock} from "./mocks/ERC20Mock.sol";

/// @dev 重入攻击者:收到 NATIVE 转账时尝试重入 settleTransfer,应被 ReentrancyGuard 拦截。
/// withdrawByAdmin 需要用户签名,测试用 vm.etch 把本合约运行时代码注入到有私钥的
/// EOA 地址上(签名可达),并用 vm.store 补上 vault 存储槽(etch 只拷贝代码不拷存储)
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

    address internal alice;
    uint256 internal aliceKey;
    address internal bob;

    uint256 internal constant AMOUNT = 100 ether;
    uint256 internal constant FORCE_WITHDRAW_DELAY = 3 * 24 * 3600;
    bytes32 internal constant WITHDRAW_ID = 0x0000000000000000000000000000000000000000000000000000000000000001;

    function setUp() public {
        (alice, aliceKey) = makeAddrAndKey("alice");
        bob = makeAddr("bob");
        vault = new Vault(); // owner = address(this)
        tokenA = new ERC20Mock();
        tokenB = new ERC20Mock();
        vault.addToken(address(tokenA));
        vault.addToken(address(tokenB));
        vault.addToken(address(0)); // NATIVE
    }

    // ======== withdrawByAdmin EIP-712 helpers ========

    /// 与 Vault.sol EIP712("Vault","1.0") 域 + WITHDRAW_TYPEHASH 一致的 digest 手算
    function _withdrawDigest(address user, address token, uint256 amount,
        bytes32 withdrawId, uint256 expireAt) internal view returns (bytes32) {
        bytes32 domainSeparator = keccak256(abi.encode(
            keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"),
            keccak256(bytes("Vault")),
            keccak256(bytes("1.0")),
            block.chainid,
            address(vault)
        ));
        bytes32 structHash = keccak256(abi.encode(
            vault.WITHDRAW_TYPEHASH(), user, token, amount, withdrawId, expireAt
        ));
        return keccak256(abi.encodePacked("\x19\x01", domainSeparator, structHash));
    }

    function _signWithdraw(uint256 key, address user, address token, uint256 amount,
        bytes32 withdrawId, uint256 expireAt) internal view returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(key, _withdrawDigest(user, token, amount, withdrawId, expireAt));
        return abi.encodePacked(r, s, v);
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
        bytes memory sig = _signWithdraw(aliceKey, alice, address(tokenA), AMOUNT, WITHDRAW_ID, 0);
        vm.expectEmit(true, true, true, true, address(vault));
        emit Vault.WithdrawByAdminEvent(alice, address(tokenA), AMOUNT, WITHDRAW_ID);
        vault.withdrawByAdmin(alice, address(tokenA), AMOUNT, WITHDRAW_ID, 0, sig);

        assertEq(vault.getTokenBalance(alice, address(tokenA)), 0);
        assertEq(tokenA.balanceOf(alice), AMOUNT);
        assertTrue(vault.isWithdrawIdUsed(alice, WITHDRAW_ID));
    }

    function test_WithdrawByAdmin_Native() public {
        _depositFor(alice);
        bytes memory sig = _signWithdraw(aliceKey, alice, address(0), AMOUNT, WITHDRAW_ID, 0);
        vault.withdrawByAdmin(alice, address(0), AMOUNT, WITHDRAW_ID, 0, sig);

        assertEq(vault.getTokenBalance(alice, address(0)), 0);
        assertEq(alice.balance, AMOUNT);
        assertEq(address(vault).balance, 0);
    }

    function test_RevertIf_WithdrawByAdmin_DuplicatedId() public {
        _depositFor(alice);
        uint256 amount = AMOUNT / 2;
        bytes memory sig = _signWithdraw(aliceKey, alice, address(tokenA), amount, WITHDRAW_ID, 0);
        vault.withdrawByAdmin(alice, address(tokenA), amount, WITHDRAW_ID, 0, sig);

        // 同一 withdrawId 第二次提现（签名有效）也被拒绝：链上按单号防重
        vm.expectRevert(Vault.DuplicatedWithdrawId.selector);
        vault.withdrawByAdmin(alice, address(tokenA), amount, WITHDRAW_ID, 0, sig);
    }

    function test_RevertIf_WithdrawByAdmin_Expired() public {
        _depositFor(alice);
        uint256 expireAt = block.timestamp + 100;
        bytes memory sig = _signWithdraw(aliceKey, alice, address(tokenA), AMOUNT, WITHDRAW_ID, expireAt);
        vm.warp(expireAt + 1);
        vm.expectRevert(Vault.ExpiredWithdraw.selector);
        vault.withdrawByAdmin(alice, address(tokenA), AMOUNT, WITHDRAW_ID, expireAt, sig);

        // 过期前提交成功（expireAt 边界：等号允许）
        vm.warp(expireAt);
        vault.withdrawByAdmin(alice, address(tokenA), AMOUNT, WITHDRAW_ID, expireAt, sig);
    }

    function test_RevertIf_WithdrawByAdmin_InvalidSignature() public {
        _depositFor(alice);
        // bob 的签名 recover != user（alice）：用户签名缺失/被伪造即拒绝
        uint256 bobKey;
        (, bobKey) = makeAddrAndKey("bobSigner");
        bytes memory sig = _signWithdraw(bobKey, alice, address(tokenA), AMOUNT, WITHDRAW_ID, 0);
        vm.expectRevert(Vault.InvalidWithdrawSignature.selector);
        vault.withdrawByAdmin(alice, address(tokenA), AMOUNT, WITHDRAW_ID, 0, sig);

        // 金额被篡改（签名对应 AMOUNT，请求 1 wei）：digest 不匹配，同样拒绝
        bytes memory sig2 = _signWithdraw(aliceKey, alice, address(tokenA), AMOUNT, WITHDRAW_ID, 0);
        vm.expectRevert(Vault.InvalidWithdrawSignature.selector);
        vault.withdrawByAdmin(alice, address(tokenA), 1, WITHDRAW_ID, 0, sig2);
    }

    function test_RevertIf_WithdrawByAdmin_NotOwner() public {
        vm.prank(alice);
        vm.expectRevert(abi.encodeWithSelector(Ownable.OwnableUnauthorizedAccount.selector, alice));
        vault.withdrawByAdmin(alice, address(tokenA), 1, WITHDRAW_ID, 0, "");
    }

    function test_RevertIf_WithdrawByAdmin_UnsupportedToken() public {
        ERC20Mock unsupported = new ERC20Mock();
        vm.expectRevert(Vault.NotSupportedToken.selector);
        vault.withdrawByAdmin(alice, address(unsupported), 1, WITHDRAW_ID, 0, "");
    }

    function test_RevertIf_WithdrawByAdmin_ZeroAmount() public {
        vm.expectRevert(bytes("invalid amount"));
        vault.withdrawByAdmin(alice, address(tokenA), 0, WITHDRAW_ID, 0, "");
    }

    function test_RevertIf_WithdrawByAdmin_InsufficientBalance() public {
        bytes memory sig = _signWithdraw(aliceKey, alice, address(tokenA), AMOUNT, WITHDRAW_ID, 0);
        vm.expectRevert(
            abi.encodeWithSelector(Vault.InsufficientBalance.selector, address(tokenA), AMOUNT, 0)
        );
        vault.withdrawByAdmin(alice, address(tokenA), AMOUNT, WITHDRAW_ID, 0, sig);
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
        // 错误带 tradeId/from：链下据此定位问题成交并从批次剥离
        vm.expectRevert(
            abi.encodeWithSelector(Vault.SettleInsufficientBalance.selector, bytes32(0), alice)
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
        (address attacker, uint256 attackerKey) = makeAddrAndKey("attacker");
        // 先部署一次性实例取运行时代码，etch 到有私钥的地址（withdrawByAdmin 验签需要）
        ReenterAttacker impl = new ReenterAttacker(vault);
        vm.etch(attacker, address(impl).code);
        // etch 只拷代码不拷存储：补 vault 引用（slot 0）
        vm.store(attacker, bytes32(uint256(0)), bytes32(uint256(uint160(address(vault)))));

        ReenterAttacker(payable(attacker)).depositNative{value: AMOUNT}(AMOUNT);
        assertEq(vault.getTokenBalance(attacker, address(0)), AMOUNT);

        bytes memory sig = _signWithdraw(attackerKey, attacker, address(0), AMOUNT, WITHDRAW_ID, 0);
        vault.withdrawByAdmin(attacker, address(0), AMOUNT, WITHDRAW_ID, 0, sig);

        assertFalse(ReenterAttacker(payable(attacker)).reentered());
        assertTrue(ReenterAttacker(payable(attacker)).guardBlocked());
        assertEq(attacker.balance, AMOUNT);
        assertEq(vault.getTokenBalance(attacker, address(0)), 0);
    }
}
