// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {Vault} from "./Vault.sol";

contract Settle is Ownable{
    address operator;
    address feeWallet;
    Vault public vault;
    // token => balance
    mapping(address => uint256) feeBalances;
    mapping(bytes32 => bool) batchSettles;
    mapping(bytes32 => bool) settledTrades;

    error NoAuthError();
    error DuplicatedBatchError();
    error DuplicatedTradeError();

    event BatchSettleEvent(
        bytes32 indexed batchId,
        uint256 count,
        uint256 timestamp
    );

    modifier onlyOperator(address _operator) {
        if (operator != _operator) {
            revert NoAuthError();
        }
        _;
    }

    constructor(address _operator, address payable _vault, address _feeWallet) Ownable(msg.sender) {
        require(_feeWallet != address(0), "invalid fee wallet address");
        operator = _operator;
        vault = Vault(_vault);
        feeWallet = _feeWallet;
    }

    function updateOperator(address _newOperator) external onlyOwner {
        require(_newOperator != address(0), "invalid operator address");
        operator = _newOperator;
    }

    function updateFeeWallet(address _newFeeWallet) external onlyOwner {
        require(_newFeeWallet != address(0), "invalid fee wallet address");
        feeWallet = _newFeeWallet;
    }

    function getFeeBalance(address token) external view returns (uint256) {
        return feeBalances[token];
    }

    function batchSettle(SettlementBatch calldata _batch) external onlyOperator(msg.sender) {
        uint256 count = _batch.trades.length;
        require(count > 0, "no trades");
        bytes32 batchId = _batch.batchId;
        if (batchSettles[batchId]) {
            revert DuplicatedBatchError();
        }
        Trade[] memory trades = _batch.trades;
        // 先校验全部 tradeId 未结算,避免部分执行后才回滚
        for (uint256 i = 0; i < count; i++) {
            if (settledTrades[trades[i].tradeId]) {
                revert DuplicatedTradeError();
            }
            // 同一批内也不允许重复 tradeId
            for (uint256 j = 0; j < i; j++) {
                if (trades[i].tradeId == trades[j].tradeId) {
                    revert DuplicatedTradeError();
                }
            }
        }
        for (uint256 i = 0; i < count; i++) {
            _settleOneTrade(batchId, trades[i]);
        }
        batchSettles[batchId] = true;
        emit BatchSettleEvent(batchId, count, _batch.timestamp);
    }

    function _settleOneTrade(bytes32 batchId, Trade memory trade) internal {
        if (trade.isBuy) {
            // buy maker用quote换base from=maker to=taker token=quote
            vault.settleTransfer(trade.quoteToken, trade.maker, trade.taker, trade.quoteAmount, batchId, trade.tradeId);
            // taker 用base换quote
            vault.settleTransfer(trade.baseToken, trade.taker, trade.maker, trade.baseAmount, batchId, trade.tradeId);
        } else {
            // sell maker用base换quote from = maker to = taker token=base
            vault.settleTransfer(trade.baseToken, trade.maker, trade.taker, trade.baseAmount, batchId, trade.tradeId);
            // taker用quote换base
            vault.settleTransfer(trade.quoteToken, trade.taker, trade.maker, trade.quoteAmount, batchId, trade.tradeId);
        }
        if (trade.makerFee > 0) {
            vault.settleTransfer(trade.quoteToken, trade.maker, feeWallet, trade.makerFee, batchId, trade.tradeId);
            feeBalances[trade.quoteToken] += trade.makerFee;
        }
        if (trade.takerFee > 0) {
            vault.settleTransfer(trade.quoteToken, trade.taker, feeWallet, trade.takerFee, batchId, trade.tradeId);
            feeBalances[trade.quoteToken] += trade.takerFee;
        }
        settledTrades[trade.tradeId] = true;
    }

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

    struct SettlementBatch {
        bytes32 batchId;
        Trade[] trades;
        uint256 timestamp;
        bytes operatorSig;
    }
}
