// SPDX-License-Identifier: Apache-2.0
pragma solidity ^0.8.24;

/// @title RopeEscrow
/// @notice Two climbers on one rope: a payer locks SHRD for a payee. The payer releases it when
/// the work is done; if nothing happens before the deadline, the payer can take it back.
/// @dev Shows native-coin payments, deadlines and the checks-effects-interactions pattern.
contract RopeEscrow {
    enum State { Open, Released, Refunded }

    struct Deal {
        address payer;
        address payee;
        uint128 amount;
        uint64 deadline;
        State state;
    }

    Deal[] public deals;

    event Opened(uint256 indexed id, address indexed payer, address indexed payee, uint256 amount, uint64 deadline);
    event Released(uint256 indexed id);
    event Refunded(uint256 indexed id);

    error NotPayer();
    error NotOpen();
    error TooEarly();
    error BadDeal();
    error TransferFailed();

    /// Lock msg.value for `payee` until `deadline` (a Unix time in the future).
    function open(address payee, uint64 deadline) external payable returns (uint256 id) {
        if (payee == address(0) || msg.value == 0 || deadline <= block.timestamp) revert BadDeal();
        deals.push(Deal(msg.sender, payee, uint128(msg.value), deadline, State.Open));
        id = deals.length - 1;
        emit Opened(id, msg.sender, payee, msg.value, deadline);
    }

    /// The payer pays the payee.
    function release(uint256 id) external {
        Deal storage d = deals[id];
        if (msg.sender != d.payer) revert NotPayer();
        if (d.state != State.Open) revert NotOpen();
        d.state = State.Released;
        emit Released(id);
        _send(d.payee, d.amount);
    }

    /// After the deadline, the payer takes the SHRD back.
    function refund(uint256 id) external {
        Deal storage d = deals[id];
        if (msg.sender != d.payer) revert NotPayer();
        if (d.state != State.Open) revert NotOpen();
        if (block.timestamp < d.deadline) revert TooEarly();
        d.state = State.Refunded;
        emit Refunded(id);
        _send(d.payer, d.amount);
    }

    function count() external view returns (uint256) {
        return deals.length;
    }

    function _send(address to, uint256 amount) private {
        (bool ok, ) = to.call{value: amount}("");
        if (!ok) revert TransferFailed();
    }
}
