package main

import (
	"log"
	"sync"
	"time"

	"github.com/Simone-Convertini/wild-arbitrage/internal/constants"
	"github.com/Simone-Convertini/wild-arbitrage/internal/services"
	"github.com/joho/godotenv"
)

func init() {
	err := godotenv.Load("internal/constants/configs/.env")
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	var wg = &sync.WaitGroup{}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	pairs := make(chan services.GraphMessage)
	dexdex := make(chan services.DexDexMessage)
	edges := make(chan services.ArbitrageInfos)
	txs := make(chan services.TxRecipt)
	defer close(pairs)
	defer close(edges)
	defer close(txs)
	defer close(dexdex)

	honeyWall := services.NewHoneywallFilter(&txs, &pairs)
	ethReader := services.NewEthereumReader(&pairs, honeyWall)
	graph := services.NewGraph(&pairs, &dexdex)
	txHandler := services.NewTransactionBuilder(&edges, &txs)
	arbitrageWETH := services.NewArbitrageBuilder(graph, txHandler.Account, constants.WETH_ADDRESS, &edges)
	dexFeeder := services.NewDexFeeder(&pairs, &dexdex)

	// Read
	ethReader.SubscribePairs()
	go graph.UpdateRoutine()
	go dexFeeder.DexCheckRoutine()

	// Arbitrages
	go arbitrageWETH.ArbitrageRoutine(18)

	// Build and Send
	wg.Add(1)
	go txHandler.TransactionRoutine(wg)
	go txHandler.StartCleanupRoutine(1 * time.Hour)

	go honeyWall.TxCheckRoutine()

	log.Print("[START WILD ARBITRAGE]")
	wg.Wait()
}
