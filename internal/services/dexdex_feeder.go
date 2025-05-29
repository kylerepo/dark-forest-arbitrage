package services

import (
	"context"
	"fmt"
	"log"
	"math/big"

	"github.com/Simone-Convertini/wild-arbitrage/internal/clients"
	"github.com/Simone-Convertini/wild-arbitrage/internal/constants"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

type DexFeeder struct {
	ethClient    *ethclient.Client
	MessagesChan *chan DexDexMessage
	GraphChan    *chan GraphMessage
}

type DexDexMessage struct {
	Token0 string
	Token1 string
	Router string
}

func NewDexFeeder(pairChan *chan GraphMessage, dexCheckChan *chan DexDexMessage) *DexFeeder {
	return &DexFeeder{
		ethClient:    clients.GetEthClient(),
		MessagesChan: dexCheckChan,
		GraphChan:    pairChan,
	}
}

func (df *DexFeeder) DexCheckRoutine() {
	for message := range *df.MessagesChan {
		df.retrivePairFromOthers(&message)
	}
}

func (df *DexFeeder) retrivePairFromOthers(message *DexDexMessage) {
	facotries := constants.GetAllFactoriesExcludingRouter(message.Router)
	for _, factory := range facotries {
		pair, err := df.getPairAddress(common.HexToAddress(factory), common.HexToAddress(message.Token0), common.HexToAddress(message.Token1))
		log.Println(pair, err)
		if err != nil || pair.Hex() == "0x0000000000000000000000000000000000000000" {
			continue
		}

		t0, t1, f, r0, r1, err := df.getPairDataFromHelper(pair)
		log.Println(t0, t1, f, r0, r1, err)
		if err != nil {
			continue
		}

		dex := f.String()
		router, err := constants.GetRouterAddressFromFactory(dex)
		if err != nil {
			log.Println(err)
			continue
		}
		pairInfo := GraphMessage{
			Ok:       true,
			DexCheck: false,
			Pair:     pair.Hex(),
			Token0:   Token{Address: t0.Hex()},
			Token1:   Token{Address: t1.Hex()},
			Reserve0: r0,
			Reserve1: r1,
			Dex:      router,
			GetTime:  0,
		}

		*df.GraphChan <- pairInfo
	}
}

func (df *DexFeeder) getPairAddress(factoryAddress, token0, token1 common.Address) (common.Address, error) {
	// Load Factory ABI
	factoryABI := constants.UniswapV2FactoryABI

	// Pack the input for getPair
	input, err := factoryABI.Pack("getPair", token0, token1)
	if err != nil {
		return common.Address{}, fmt.Errorf("failed to pack getPair input: %w", err)
	}

	// Prepare the call
	msg := ethereum.CallMsg{
		To:   &factoryAddress,
		Data: input,
	}

	// Make the call
	output, err := df.ethClient.CallContract(context.Background(), msg, nil)
	if err != nil {
		return common.Address{}, fmt.Errorf("call to getPair failed: %w", err)
	}

	// Unpack the result
	results, err := factoryABI.Unpack("getPair", output)
	if err != nil {
		return common.Address{}, fmt.Errorf("failed to unpack getPair output: %w", err)
	}

	// Extract the pair address
	pairAddress := results[0].(common.Address)
	return pairAddress, nil
}

func (df *DexFeeder) getPairDataFromHelper(pairAddress common.Address) (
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
	data, err := df.ethClient.CallContract(context.Background(), ethereum.CallMsg{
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
