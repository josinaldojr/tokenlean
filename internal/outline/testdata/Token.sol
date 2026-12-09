// SPDX-License-Identifier: MIT
pragma solidity ^0.8.0;

interface IERC20 {
    function transfer(address to, uint256 v) external returns (bool);
}

contract Token is IERC20 {
    mapping(address => uint256) public balances;
    event Transfer(address indexed from, address indexed to, uint256 v);
    error Insufficient(uint256 have);

    struct Meta {
        string name;
    }

    modifier onlyOwner() {
        require(msg.sender == owner, "no }");
        _;
    }

    constructor(uint256 supply) {
        balances[msg.sender] = supply;
    }

    function transfer(address to, uint256 v) external override returns (bool) {
        balances[to] += v;
        return true;
    }
}
