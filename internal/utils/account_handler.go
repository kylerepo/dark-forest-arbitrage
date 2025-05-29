package utils

import (
	"context"
	"crypto/ecdsa"
	"math/big"
	"os"
	"sync"
	"time"

	"github.com/Simone-Convertini/wild-arbitrage/internal/clients"
	"github.com/Simone-Convertini/wild-arbitrage/internal/constants"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

type Account struct {
	client     *ethclient.Client
	publicKey  *ecdsa.PublicKey
	privateKey *ecdsa.PrivateKey
	address    common.Address
	nonce      uint64
	gasPrice   *big.Int
	gasLimit   uint64
	chainId    *big.Int
	signer     types.EIP155Signer
	muGas      sync.RWMutex
}

var multiDexAddressFL = common.HexToAddress(constants.MULTIDEXARB_FL_ADDRESS)
var multiDexAddress = common.HexToAddress(constants.MULTIDEXARB_ADDRESS)
var zero = big.NewInt(0)

func NewAccount() (*Account, error) {
	client := clients.GetEthClient()
	ctx := context.Background()

	privateKey, _ := crypto.HexToECDSA(os.Getenv("PRV_KEY"))
	publicKey := privateKey.Public().(*ecdsa.PublicKey)
	address := crypto.PubkeyToAddress(*publicKey)
	nonce, err := client.PendingNonceAt(ctx, address)
	if err != nil {
		return nil, err
	}
	gasPrice, err := client.SuggestGasPrice(context.Background())
	if err != nil {
		return nil, err
	}
	gasLimit := uint64(3000000)
	chainID, err := client.NetworkID(ctx)
	if err != nil {
		return nil, err
	}
	signer := types.NewEIP155Signer(chainID)

	account := Account{
		client:     client,
		publicKey:  publicKey,
		privateKey: privateKey,
		address:    address,
		nonce:      nonce,
		gasPrice:   gasPrice,
		gasLimit:   gasLimit,
		chainId:    chainID,
		signer:     signer,
	}

	go account.startUpdateGasRoutine(15 * time.Second)

	return &account, nil
}

func (a *Account) SendTx(input []byte, useFL bool) (*types.Transaction, error) {

	var address common.Address
	if useFL {
		address = multiDexAddressFL
	} else {
		address = multiDexAddress
	}

	gasPrice := a.GetGasPrice()

	tx := types.NewTransaction(a.nonce, address, zero, a.gasLimit, gasPrice, input)

	signedTx, err := types.SignTx(tx, a.signer, a.privateKey)
	if err != nil {
		return nil, err
	}

	err = a.client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		return nil, err
	}

	a.nonce++
	return signedTx, nil
}

func (a *Account) startUpdateGasRoutine(interval time.Duration) {
	for {
		time.Sleep(interval)
		gasPrice, err := a.client.SuggestGasPrice(context.Background())
		if err != nil {
			continue
		}

		a.muGas.Lock()
		a.gasPrice = gasPrice
		a.muGas.Unlock()
	}
}

func (a *Account) GetGasPrice() *big.Int {
	a.muGas.RLock()
	defer a.muGas.RUnlock()

	return a.gasPrice
}
