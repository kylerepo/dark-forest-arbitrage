package services

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"time"

	"github.com/Simone-Convertini/wild-arbitrage/internal/clients"
	"github.com/Simone-Convertini/wild-arbitrage/internal/constants"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

type EthereumReader struct {
	pairChan           *chan GraphMessage
	ethClient          *ethclient.Client
	currentBlockNumber uint64
	lastUpdatedBlock   map[common.Address]uint64 // Pair address -> Last block updated
	filter             *HoneywallFilter
}

type Token struct {
	Address string
}

type GraphMessage struct {
	Ok       bool
	DexCheck bool
	Pair     string
	Token0   Token
	Token1   Token
	Reserve0 *big.Int
	Reserve1 *big.Int
	Dex      string
	GetTime  time.Duration
}

func NewEthereumReader(pairChan *chan GraphMessage, honeyWall *HoneywallFilter) *EthereumReader {
	return &EthereumReader{
		ethClient:          clients.GetEthClient(),
		pairChan:           pairChan,
		currentBlockNumber: 0,
		lastUpdatedBlock:   make(map[common.Address]uint64), // Pair address -> Last block updated
		filter:             honeyWall,
	}
}

func (er *EthereumReader) getPairDataFromHelper(pairAddress common.Address) (
	token0, token1, factory common.Address,
	reserve0, reserve1 *big.Int,
	err error,
) {
	// Load ArbHelperMap ABI
	helperABI := constants.ArbHelperABI // should be parsed ABI JSON

	// Pack input for checkPair
	input, err := helperABI.Pack("checkPair", pairAddress, big.NewInt(1e16), big.NewInt(8))
	if err != nil {
		return
	}

	// Call contract
	helperAddress := common.HexToAddress(constants.ARBHELPER_ADDRESS)
	data, err := er.ethClient.CallContract(context.Background(), ethereum.CallMsg{
		To:   &helperAddress,
		Data: input,
	}, nil)
	if err != nil {
		return
	}

	out, err := helperABI.Unpack("checkPair", data)
	if err != nil {
		return
	}

	m := out[0].(struct {
		Success  bool           "json:\"success\""
		Token0   common.Address "json:\"token0\""
		Token1   common.Address "json:\"token1\""
		Factory  common.Address "json:\"factory\""
		Reserve0 *big.Int       "json:\"reserve0\""
		Reserve1 *big.Int       "json:\"reserve1\""
	})

	if !m.Success {
		err = fmt.Errorf("taxes like Italy")
	}

	token0 = m.Token0
	token1 = m.Token1
	factory = m.Factory
	reserve0 = m.Reserve0
	reserve1 = m.Reserve1

	return
}
func (er *EthereumReader) SubscribePairs() error {

	parsedABI := constants.PairAbi

	// Set up the filter
	query := ethereum.FilterQuery{
		Topics: [][]common.Hash{
			{
				parsedABI.Events["Swap"].ID,
				parsedABI.Events["Mint"].ID,
				parsedABI.Events["Burn"].ID,
				parsedABI.Events["Sync"].ID,
			},
		},
	}

	logs := make(chan types.Log)

	sub, err := er.ethClient.SubscribeFilterLogs(context.Background(), query, logs)
	if err != nil {
		return err
	}

	// Start Routine to read swaps events
	log.Println("[READING SWAPS...]")
	go func() {
		for {
			select {
			case err = <-sub.Err():
				log.Println("[RESET CONNECTION...] Subscription error: ", err)
				pairInfo := GraphMessage{
					Ok: false,
				}
				*er.pairChan <- pairInfo

				time.Sleep(5 * time.Minute)
				er.ethClient = clients.ResetConnection()
				er.SubscribePairs()

				return
			case vLog := <-logs:
				start := time.Now()

				pairAddress := vLog.Address
				if er.filter.IsPairBlackListed(pairAddress.Hex()) {
					continue
				}

				blockNumber := vLog.BlockNumber
				if blockNumber > er.currentBlockNumber {
					// New block detected, reset cache
					er.lastUpdatedBlock = nil
					er.lastUpdatedBlock = make(map[common.Address]uint64)
					er.currentBlockNumber = blockNumber
				}

				// Check if already updated for this pair in current block
				if _, exists := er.lastUpdatedBlock[pairAddress]; exists {
					continue
				}

				t0, t1, f, r0, r1, err := er.getPairDataFromHelper(pairAddress)
				if err != nil {
					continue
				}

				dex := f.String()
				router, err := constants.GetRouterAddressFromFactory(dex)
				if err != nil {
					continue
				}

				// Update cache
				er.lastUpdatedBlock[pairAddress] = blockNumber
				elapsed := time.Until(start)

				pairInfo := GraphMessage{
					Ok:       true,
					DexCheck: true,
					Pair:     pairAddress.Hex(),
					Token0:   Token{Address: t0.Hex()},
					Token1:   Token{Address: t1.Hex()},
					Reserve0: r0,
					Reserve1: r1,
					Dex:      router,
					GetTime:  elapsed,
				}

				*er.pairChan <- pairInfo
			}
		}
	}()

	return nil
}
