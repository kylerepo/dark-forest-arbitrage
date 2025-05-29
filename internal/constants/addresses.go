package constants

import (
	"fmt"
	"strings"
)

const MULTICALL_ADDRESS = "0xcA11bde05977b3631167028862bE2a173976CA11"
const MULTIDEXARB_FL_ADDRESS = "DEPLOY CONTRACT ADDRESS"
const MULTIDEXARB_ADDRESS = "DEPLOY CONTRACT ADDRESS"
const ARBHELPER_ADDRESS = "DEPLOY CONTRACT ADDRESS"
const WETH_ADDRESS = "0x4200000000000000000000000000000000000006"   // 18
const CbBTC_ADDRESS = "0xcbB7C0000aB88B473b1f5aFd9ef808440eed33Bf"  // 8
const WeETH_ADDRESS = "0x04C0599Ae5A44757c0af6F9eC3b93da8976c150A"  // 18
const USDC_ADDRESS = "0x833589fcd6edb6e08f4c7c32d4f71b54bda02913"   // 6
const EURC_ADDRESS = "0x60a3e35cc302bfa44cb288bc5a4f316fdb1adb42"   // 6
const CbETH_ADDRESS = "0x2ae3f1ec7f1f5012cfeab0185bfc7aa3cf0dec22"  // 18
const WstETH_ADDRESS = "0xc1cba3fcea344f92d9239c08c0568f6f2f0ee452" // 18
const USDbC_ADDRESS = "0xd9aAEc86B65D86f6A7B5B1b0c42FFA531710b6CA"  // 6

// Max Reserves:
var maxReserves = map[string]int64{
	"0x4200000000000000000000000000000000000006": 35000,      // WETH
	"0xcbB7C0000aB88B473b1f5aFd9ef808440eed33Bf": 380,        // CbBTC
	"0x04C0599Ae5A44757c0af6F9eC3b93da8976c150A": 0,          // WeETH
	"0x833589fcd6edb6e08f4c7c32d4f71b54bda02913": 70_000_000, // USDC
	"0x60a3e35cc302bfa44cb288bc5a4f316fdb1adb42": 1_000_000,  // EURC
	"0x2ae3f1ec7f1f5012cfeab0185bfc7aa3cf0dec22": 350,        // CbETH
	"0xc1cba3fcea344f92d9239c08c0568f6f2f0ee452": 25000,      // WstETH
	"0xd9aAEc86B65D86f6A7B5B1b0c42FFA531710b6CA": 1_000_000,  // USDbC
}

// Factory -> Router
var routerMap = map[string]string{
	"0x8909Dc15e40173Ff4699343b6eB8132c65e18eC6": "0x4752ba5DBc23f44D87826276BF6Fd6b1C372aD24",  // Uniswap
	"0x02a84c1b3BBD7401a5f7fa98a384EBC70bB5749E": "0x8cFe327CEc66d1C090Dd72bd0FF11d690C33a2Eb",  // PancakeSwap
	"0xFDa619b6d20975be80A10332cD39b9a4b0FAa8BB": "0x327Df1E6de05895d2ab08513aaDD9313Fe505d86 ", // BaseSwap
	"0x71524B4f93c58fcbF659783284E38825f0622859": "0x6BDED42c6DA8FBf0d2bA55B2fa120C5e0c8D7891",  // SushiSwap
	"0x3E84D913803b02A4a7f027165E8cA42C14C0FdE7": "0x8c1A3cF8f83074169FE5D7aD50B978e1cD6b37c7",  // Alien
	// "0xEd8db60aCc29e14bC867a497D94ca6e3CeB5eC04": "0x2F87Bf58D5A9b2eFadE55Cdbd46153a0902be6FA",  // Equalizer
	"0x9A9A171c69cC811dc6B59bB2f9990E34a22Fc971": "0x1b7655aa64b7BD54077dE56B64a0f92BCba05b85", // Gamma
}

func GetRouterAddressFromFactory(factory string) (string, error) {
	router, ok := routerMap[factory]
	if !ok {
		return "", fmt.Errorf("unknown dex: %s", factory)
	}
	return router, nil
}

func GetRouterReserveFromToken(token string) (int64, error) {
	reserve, ok := maxReserves[token]
	if !ok {
		return 0, fmt.Errorf("unknown token: %s", token)
	}
	return reserve, nil
}

func GetAllFactoriesExcludingRouter(targetRouter string) []string {
	excludedFactory := ""
	for factory, router := range routerMap {
		if strings.EqualFold(router, targetRouter) {
			excludedFactory = factory
			break
		}
	}

	var result []string
	for factory := range routerMap {
		if factory != excludedFactory {
			result = append(result, factory)
		}
	}
	return result
}
