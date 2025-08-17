// SPDX-License-Identifier: MIT
pragma solidity ^0.8.19;

interface IPool {
    function flashLoanSimple(
        address receiverAddress,
        address asset,
        uint256 amount,
        bytes calldata params,
        uint16 referralCode
    ) external;
}

interface IFlashLoanSimpleReceiver {
    function executeOperation(
        address asset,
        uint256 amount,
        uint256 premium,
        address initiator,
        bytes calldata params
    ) external returns (bool);
}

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

contract AaveV3Flashloan is IFlashLoanSimpleReceiver {
    address public owner;
    IPool public immutable POOL;

    modifier onlyOwner() {
        require(msg.sender == owner, "Not owner");
        _;
    }

    constructor(address poolAddress) {
        owner = msg.sender;
        POOL = IPool(poolAddress);
    }

    struct SwapStep {
        address router;
        address[] path;
        uint minOut;
    }

    function startArbitrage(
        address token,
        uint256 amount,
        SwapStep[] calldata steps,
        uint256 minFinalOut
    ) external onlyOwner {
        bytes memory params = abi.encode(steps, minFinalOut);
        POOL.flashLoanSimple(address(this), token, amount, params, 0);
    }

    function executeOperation(
        address asset,
        uint256 amount,
        uint256 premium,
        address initiator,
        bytes calldata params
    ) external override returns (bool) {
        require(msg.sender == address(POOL), "Untrusted lender");
        require(initiator == address(this), "Unauthorized initiator");

        (SwapStep[] memory steps, uint256 minFinalOut) = abi.decode(params, (SwapStep[], uint256));

        // Execute the arbitrage
        address currentToken = asset;
        uint currentAmount = amount;

        for (uint i = 0; i < steps.length; i++) {
            SwapStep memory step = steps[i];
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

        require(currentAmount >= amount + premium, "Insufficient profit");
        require(currentAmount >= minFinalOut, "Final output too low");

        // Repay the loan by approving the Pool to pull the funds
        require(IERC20(asset).approve(address(POOL), amount + premium), "Approval failed");

        // Transfer profits to owner
        uint profit = IERC20(asset).balanceOf(address(this)) - (amount + premium);
        if (profit > 0) {
            require(IERC20(asset).transfer(owner, profit), "Profit transfer failed");
        }

        return true;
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
