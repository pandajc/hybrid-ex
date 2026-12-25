// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Test} from "forge-std/Test.sol";

// VaultEip712Test Vault 合约侧 EIP-712 编码交叉验证 fixture：与 Vault.sol 的
// withdrawByAdmin/_hashWithdraw/_hashTypedDataV4 逐字段拼接完全一致，输入与
// Go 侧 typed_data_test.testWithdraw 相同。本测试打印的 digest 为权威 fixture，
// 固化到 Go 测试（contractDigest）；改输入或类型定义需同步重算两边
contract VaultEip712Test is Test {
    // fixed input, identical to Go testWithdraw()
    uint256 constant CHAIN_ID = 31337;
    // 固定 fixture 地址（任意值，不依赖真实部署）
    address constant VAULT_ADDR = 0x5FbDB2315678afecb367f032d93F642f64180aa3;
    address constant USER = 0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266;
    address constant TOKEN = 0x1111111111111111111111111111111111111111;
    uint256 constant AMOUNT = 1234500000000;
    bytes32 constant WITHDRAW_ID = 0x0000000000000000000000000000000000000000000000000000000000000064;
    uint256 constant EXPIRE_AT = 1800000000;
    uint256 constant USER_KEY = 0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80;
    address constant USER_ADDR = 0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266;

    bytes32 constant WITHDRAW_TYPEHASH =
        keccak256("Withdraw(address user,address token,uint256 amount,bytes32 withdrawId,uint256 expireAt)");

    function digest() internal pure returns (bytes32) {
        bytes32 domainSeparator = keccak256(abi.encode(
            keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"),
            keccak256(bytes("Vault")),
            keccak256(bytes("1.0")),
            CHAIN_ID,
            VAULT_ADDR
        ));
        bytes32 structHash = keccak256(abi.encode(
            WITHDRAW_TYPEHASH, USER, TOKEN, AMOUNT, WITHDRAW_ID, EXPIRE_AT
        ));
        return keccak256(abi.encodePacked("\x19\x01", domainSeparator, structHash));
    }

    // testDigestFixture prints the authoritative fixture values and sanity-checks
    // recovery with the user key
    // authoritative digest, mirrored in Go typed_data_test.go contractDigest;
    // if this changes, the Go side fixtures and typed-data definitions must be synced
    bytes32 constant EXPECTED_DIGEST = 0x339bb7e3335824859acf908aaa3585e3f8a805a628efca99c6b2e8f1c7ce2a71;

    function testDigestFixture() public {
        bytes32 d = digest();
        assertEq(d, EXPECTED_DIGEST, "digest fixture changed, resync Go fixtures");
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(USER_KEY, d);
        assertEq(ecrecover(d, v, r, s), USER_ADDR, "recover mismatch");
        emit log_named_bytes32("digest", d);
        emit log_named_uint("sig_v", v);
        emit log_named_bytes32("sig_r", r);
        emit log_named_bytes32("sig_s", s);
    }
}
