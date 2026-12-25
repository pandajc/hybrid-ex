// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {EIP712} from "@openzeppelin/contracts/utils/cryptography/EIP712.sol";
import {ECDSA} from "@openzeppelin/contracts/utils/cryptography/ECDSA.sol";

import {Vault} from "./Vault.sol";

contract Settle is Ownable, EIP712 {
    address operator;
    address feeWallet;
    Vault public vault;
    // token => balance
    mapping(address => uint256) feeBalances;
    mapping(bytes32 => bool) batchSettles;
    mapping(bytes32 => bool) settledTrades;

    error NoAuthError();
    // 带参错误供链下解析 revert data 定位：批次重复带 batchId、trade 重复带 tradeId
    error DuplicatedBatchError(bytes32 batchId);
    // 该 trade 已在前序批次链上结算
    error DuplicatedTradeError(bytes32 tradeId);
    // 同一批次内出现重复 tradeId（组批 bug，整批回滚告警）
    error DuplicatedBatchTradeError(bytes32 tradeId);

    event BatchSettleEvent(
        bytes32 indexed batchId,
        uint256 count,
        uint256 timestamp
    );

    constructor(address _operator, address payable _vault, address _feeWallet) Ownable(msg.sender) EIP712("Settle", "1.0") {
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

    function batchSettle(SettlementBatch calldata _batch) external {
        address recoveredOperator = _recoverOperatorAddress(_batch,  _batch.operatorSig);
        require(recoveredOperator == operator, "invalid operator signature");

        uint256 count = _batch.trades.length;
        require(count > 0, "no trades");
        bytes32 batchId = _batch.batchId;
        if (batchSettles[batchId]) {
            revert DuplicatedBatchError(batchId);
        }
        Trade[] memory trades = _batch.trades;
        // 先校验全部 tradeId 未结算,避免部分执行后才回滚
        for (uint256 i = 0; i < count; i++) {
            if (settledTrades[trades[i].tradeId]) {
                revert DuplicatedTradeError(trades[i].tradeId);
            }
            // 同一批内也不允许重复 tradeId
            for (uint256 j = 0; j < i; j++) {
                if (trades[i].tradeId == trades[j].tradeId) {
                    revert DuplicatedBatchTradeError(trades[i].tradeId);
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
        // 费用与链下清算同口径：各边从其收到的 token 中扣费（费率定价在链下完成，
        // 合约只执行划转）。maker 买收 base 费记 base、卖收 quote 费记 quote，taker 相反；
        // 收到腿先执行，费用从刚入账的余额中扣，资金有保障
        address makerFeeToken = trade.isBuy ? trade.baseToken : trade.quoteToken;
        address takerFeeToken = trade.isBuy ? trade.quoteToken : trade.baseToken;
        if (trade.makerFee > 0) {
            vault.settleTransfer(makerFeeToken, trade.maker, feeWallet, trade.makerFee, batchId, trade.tradeId);
            feeBalances[makerFeeToken] += trade.makerFee;
        }
        if (trade.takerFee > 0) {
            vault.settleTransfer(takerFeeToken, trade.taker, feeWallet, trade.takerFee, batchId, trade.tradeId);
            feeBalances[takerFeeToken] += trade.takerFee;
        }
        settledTrades[trade.tradeId] = true;
    }

    
    function _recoverOperatorAddress(SettlementBatch calldata _batch, bytes calldata operatorSig) 
        internal view returns (address) {
        bytes32 batchHash = _hashBatch(_batch);
        bytes32 digest = _hashTypedDataV4(batchHash);
        return ECDSA.recover(digest, operatorSig);
    }

    function _hashTrade(Trade calldata trade) internal pure returns (bytes32) {
        return keccak256(
            abi.encode(
                TRADE_TYPEHASH,
                trade.tradeId,
                trade.maker,
                trade.taker,
                trade.baseToken,
                trade.quoteToken,
                trade.baseAmount,
                trade.quoteAmount,
                trade.makerFee,
                trade.takerFee,
                trade.isBuy
            )
        );
    }

    function _hashBatch(SettlementBatch calldata _batch) internal pure returns (bytes32) {
        // Hash all trades
        bytes32[] memory tradeHashes = new bytes32[](_batch.trades.length);
        for (uint256 i = 0; i < _batch.trades.length; i++) {
            tradeHashes[i] = _hashTrade(_batch.trades[i]);
        }
        bytes32 tradesHash = keccak256(abi.encodePacked(tradeHashes));

        return keccak256(
            abi.encode(
                BATCH_TYPEHASH,
                _batch.batchId,
                tradesHash,
                _batch.timestamp
            )
        );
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

    bytes32 public constant TRADE_TYPEHASH =
        keccak256(
            "Trade(bytes32 tradeId,address maker,address taker,address baseToken,address quoteToken,uint256 baseAmount,uint256 quoteAmount,uint256 makerFee,uint256 takerFee,bool isBuy)"
        );


    bytes32 public constant BATCH_TYPEHASH = keccak256("SettlementBatch(bytes32 batchId,bytes32 tradesHash,uint256 timestamp)");

}

// EIP-712：给签名构建“语义骨架”，让钱包读懂业务逻辑
// 它直击核心痛点：当签名对象是复杂结构化数据（如ERC-20授权、NFT批量交易、链上订单）时，原始签名只能处理纯文本或十六进制字符串，用户根本无法理解自己签了什么。EIP-712的革命性在于，它定义了一套 类型化数据的序列化与哈希规范 ，让签名从“签一串乱码”升级为“签一份可读合同”。

// 其核心是三个组件：

// Domain Separator ：包含链ID、；合约地址、版本号等链上环境信息的结构体，确保签名绑定到特定合约和链
// Primary Type ：用户要签名的业务数据结构（如 Order 、 Permit ），需明确定义每个字段的类型（ uint256 、 address 、 string ）和顺序；
// Typed Data ：具体的业务数据实例，如 {maker: "0x...", taker: "0x...", price: 1000} 。
// 整个签名过程分三步：

// 第一步：对Domain Separator进行EIP-712特定哈希（ keccak256(encode(Domain)) ）；
// 第二步：对Primary Type定义进行类型哈希（ keccak256(type_name ++ "(" ++ field_def ++ ")") ）；
// 第三步：将Typed Data按类型定义编码后，与Domain Hash和Type Hash拼接，最终哈希签名。
// 这个设计的威力在于： 钱包可以解析Type Definition，将二进制签名还原为用户可读的字段列表 。比如Uniswap的 Permit 签名，钱包能清晰显示“授权Uniswap Router花费你的USDC，最大额度XXX，有效期至XXXX”。这不再是技术黑箱，而是法律意义上的电子合同。我参与过一个NFT碎片化协议的审计，发现他们最初用 eth_sign 签JSON字符串，用户看到的是 {"tokenIds":[1,2,3],"amounts":[100,200,300]} ，而切换到EIP-712后，钱包直接展示“您正在授权出售NFT #1（100份）、#2（200份）、#3（300份）”，用户确认率提升了47%。这就是语义化带来的信任升级。


