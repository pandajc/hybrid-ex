// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {EnumerableSet} from "@openzeppelin/contracts/utils/structs/EnumerableSet.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {EIP712} from "@openzeppelin/contracts/utils/cryptography/EIP712.sol";
import {ECDSA} from "@openzeppelin/contracts/utils/cryptography/ECDSA.sol";


contract Vault is Ownable, ReentrancyGuard, EIP712 {
    using EnumerableSet for EnumerableSet.AddressSet;
    using SafeERC20 for IERC20;

    uint256 constant FORCE_WITHDRAW_DELAY_TIME = 3*24*3600;
    address constant ETH_TOKEN_ADDR = address(0);

    mapping(address => mapping(address => uint256))  balances;
    mapping(address => uint256) lastApplyForceWithdrawTime;
    mapping(address => bool) applyForceWithdrawUser;
    // 常规提现单号防重：user => withdrawId => 已提现（交易重发不双提）
    mapping(address => mapping(bytes32 => bool)) withdrawIds;
    address public settleContractAddr;

    EnumerableSet.AddressSet supportTokens;

    error TransferETHError();
    error NotAppliedForceWithdraw();
    error NotReachAllowForceWithdrawTime();
    error DuplicatedForceWithdrawApply();
    error NotSupportedToken();
    error DuplicatedWithdrawId();
    error ExpiredWithdraw();
    error InvalidWithdrawSignature();
    // 提现路径余额不足（withdrawByAdmin；不带成交定位参数）
    error InsufficientBalance(address token, uint256 amount, uint256 balance);
    // settleTransfer 单笔划转余额不足：tradeId 定位问题成交、from 定位不足方，
    // 链下解析 revert data 后从结算批次剥离该笔（其余成交照常结算）
    error SettleInsufficientBalance(bytes32 tradeId, address from);

    event AddTokenEvent(address indexed token);
    event ApplyForceWithdrawEvent(address indexed user);
    event ForceWithdrawEvent(address indexed user);
    event DepositEvent(address indexed user, address indexed token, uint256 amount);
    event WithdrawByAdminEvent(address indexed user, address indexed token, uint256 amount,
        bytes32 indexed withdrawId);
    event SettleTransferEvent(address indexed from, address indexed to, address indexed token,
        uint256 amount, bytes32 settleId, bytes32 tradeId);
    event SettleContractAddrUpdateEvent(address indexed newAddr, address indexed oldAddr);
    
    modifier supportToken(address token) {
        if (!EnumerableSet.contains(supportTokens, token)) {
            revert NotSupportedToken();
        }
        _;
    }

    modifier validAmount(uint256 amount)  {
        require(amount > 0, "invalid amount");
        _;
    }

    modifier validAddress(address addr) {
        require(addr != address(0), "invalid address");
        _;
    }

    modifier onlySettleContract(address caller) {
        require(caller == settleContractAddr, "invalid caller");
        _;
    }

    constructor() Ownable(msg.sender) EIP712("Vault", "1.0") {

    }

    receive() external payable {}
    fallback() external payable {} 

    function deposit(address token, uint256 amount) 
        nonReentrant supportToken(token) validAmount(amount) external payable {
        if (_isNativeToken(token)) {
            require(msg.value == amount, "invalid value");
        } else {
            require(msg.value == 0, "value must be zero");
            IERC20(token).safeTransferFrom(msg.sender, address(this), amount);
        }
        balances[msg.sender][token] += amount;
        emit DepositEvent(msg.sender, token, amount);
    }

    function applyForceWithdraw() external {
        if (applyForceWithdrawUser[msg.sender]) {
            revert DuplicatedForceWithdrawApply();
        }
        lastApplyForceWithdrawTime[msg.sender] = block.timestamp;
        applyForceWithdrawUser[msg.sender]= true;
        emit ApplyForceWithdrawEvent(msg.sender);
    }

    function forceWithdraw() external nonReentrant {
        uint256 lastApplyTime = lastApplyForceWithdrawTime[msg.sender];
        if (!applyForceWithdrawUser[msg.sender]) {
            revert NotAppliedForceWithdraw();
        }
        if (block.timestamp < lastApplyTime + FORCE_WITHDRAW_DELAY_TIME) {
            revert NotReachAllowForceWithdrawTime();
        }
        applyForceWithdrawUser[msg.sender] = false;
        address[] memory tokens = EnumerableSet.values(supportTokens);
        for (uint256 i = 0; i < tokens.length; i++) {
            address token = tokens[i];
            uint256 amount = balances[msg.sender][token];
            if (amount > 0) {
                balances[msg.sender][token] -= amount;
                _transferToken(msg.sender, token, amount);
            }
        }
        emit ForceWithdrawEvent(msg.sender);
    }

    function _isNativeToken(address token) internal pure returns (bool)  {
        return token == ETH_TOKEN_ADDR;
    }

    function _transferToken(address to, address token, uint256 amount) internal {
        if (_isNativeToken(token)) {
            (bool ok, ) = payable(to).call{value: amount}("");
            if(!ok) {
                revert TransferETHError();
            }
        } else {
            IERC20(token).safeTransfer(to, amount);
        }
    }

    function settleTransfer(address token, address from, address to, uint256 amount, 
        bytes32 settleId, bytes32 tradeId) 
        public nonReentrant onlySettleContract(msg.sender) {
        // 转入base quote
        if (balances[from][token] < amount) {
            revert SettleInsufficientBalance(tradeId, from);
        }
        balances[from][token] -= amount;
        balances[to][token] += amount;
        emit SettleTransferEvent(from, to, token, amount, settleId, tradeId);
    }

    function getAllTokens() external view returns (address[] memory) {
        return supportTokens.values();
    }

    function tokenCount() external view returns (uint256) {
        return supportTokens.length();
    }

    function getTokenBalance(address user, address token) external view returns (uint256) {
        return balances[user][token];
    }

    /// 提现单号是否已使用（链上防重映射的只读视图，对账/排查用）
    function isWithdrawIdUsed(address user, bytes32 withdrawId) external view returns (bool) {
        return withdrawIds[user][withdrawId];
    }
    
    // ====== only admin ========
    function addToken(address token) onlyOwner external {
        supportTokens.add(token);
        emit AddTokenEvent(token);
    }

    /// 常规提现（后端代提）：owner 凭用户的 EIP-712 签名代为提现。签名覆盖
    /// 提现单号/收款人/token/金额/过期时间，后端只透传不可篡改；即使 owner 私钥
    /// 泄露，没有用户签名也无法动用户资金。withdrawId 链上防重：交易重发不会双提。
    /// 域参数 EIP712("Vault", "1.0")，与 common/contracts/vault/typed_data.go 一致。
    /// expireAt 为 unix 秒，0 = 永不过期。
    function withdrawByAdmin(address user, address token, uint256 amount,
        bytes32 withdrawId, uint256 expireAt, bytes calldata sig) external
        nonReentrant onlyOwner supportToken(token) validAmount(amount) {
        if (withdrawIds[user][withdrawId]) {
            revert DuplicatedWithdrawId();
        }
        if (expireAt != 0 && block.timestamp > expireAt) {
            revert ExpiredWithdraw();
        }
        bytes32 digest = _hashTypedDataV4(_hashWithdraw(user, token, amount, withdrawId, expireAt));
        if (ECDSA.recover(digest, sig) != user) {
            revert InvalidWithdrawSignature();
        }
        if (balances[user][token] < amount) {
            revert InsufficientBalance(token, amount, balances[user][token]);
        }
        withdrawIds[user][withdrawId] = true;
        balances[user][token] -= amount;
        _transferToken(user, token, amount);
        emit WithdrawByAdminEvent(user, token, amount, withdrawId);
    }

    function _hashWithdraw(address user, address token, uint256 amount,
        bytes32 withdrawId, uint256 expireAt) internal pure returns (bytes32) {
        return keccak256(abi.encode(WITHDRAW_TYPEHASH, user, token, amount, withdrawId, expireAt));
    }

    bytes32 public constant WITHDRAW_TYPEHASH =
        keccak256("Withdraw(address user,address token,uint256 amount,bytes32 withdrawId,uint256 expireAt)");

    function updateSettleContractAddr(address newAddr) external onlyOwner validAddress(newAddr) {
        address oldAddr = settleContractAddr;
        settleContractAddr = newAddr;
        emit SettleContractAddrUpdateEvent(newAddr, oldAddr);
    }

}