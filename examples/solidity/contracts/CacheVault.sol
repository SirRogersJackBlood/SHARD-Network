// SPDX-License-Identifier: Apache-2.0
pragma solidity ^0.8.24;

/// @title CacheVault
/// @notice A public time-lock: deposit SHRD and it cannot be withdrawn until its unlock time.
/// @dev The on-chain cousin of Blackfrost caches. This vault is fully public and earns nothing:
/// private caches that back the network and share its rewards are a protocol feature, not a
/// contract. Use this pattern for savings goals, vesting, or commitment devices in your own dapp.
contract CacheVault {
    struct Cache {
        uint128 amount;
        uint64 unlockAt;
        bool withdrawn;
    }

    mapping(address => Cache[]) private caches;

    event Locked(address indexed owner, uint256 indexed id, uint256 amount, uint64 unlockAt);
    event Withdrawn(address indexed owner, uint256 indexed id, uint256 amount);

    error Empty();
    error TooLong();
    error StillLocked(uint64 unlockAt);
    error AlreadyWithdrawn();
    error TransferFailed();

    uint64 public constant MAX_LOCK = 5 * 365 days;

    /// Lock msg.value for `duration` seconds (at most five years).
    function lock(uint64 duration) external payable returns (uint256 id) {
        if (msg.value == 0) revert Empty();
        if (duration > MAX_LOCK) revert TooLong();
        uint64 unlockAt = uint64(block.timestamp) + duration;
        caches[msg.sender].push(Cache(uint128(msg.value), unlockAt, false));
        id = caches[msg.sender].length - 1;
        emit Locked(msg.sender, id, msg.value, unlockAt);
    }

    /// Withdraw a cache once its unlock time has passed.
    function withdraw(uint256 id) external {
        Cache storage c = caches[msg.sender][id];
        if (c.withdrawn) revert AlreadyWithdrawn();
        if (block.timestamp < c.unlockAt) revert StillLocked(c.unlockAt);
        c.withdrawn = true;
        emit Withdrawn(msg.sender, id, c.amount);
        (bool ok, ) = msg.sender.call{value: c.amount}("");
        if (!ok) revert TransferFailed();
    }

    function cachesOf(address owner) external view returns (Cache[] memory) {
        return caches[owner];
    }
}
