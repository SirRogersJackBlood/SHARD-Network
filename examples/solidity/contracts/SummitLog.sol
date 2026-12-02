// SPDX-License-Identifier: Apache-2.0
pragma solidity ^0.8.24;

/// @title SummitLog
/// @notice A guest book at the summit: anyone can sign it once with a short message.
/// @dev A first contract for the SHARD testnet: storage, events, a mapping and a custom error.
contract SummitLog {
    struct Entry {
        address climber;
        string message;
        uint64 time;
    }

    Entry[] private entries;
    mapping(address => bool) public signed;

    event Signed(address indexed climber, uint256 indexed index, string message);

    error AlreadySigned();
    error MessageLength();

    /// Sign the log once. Messages are 1 to 140 bytes.
    function sign(string calldata message) external {
        if (signed[msg.sender]) revert AlreadySigned();
        uint256 len = bytes(message).length;
        if (len == 0 || len > 140) revert MessageLength();
        signed[msg.sender] = true;
        entries.push(Entry(msg.sender, message, uint64(block.timestamp)));
        emit Signed(msg.sender, entries.length - 1, message);
    }

    function count() external view returns (uint256) {
        return entries.length;
    }

    function entry(uint256 index) external view returns (address climber, string memory message, uint64 time) {
        Entry storage e = entries[index];
        return (e.climber, e.message, e.time);
    }
}
