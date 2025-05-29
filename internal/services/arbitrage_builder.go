package services

import (
	"errors"
	"log"
	"math"
	"math/big"
	"time"

	"github.com/Simone-Convertini/wild-arbitrage/internal/constants"
	"github.com/Simone-Convertini/wild-arbitrage/internal/utils"
	"github.com/ethereum/go-ethereum/common"
	"gonum.org/v1/gonum/optimize"
)

type ArbitrageBuilderV2 struct {
	graph       *Graph
	account     *utils.Account
	startToken  common.Address
	suscription *chan time.Duration
	outputChan  *chan ArbitrageInfos
	gasPriceWei *big.Int
}

type ArbitrageInfos struct {
	Edges    []*Edge
	AmountIn *big.Float
	GetTime  time.Duration
	CalcTime time.Duration
}

func NewArbitrageBuilder(graph *Graph, account *utils.Account, startToken string, outputChan *chan ArbitrageInfos) *ArbitrageBuilderV2 {
	subscription := graph.SubscribeToUpdate()

	return &ArbitrageBuilderV2{
		graph:       graph,
		account:     account,
		startToken:  common.HexToAddress(startToken),
		suscription: subscription,
		outputChan:  outputChan,
		gasPriceWei: big.NewInt(3378559),
	}
}

func (ab *ArbitrageBuilderV2) ArbitrageRoutine(decimals int) {
	// FL Value
	token := Token{Address: ab.startToken.Hex()}

	for getTime := range *ab.suscription {
		start := time.Now()

		edges, found := ab.graph.FindArbitrage(token)
		log.Println(edges, found)
		if !found {
			continue
		}
		if edges[0].From.Address != token.Address {
			continue
		}
		if len(edges) == 2 && edges[0].Dex == edges[1].Dex {
			continue
		}

		profit, opt, err := ab.calculateProfitabilityWithSlippage(edges, decimals)
		log.Println(profit, opt, err)
		if err != nil {
			continue
		}

		if profit.Cmp(big.NewFloat(0)) <= 0 {
			continue
		}

		infos := ArbitrageInfos{
			Edges:    edges,
			AmountIn: opt,
			GetTime:  getTime,
			CalcTime: time.Until(start),
		}

		*ab.outputChan <- infos
	}
}

func (ab *ArbitrageBuilderV2) calculateProfitabilityWithSlippage(edges []*Edge, decimals int) (*big.Float, *big.Float, error) {
	opt, err := getOptimalAmoutIn(edges, decimals)
	if err != nil {
		return nil, nil, err
	}
	optBig := new(big.Float).SetFloat64(*opt)
	amount := new(big.Float).Set(optBig)

	fee := big.NewFloat(0.997)

	for _, edge := range edges {
		if edge.Reserve0 == nil || edge.Reserve1 == nil ||
			edge.Reserve0.Cmp(big.NewInt(0)) == 0 || edge.Reserve1.Cmp(big.NewInt(0)) == 0 {
			return nil, nil, errors.New("edge has invalid reserves")
		}

		reserveIn := new(big.Float).SetInt(edge.Reserve0)
		reserveOut := new(big.Float).SetInt(edge.Reserve1)

		amountInWithFee := new(big.Float).Mul(amount, fee)
		if amountInWithFee.Cmp(reserveIn) >= 0 {
			return big.NewFloat(-1.0), nil, errors.New("amount exceeds available reserves")
		}

		// "x * y = k"
		numerator := new(big.Float).Mul(reserveOut, amountInWithFee)
		denominator := new(big.Float).Add(reserveIn, amountInWithFee)
		amountOut := new(big.Float).Quo(numerator, denominator)

		amount = amountOut
	}

	profit := new(big.Float).Sub(amount, optBig)
	profit.Sub(profit, ab.EstimateGasCost(len(edges)))
	profit.Sub(profit, new(big.Float).Mul(optBig, big.NewFloat(0.005)))

	normalizedProfit := new(big.Float).Quo(profit, new(big.Float).SetFloat64(math.Pow10(decimals)))
	return normalizedProfit, optBig, nil
}

func getOptimalAmoutIn(edges []*Edge, decimals int) (*float64, error) {
	factor := math.Pow10(decimals)
	intMax, _ := constants.GetRouterReserveFromToken(edges[0].From.Address)

	maxCapital := new(big.Float).Mul(new(big.Float).SetInt64(intMax), big.NewFloat(factor))
	fee := big.NewFloat(0.997)

	problem := optimize.Problem{
		Func: func(x []float64) float64 {
			delta := big.NewFloat(x[0])
			if delta.Cmp(big.NewFloat(0)) < 0 || delta.Cmp(maxCapital) > 0 {
				return math.Inf(1)
			}

			delta_i := new(big.Float).Set(delta)
			for _, edge := range edges {
				effectiveIn := new(big.Float).Mul(delta_i, fee)
				reserveIn := new(big.Float).SetInt(edge.Reserve0)
				reserveOut := new(big.Float).SetInt(edge.Reserve1)

				num := new(big.Float).Mul(reserveOut, effectiveIn)
				denom := new(big.Float).Add(reserveIn, effectiveIn)
				delta_i = new(big.Float).Quo(num, denom)
			}

			profit := new(big.Float).Sub(delta_i, delta)
			result, _ := profit.Float64()
			return -result
		},
	}

	result, err := optimize.Minimize(problem, []float64{1.0}, nil, nil)
	if err != nil {
		return nil, err
	}

	return &result.X[0], nil
}

func (ab *ArbitrageBuilderV2) EstimateGasCost(numSwaps int) *big.Float {
	gasPriceWei := ab.account.GetGasPrice()

	estimatedGasUnits := big.NewInt(21000 + int64(numSwaps)*120000)
	totalGasCost := new(big.Int).Mul(estimatedGasUnits, gasPriceWei)

	return new(big.Float).SetInt(totalGasCost)
}
