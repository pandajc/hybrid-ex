// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {ERC20} from "@openzeppelin/contracts/token/ERC20/ERC20.sol";

/// 本地开发/测试用基础 token,基于 OpenZeppelin ERC20。
/// 初始供应量一次性铸给部署者,由部署者向各测试钱包分发。
/// 仅用于 anvil 等开发环境,勿部署到公共网络。

contract TokenA is ERC20 {
    constructor() ERC20("TokenA", "TOKENA") {
        _mint(msg.sender, 1_000_000_000 * 10 ** decimals());
    }
}

contract TokenB is ERC20 {
    constructor() ERC20("TokenB", "TOKENB") {
        _mint(msg.sender, 1_000_000_000 * 10 ** decimals());
    }
}

contract TokenC is ERC20 {
    constructor() ERC20("TokenC", "TOKENC") {
        _mint(msg.sender, 1_000_000_000 * 10 ** decimals());
    }
}

contract TokenD is ERC20 {
    constructor() ERC20("TokenD", "TOKEND") {
        _mint(msg.sender, 1_000_000_000 * 10 ** decimals());
    }
}
