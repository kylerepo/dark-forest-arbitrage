// SPDX-License-Identifier: MIT
pragma solidity ^0.8.19;

interface IUniswapV2Router {
    function swapExactTokensForTokens(
        uint amountIn,
        uint amountOutMin,
        address[] calldata path,
        address to,
        uint deadline
    ) external returns (uint[] memory amounts);
}

interface IERC20 {
    function approve(address spender, uint value) external returns (bool);
    function transferFrom(address from, address to, uint value) external returns (bool);
    function transfer(address to, uint value) external returns (bool);
    function balanceOf(address account) external view returns (uint);
}

contract MultiDexArb {
    address public owner;

    modifier onlyOwner() {
        require(msg.sender == owner, "Not owner");
        _;
    }

    constructor() {
        owner = msg.sender;
    }

    struct SwapStep {
        address router;
        address[] path;
        uint minOut;
    }

    function executeArb(
        address inputToken,
        uint amountIn,
        SwapStep[] calldata steps,
        uint minFinalOut
    ) external onlyOwner returns (uint finalAmountOut) {
        require(steps.length > 0, "No steps");

        // Transfer tokens from msg.sender to contract
        require(IERC20(inputToken).transferFrom(msg.sender, address(this), amountIn), "Transfer in failed");

        address currentToken = inputToken;
        uint currentAmount = amountIn;

        for (uint i = 0; i < steps.length; i++) {
            SwapStep calldata step = steps[i];
            require(step.path[0] == currentToken, "Path mismatch");

            address outputToken = step.path[step.path.length - 1];

            // Save balance before swap
            uint balanceBefore = IERC20(outputToken).balanceOf(address(this));

            // Safe approve
            require(IERC20(currentToken).approve(step.router, 0), "Reset approve failed");
            require(IERC20(currentToken).approve(step.router, currentAmount), "Approve failed");

            IUniswapV2Router(step.router).swapExactTokensForTokens(
                currentAmount,
                step.minOut,
                step.path,
                address(this),
                block.timestamp
            );

            uint balanceAfter = IERC20(outputToken).balanceOf(address(this));
            uint received = balanceAfter - balanceBefore;

            require(received >= step.minOut, "Slippage too high");

            currentToken = outputToken;
            currentAmount = received;
        }

        require(currentAmount >= minFinalOut, "Final output too low");

        require(IERC20(currentToken).transfer(owner, currentAmount), "Final transfer failed");

        return currentAmount;
    }

    function withdrawToken(address token) external onlyOwner {
        uint bal = IERC20(token).balanceOf(address(this));
        require(bal > 0, "No balance");
        require(IERC20(token).transfer(owner, bal), "Transfer failed");
    }

    function withdrawETH() external onlyOwner {
        uint balance = address(this).balance;
        require(balance > 0, "No ETH");
        (bool success, ) = owner.call{value: balance}("");
        require(success, "ETH transfer failed");
    }

    receive() external payable {}
}