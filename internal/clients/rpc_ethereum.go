package clients

import (
	"log"
	"os"
	"sync"

	"github.com/ethereum/go-ethereum/ethclient"
)

var (
	ethClientInstance *ethclient.Client
	ethOnce           sync.Once
)

// Returns a singleton Ethereum client instance
func GetEthClient() *ethclient.Client {
	ethOnce.Do(func() {
		var err error
		ethClientInstance, err = ethclient.Dial(os.Getenv("WSS_URL"))
		if err != nil {
			log.Fatalf("Failed to connect to wss node: %v", err)
		}
	})
	return ethClientInstance
}

func ResetConnection() *ethclient.Client {
	var err error
	ethClientInstance, err = ethclient.Dial(os.Getenv("WSS_URL"))
	if err != nil {
		log.Fatalf("Failed to connect to wss node: %v", err)
	}

	return ethClientInstance
}
