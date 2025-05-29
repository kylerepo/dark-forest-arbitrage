package services

import (
	"context"
	"log"
	"sync"

	"github.com/Simone-Convertini/wild-arbitrage/internal/clients"
	"github.com/Simone-Convertini/wild-arbitrage/internal/constants"
	"github.com/bits-and-blooms/bloom/v3"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type HoneywallFilter struct {
	Filter      *bloom.BloomFilter
	txChan      *chan TxRecipt
	graphChan   *chan GraphMessage
	clientEth   *ethclient.Client
	clientMongo *clients.MongoClient
	muFilter    sync.RWMutex
}

func NewHoneywallFilter(inputChan *chan TxRecipt, graphChan *chan GraphMessage) *HoneywallFilter {
	client := clients.GetEthClient()
	clientMongo := clients.NewMongoClient()
	filter := bloom.NewWithEstimates(1_500_000, 0.001)

	service := HoneywallFilter{
		Filter:      filter,
		clientEth:   client,
		txChan:      inputChan,
		graphChan:   graphChan,
		clientMongo: clientMongo,
	}

	service.initFilter()

	return &service
}

func (hf *HoneywallFilter) TxCheckRoutine() {
	for tx := range *hf.txChan {
		// On chain result check
		receipt, err := bind.WaitMined(context.Background(), hf.clientEth, tx.Tx)
		if err != nil {
			log.Println("[CHECK ERR] ", err)
			continue
		}
		if receipt.Status == types.ReceiptStatusSuccessful {
			log.Println("PROFIT MADE!")
			continue
		}

		// Check for Fees
		for i := 0; i < len(tx.arbitrageInfos.Edges); i++ {
			edge := tx.arbitrageInfos.Edges[i]
			res, err := clients.GetHoneyPotCheck(edge.To.Address, edge.Pair)
			if err != nil {
				log.Println("MANUAL CHECK REQUIRED: ", edge.Pair, err)

				// Add pair in Bloom Filter
				hf.muFilter.Lock()
				hf.Filter.Add([]byte(edge.Pair))
				hf.muFilter.Unlock()

				// Remove Pair Edges from Graph
				*hf.graphChan <- GraphMessage{
					Ok:   false,
					Pair: edge.Pair,
				}

				continue
			}

			sellFee := res.HoneypotResponse.SimulationResult.SellTax
			buyFee := res.HoneypotResponse.SimulationResult.BuyTax
			tranFee := res.HoneypotResponse.SimulationResult.TransferTax
			if sellFee > 0 || buyFee > 0 || tranFee > 0 {
				// Add pair in Bloom Filter
				hf.muFilter.Lock()
				hf.Filter.Add([]byte(res.Pair))
				hf.muFilter.Unlock()

				// Remove Pair Edges from Graph
				*hf.graphChan <- GraphMessage{
					Ok:   false,
					Pair: res.Pair,
				}

				// Db record insert
				hf.addToBlackListCollection(res)
			}

			log.Println(res)
		}
	}
}

func (hf *HoneywallFilter) addToBlackListCollection(model *clients.HoneyPotModel) error {
	_, err := hf.clientMongo.GetCollection(constants.PairsBlackListCollection).InsertOne(context.Background(), model)
	if err != nil {
		return err
	}

	return nil
}

func (hf *HoneywallFilter) IsPairBlackListed(pair string) bool {
	hf.muFilter.RLock()
	defer hf.muFilter.RUnlock()

	return hf.Filter.Test([]byte(pair))
}

func (hf *HoneywallFilter) initFilter() {
	hf.muFilter.Lock()
	defer hf.muFilter.Unlock()

	projectStage := bson.D{{Key: "$project", Value: bson.D{{Key: "pair", Value: 1}}}}

	coll := hf.clientMongo.GetCollection(constants.PairsBlackListCollection)
	cursor, err := coll.Aggregate(context.Background(), mongo.Pipeline{projectStage})
	if err != nil {
		panic(err)
	}
	var results []clients.HoneyPotModel
	if err = cursor.All(context.TODO(), &results); err != nil {
		panic(err)
	}

	for _, result := range results {
		hf.Filter.Add([]byte(result.Pair))
	}
}

func (hf *HoneywallFilter) BlackList(pair string) {
	// Add pair in Bloom Filter
	hf.muFilter.Lock()
	hf.Filter.Add([]byte(pair))
	hf.muFilter.Unlock()

	// Db record insert
	hf.addToBlackListCollection(&clients.HoneyPotModel{
		Pair: pair,
	})
}
