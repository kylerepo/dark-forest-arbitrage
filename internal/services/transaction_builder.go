package services

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/Simone-Convertini/wild-arbitrage/internal/clients"
	"github.com/Simone-Convertini/wild-arbitrage/internal/constants"
	"github.com/Simone-Convertini/wild-arbitrage/internal/utils"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

type TransactionBuilder struct {
	client           *ethclient.Client
	inputChan        *chan ArbitrageInfos
	outputChan       *chan TxRecipt
	Account          *utils.Account
	sentTransactions map[string]time.Time
	mu               sync.Mutex // For Map
}

type SwapStep struct {
	Router common.Address
	Path   []common.Address
	MinOut *big.Int
}

type TxRecipt struct {
	Tx             *types.Transaction
	arbitrageInfos ArbitrageInfos
	SndTime        time.Duration
}

func NewTransactionBuilder(inputChan *chan ArbitrageInfos, outputChan *chan TxRecipt) *TransactionBuilder {
	account, _ := utils.NewAccount()

	return &TransactionBuilder{
		client:           clients.GetEthClient(),
		Account:          account,
		inputChan:        inputChan,
		outputChan:       outputChan,
		sentTransactions: make(map[string]time.Time),
	}
}

func (tb *TransactionBuilder) TransactionRoutine(wg *sync.WaitGroup) {
	defer wg.Done()

	for arbitrageInfo := range *tb.inputChan {
		start := time.Now()

		amountFloat := arbitrageInfo.AmountIn
		amountInt := new(big.Int)
		amountFloat.Int(amountInt)

		var swaps []SwapStep
		for _, edge := range arbitrageInfo.Edges {
			swaps = append(swaps, SwapStep{
				Router: common.HexToAddress(edge.Dex),
				Path:   []common.Address{common.HexToAddress(edge.From.Address), common.HexToAddress(edge.To.Address)},
				MinOut: edge.MinOut,
			})
		}

		inputToken := swaps[0].Path[0]

		// Sent Transactions Check
		hash := hashSwapSteps(swaps)

		tb.mu.Lock()
		lastTime, exists := tb.sentTransactions[hash]
		if exists && time.Since(lastTime) < time.Hour {
			tb.mu.Unlock()
			continue
		}
		tb.sentTransactions[hash] = time.Now()
		tb.mu.Unlock()

		var tx *types.Transaction
		var err error
		if amountInt.Cmp(big.NewInt(1591654616605397)) > 0 {
			tx, err = tb.buildAndSendTransactionFL(inputToken, amountInt, swaps)
		} else {
			tx, err = tb.buildAndSendTransaction(inputToken, amountInt, swaps)
		}

		if err != nil {
			log.Printf("[ERROR SENDING TX] %s", err)
			continue
		}

		*tb.outputChan <- TxRecipt{
			Tx:             tx,
			arbitrageInfos: arbitrageInfo,
			SndTime:        time.Until(start),
		}

		logTx(arbitrageInfo.Edges, arbitrageInfo.AmountIn, inputToken.Hex(), arbitrageInfo.GetTime, arbitrageInfo.CalcTime, time.Until(start))
	}
}

func (tb *TransactionBuilder) buildAndSendTransactionFL(inputToken common.Address, amountIn *big.Int, steps []SwapStep) (*types.Transaction, error) {
	parsedABI := constants.MultidexArbFlAbi

	input, err := parsedABI.Pack("startArbitrage", inputToken, amountIn, steps, amountIn)
	if err != nil {
		return nil, err
	}

	tx, err := tb.Account.SendTx(input, true)
	if err != nil {
		return nil, err
	}

	return tx, nil
}

func (tb *TransactionBuilder) buildAndSendTransaction(inputToken common.Address, amountIn *big.Int, steps []SwapStep) (*types.Transaction, error) {
	parsedABI := constants.MultidexArbAbi

	input, err := parsedABI.Pack("executeArb", inputToken, amountIn, steps, amountIn)
	if err != nil {
		return nil, err
	}

	tx, err := tb.Account.SendTx(input, false)
	if err != nil {
		return nil, err
	}

	return tx, nil
}

func (tb *TransactionBuilder) StartCleanupRoutine(interval time.Duration) {
	for {
		time.Sleep(interval)
		now := time.Now()

		tb.mu.Lock()
		for key, timestamp := range tb.sentTransactions {
			if now.Sub(timestamp) >= time.Hour {
				delete(tb.sentTransactions, key)
			}
		}
		tb.mu.Unlock()

		log.Printf("[RECENT TX CLEANED]")
	}
}

func hashSwapSteps(steps []SwapStep) string {
	var sb strings.Builder
	for _, step := range steps {
		sb.WriteString(step.Router.Hex())
		for _, addr := range step.Path {
			sb.WriteString(addr.Hex())
		}
	}
	hash := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(hash[:])
}

func logTx(edges []*Edge, amount *big.Float, startToken string, getTime, calcTime, sendTime time.Duration) {
	log.Printf("\n[TX SENT %s] %s token to Edges:\n", startToken, amount.String())
	for _, element := range edges {
		log.Printf("|	Edge: %s -> %s dex: %s rate: %.8f\n",
			element.From.Address, element.To.Address, element.Dex, element.LogRate)
	}

	log.Printf("|	[GET] %s", getTime)
	log.Printf("|	[CAL] %s", calcTime)
	log.Printf("|	[SND] %s \n", sendTime)
}
