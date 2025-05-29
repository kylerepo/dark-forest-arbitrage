package clients

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type SimulationResult struct {
	BuyTax      float64 `json:"buyTax"`
	SellTax     float64 `json:"sellTax"`
	TransferTax float64 `json:"transferTax"`
	BuyGas      string  `json:"buyGas"`
	SellGas     string  `json:"sellGas"`
}

type HoneypotResponse struct {
	Token            TokenInfo        `json:"token"`
	SimulationResult SimulationResult `json:"simulationResult"`
}

type TokenInfo struct {
	Name    string `json:"name"`
	Symbol  string `json:"symbol"`
	Address string `json:"address"`
}

type HoneyPotModel struct {
	HoneypotResponse
	Pair string
}

const hp_url = "https://api.honeypot.is/v2/IsHoneypot"
const chain_id = "8453"

func GetHoneyPotCheck(address, pair string) (*HoneyPotModel, error) {
	req, err := http.NewRequest("GET", hp_url, nil)
	if err != nil {
		return nil, err
	}

	q := req.URL.Query()
	q.Add("address", address)
	q.Add("pair", pair)
	q.Add("chainID", chain_id)
	req.URL.RawQuery = q.Encode()

	// HTTP GET
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("request failed")
	}

	// Decode response
	var result HoneypotResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return &HoneyPotModel{
		HoneypotResponse: result,
		Pair:             pair,
	}, nil
}
