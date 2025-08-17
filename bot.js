import 'dotenv/config';
import { ethers } from 'ethers';
import { AaveV3BNB } from '@bgd-labs/aave-address-book';
import axios from 'axios';

const provider = new ethers.providers.JsonRpcProvider(process.env.BSC_RPC_URL);
const wallet = new ethers.Wallet(process.env.PRIVATE_KEY, provider);

const flashloanContractAddress = 'YOUR_DEPLOYED_CONTRACT_ADDRESS'; // TODO: Replace with deployed contract address
const flashloanContractAbi = [
    {
        "inputs": [
            {
                "internalType": "address",
                "name": "token",
                "type": "address"
            },
            {
                "internalType": "uint256",
                "name": "amount",
                "type": "uint256"
            },
            {
                "components": [
                    {
                        "internalType": "address",
                        "name": "router",
                        "type": "address"
                    },
                    {
                        "internalType": "address[]",
                        "name": "path",
                        "type": "address[]"
                    },
                    {
                        "internalType": "uint256",
                        "name": "minOut",
                        "type": "uint256"
                    }
                ],
                "internalType": "struct AaveV3Flashloan.SwapStep[]",
                "name": "steps",
                "type": "tuple[]"
            },
            {
                "internalType": "uint256",
                "name": "minFinalOut",
                "type": "uint256"
            }
        ],
        "name": "startArbitrage",
        "outputs": [],
        "stateMutability": "nonpayable",
        "type": "function"
    }
];

const flashloanContract = new ethers.Contract(flashloanContractAddress, flashloanContractAbi, wallet);

const WBNB = '0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c';
const BUSD = '0xe9e7CEA3DedcA5984780Bafc599bD69ADd087D56';
const PANCAKE_ROUTER = '0x10ED43C718714eb63d5aA57B78B54704E256024E';

async function getOpenOceanQuote(inToken, outToken, amount) {
    const url = `https://open-api.openocean.finance/v1/cross/quote?inTokenSymbol=${inToken.symbol}&inTokenAddress=${inToken.address}&outTokenSymbol=${outToken.symbol}&outTokenAddress=${outToken.address}&amount=${amount}&gasPrice=5&slippage=1&exChange=openoceanv2&chainId=56`;
    const response = await axios.get(url);
    return response.data.data;
}

async function getParaSwapQuote(inToken, outToken, amount) {
    const url = `https://api.paraswap.io/prices?srcToken=${inToken.address}&srcDecimals=${inToken.decimals}&destToken=${outToken.address}&destDecimals=${outToken.decimals}&amount=${amount}&side=SELL&network=56`;
    const response = await axios.get(url);
    return response.data.priceRoute;
}

function parseParaSwapRoute(priceRoute) {
    const steps = [];
    for (const route of priceRoute.bestRoute) {
        for (const swap of route.swaps) {
            for (const exchange of swap.swapExchanges) {
                // For now, only support simple swaps on Uniswap v2 compatible routers
                if (exchange.data.path.length === 2) {
                    steps.push({
                        router: PANCAKE_ROUTER, // Assuming all simple swaps go through PancakeSwap
                        path: [exchange.data.path[0].tokenIn, exchange.data.path[0].tokenOut],
                        minOut: exchange.destAmount
                    });
                }
            }
        }
    }
    return steps;
}

async function findArbitrageOpportunity(amountIn) {
    const wbnb = { symbol: 'WBNB', address: WBNB, decimals: 18 };
    const busd = { symbol: 'BUSD', address: BUSD, decimals: 18 };

    const amountInWei = ethers.utils.parseUnits(amountIn, wbnb.decimals);

    // 1. WBNB -> BUSD
    const openOceanQuote1 = await getOpenOceanQuote(wbnb, busd, amountIn);
    const paraSwapQuote1 = await getParaSwapQuote(wbnb, busd, amountInWei.toString());

    const busdAmountFromOpenOcean = openOceanQuote1.outAmount;
    const busdAmountFromParaSwap = ethers.utils.formatUnits(paraSwapQuote1.destAmount, busd.decimals);

    // 2. BUSD -> WBNB
    const openOceanQuote2 = await getOpenOceanQuote(busd, wbnb, busdAmountFromOpenOcean);
    const paraSwapQuote2 = await getParaSwapQuote(busd, wbnb, paraSwapQuote1.destAmount);

    const wbnbAmountFromOpenOcean = openOceanQuote2.outAmount;
    const wbnbAmountFromParaSwap = ethers.utils.formatUnits(paraSwapQuote2.destAmount, wbnb.decimals);

    const profitOpenOcean = wbnbAmountFromOpenOcean - amountIn;
    const profitParaSwap = wbnbAmountFromParaSwap - amountIn;

    if (profitOpenOcean > 0 || profitParaSwap > 0) {
        if (profitOpenOcean > profitParaSwap) {
            console.log(`Best opportunity found with Open Ocean: ${profitOpenOcean} WBNB profit`);
            return {
                token: WBNB,
                steps: [
                    { router: PANCAKE_ROUTER, path: [WBNB, BUSD], minOut: openOceanQuote1.outAmount },
                    { router: PANCAKE_ROUTER, path: [BUSD, WBNB], minOut: openOceanQuote2.outAmount }
                ],
                profit: profitOpenOcean,
                aggregator: 'openocean'
            };
        } else {
            console.log(`Best opportunity found with ParaSwap: ${profitParaSwap} WBNB profit`);
            const steps1 = parseParaSwapRoute(paraSwapQuote1);
            const steps2 = parseParaSwapRoute(paraSwapQuote2);
            return {
                token: WBNB,
                steps: [...steps1, ...steps2],
                profit: profitParaSwap,
                aggregator: 'paraswap'
            };
        }
    }

    return null;
}

async function calculateOptimalAmount(opportunity) {
    let bestAmount = 0;
    let maxProfit = 0;

    let low = 0.1;
    let high = 100;

    for (let i = 0; i < 10; i++) { // 10 iterations of binary search
        const mid = (low + high) / 2;
        const opp = await findArbitrageOpportunity(mid.toString());
        if (opp && opp.profit > 0) {
            if (opp.profit > maxProfit) {
                maxProfit = opp.profit;
                bestAmount = mid;
            }
            low = mid;
        } else {
            high = mid;
        }
    }

    return ethers.utils.parseEther(bestAmount.toString());
}


async function main() {
    console.log('Starting bot in discovery-only mode...');
    console.log('Checking for arbitrage opportunities...');

    try {
        const opportunity = await findArbitrageOpportunity('1'); // Check for arbitrage with 1 WBNB

        if (opportunity) {
            console.log('--- ARBITRAGE OPPORTUNITY FOUND ---');
            console.log(`Profit: ${opportunity.profit} WBNB`);
            console.log(`Aggregator: ${opportunity.aggregator}`);
            console.log('Steps:');
            console.log(JSON.stringify(opportunity.steps, null, 2));
            console.log('------------------------------------');
            // The following lines for transaction execution are disabled as requested.
            /*
            const amount = await calculateOptimalAmount(opportunity);

            console.log(`Optimal flashloan amount: ${ethers.utils.formatEther(amount)}`);

            const tx = await flashloanContract.startArbitrage(
                opportunity.token,
                amount,
                opportunity.steps,
                0 // minFinalOut
            );

            console.log('Transaction sent:', tx.hash);
            await tx.wait();
            console.log('Transaction confirmed!');
            */
        } else {
            console.log('No arbitrage opportunity found this time.');
        }
    } catch (error) {
        console.error('An error occurred while checking for opportunities:', error.message);
        if (error.response) {
            console.error('API Response:', error.response.data);
        }
    }
}

main().catch(error => {
    console.error('Error in main execution:', error);
    process.exit(1);
});
