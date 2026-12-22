// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Test} from "forge-std/Test.sol";

// SettleEip712Test Contract-side EIP-712 encoding cross-verification fixtures: field-by-field
// concatenation identical to Settle.sol _hashTrade/_hashBatch/_hashTypedDataV4, inputs are
// exactly the same as the Go-side typed_data_test testBatch. The digest printed by this test
// is used as the authoritative fixture, solidified into the Go tests.
contract SettleEip712Test is Test {
    struct Trade {
        bytes32 tradeId;
        address maker;
        address taker;
        address baseToken;
        address quoteToken;
        uint256 baseAmount;
        uint256 quoteAmount;
        uint256 makerFee;
        uint256 takerFee;
        bool isBuy;
    }

    bytes32 constant TRADE_TYPEHASH = keccak256(
        "Trade(bytes32 tradeId,address maker,address taker,address baseToken,address quoteToken,uint256 baseAmount,uint256 quoteAmount,uint256 makerFee,uint256 takerFee,bool isBuy)"
    );
    bytes32 constant BATCH_TYPEHASH = keccak256("SettlementBatch(bytes32 batchId,bytes32 tradesHash,uint256 timestamp)");

    // fixed input, identical to Go testBatch()
    bytes32 constant BATCH_ID = 0x0000000000000000000000000000000000000000000000000000000000000001;
    uint256 constant TS = 1700000000;
    uint256 constant CHAIN_ID = 31337;
    address constant SETTLE_ADDR = 0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512;
    uint256 constant OPERATOR_KEY = 0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80;
    address constant OPERATOR_ADDR = 0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266;

    function trades() internal pure returns (Trade[] memory) {
        Trade[] memory ts = new Trade[](2);
        ts[0] = Trade({
            tradeId: bytes32(uint256(1001)),
            maker: 0x1111111111111111111111111111111111111111,
            taker: 0x2222222222222222222222222222222222222222,
            baseToken: 0x3333333333333333333333333333333333333333,
            quoteToken: 0x4444444444444444444444444444444444444444,
            baseAmount: 5000000000,
            quoteAmount: 1234500000000,
            makerFee: 1234500000,
            takerFee: 2469000000,
            isBuy: true
        });
        ts[1] = Trade({
            tradeId: bytes32(uint256(1002)),
            maker: 0x1111111111111111111111111111111111111111,
            taker: 0x5555555555555555555555555555555555555555,
            baseToken: 0x3333333333333333333333333333333333333333,
            quoteToken: 0x4444444444444444444444444444444444444444,
            baseAmount: 7000000000,
            quoteAmount: 1728300000000,
            makerFee: 0,
            takerFee: 0,
            isBuy: false
        });
        return ts;
    }

    function hashTrade(Trade memory t) internal pure returns (bytes32) {
        return keccak256(abi.encode(
            TRADE_TYPEHASH,
            t.tradeId, t.maker, t.taker, t.baseToken, t.quoteToken,
            t.baseAmount, t.quoteAmount, t.makerFee, t.takerFee, t.isBuy
        ));
    }

    function digest() internal pure returns (bytes32) {
        Trade[] memory ts = trades();
        bytes32[] memory hs = new bytes32[](ts.length);
        for (uint256 i = 0; i < ts.length; i++) {
            hs[i] = hashTrade(ts[i]);
        }
        bytes32 tradesHash = keccak256(abi.encodePacked(hs));

        bytes32 domainSeparator = keccak256(abi.encode(
            keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"),
            keccak256(bytes("Settle")),
            keccak256(bytes("1.0")),
            CHAIN_ID,
            SETTLE_ADDR
        ));

        bytes32 structHash = keccak256(abi.encode(BATCH_TYPEHASH, BATCH_ID, tradesHash, TS));
        return keccak256(abi.encodePacked("\x19\x01", domainSeparator, structHash));
    }

    // testDigestFixture prints the authoritative fixture values and sanity-checks
    // recovery with the operator key
    // authoritative digest, mirrored in Go typed_data_test.go contractDigest;
    // if this changes, the Go side fixtures and typed-data definitions must be synced
    bytes32 constant EXPECTED_DIGEST = 0xcfe20ffefc2f289c3bf5eb2ff74f051ee0a2f0e0fcc4d4d46c941923849f95e5;

    function testDigestFixture() public {
        bytes32 d = digest();
        assertEq(d, EXPECTED_DIGEST, "digest fixture changed, resync Go fixtures");
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(OPERATOR_KEY, d);
        assertEq(ecrecover(d, v, r, s), OPERATOR_ADDR, "recover mismatch");
        emit log_named_bytes32("digest", d);
        emit log_named_uint("sig_v", v);
        emit log_named_bytes32("sig_r", r);
        emit log_named_bytes32("sig_s", s);
    }
}
