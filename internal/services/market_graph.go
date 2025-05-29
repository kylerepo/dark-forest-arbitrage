package services

import (
	"errors"
	"math/big"
	"sync"
	"time"

	"github.com/ALTree/bigfloat"
)

type Edge struct {
	Pair     string
	From     Token
	To       Token
	LogRate  *big.Float
	Reserve0 *big.Int
	Reserve1 *big.Int
	Dex      string
	MinOut   *big.Int
}

type Graph struct {
	nodes         map[string]Token
	Edges         map[string][]*Edge
	pairChan      *chan GraphMessage
	dexCheckChan  *chan DexDexMessage
	subscriptions []*chan time.Duration
	mu            sync.RWMutex
}

func NewGraph(pairChan *chan GraphMessage, dexCheckChan *chan DexDexMessage) *Graph {
	return &Graph{
		nodes:         make(map[string]Token),
		Edges:         make(map[string][]*Edge),
		subscriptions: make([]*chan time.Duration, 0),
		pairChan:      pairChan,
		dexCheckChan:  dexCheckChan,
	}
}

func (g *Graph) UpdateRoutine() {
	for pair := range *g.pairChan {
		if !pair.Ok {
			if len(pair.Pair) > 0 {
				g.RemoveEdgesByPair(pair.Pair)
			} else {
				g.ResetGraph()
			}

			continue
		}

		g.updateEdgeFromPair(pair)

		for _, sub := range g.subscriptions {
			*sub <- pair.GetTime
		}
	}
}

func (g *Graph) addEdge(from, to Token, dex, pair string, reserve0, reserve1 *big.Int) {
	fromKey := from.Address
	toKey := to.Address
	edgeKey := fromKey + "@" + toKey

	g.mu.Lock()
	defer g.mu.Unlock()

	// Add nodes if not exist
	if _, exists := g.nodes[fromKey]; !exists {
		g.nodes[fromKey] = from
	}
	if _, exists := g.nodes[toKey]; !exists {
		g.nodes[toKey] = to
	}

	// Check if edge already exists (same dex), update rate
	for _, e := range g.Edges[edgeKey] {
		if e.Dex == dex {
			e.LogRate = getLogRate(reserve0, reserve1)
			return
		}
	}

	// Otherwise, add new edge
	g.Edges[edgeKey] = append(g.Edges[edgeKey], &Edge{
		Pair:     pair,
		From:     from,
		To:       to,
		LogRate:  getLogRate(reserve0, reserve1),
		Dex:      dex,
		Reserve0: reserve0,
		Reserve1: reserve1,
		MinOut:   big.NewInt(0),
	})
}

func (g *Graph) updateEdge(from, to Token, dex string, reserve0, reserve1 *big.Int) bool {
	fromKey := from.Address
	toKey := to.Address
	edgeKey := fromKey + "@" + toKey

	g.mu.Lock()
	defer g.mu.Unlock()

	edges, exists := g.Edges[edgeKey]
	if !exists {
		return false
	}
	for _, e := range edges {
		if e.Dex == dex {
			e.LogRate = getLogRate(reserve0, reserve1)
			e.Reserve0 = reserve0
			e.Reserve1 = reserve1
			return true
		}
	}
	return false
}

func getLogRate(reserve0, reserve1 *big.Int) *big.Float {
	const prec = 1024
	resIn := new(big.Float).SetPrec(prec).SetInt(reserve0)
	resOut := new(big.Float).SetPrec(prec).SetInt(reserve1)

	// Calcola il rate effettivo
	rate := new(big.Float).SetPrec(prec).Quo(resOut, resIn)
	logRate := bigfloat.Log(rate)

	return logRate.Neg(logRate)
}

// Bellman-Ford algorithm to find arbitrage cycles
func (g *Graph) FindArbitrage(source Token) ([]*Edge, bool) {
	sourceKey := source.Address

	g.mu.RLock()
	defer g.mu.RUnlock()

	distance := make(map[string]*big.Float)
	predecessor := make(map[string]*Edge)

	// 1. Init
	for token := range g.nodes {
		distance[token] = new(big.Float).SetInf(false)
	}
	distance[sourceKey] = new(big.Float).SetFloat64(0)

	// 2. Relax edges V-1 times
	for i := 0; i < len(g.nodes)-1; i++ {
		for _, edgeList := range g.Edges {
			for _, e := range edgeList {
				from := e.From.Address
				to := e.To.Address

				if !distance[from].IsInf() && new(big.Float).Add(distance[from], e.LogRate).Cmp(distance[to]) < 0 {
					distance[to].Add(distance[from], e.LogRate)
					predecessor[to] = e
				}
			}
		}
	}

	// 3. Negative cycle detection
	var cycleStartToken string
	for _, edgeList := range g.Edges {
		for _, e := range edgeList {
			from := e.From.Address
			to := e.To.Address
			if !distance[from].IsInf() && new(big.Float).Add(distance[from], e.LogRate).Cmp(distance[to]) < 0 {
				cycleStartToken = to
				break
			}
		}
		if cycleStartToken != "" {
			break
		}
	}

	if cycleStartToken == "" {
		return nil, false // Nessun arbitraggio
	}

	// 4. detect first cycle node
	visited := make(map[string]bool)
	current := cycleStartToken
	for !visited[current] {
		visited[current] = true
		edge := predecessor[current]
		if edge == nil {
			return nil, false // missing edge
		}
		current = edge.From.Address
	}

	// 5. Complete cycle
	cycleStart := current
	cycle := []*Edge{}
	for {
		edge := predecessor[current]
		if edge == nil {
			return nil, false // missing edge
		}
		cycle = append(cycle, edge)
		current = edge.From.Address
		if current == cycleStart {
			break
		}
	}

	// 6. Invert cycle
	for i, j := 0, len(cycle)-1; i < j; i, j = i+1, j-1 {
		cycle[i], cycle[j] = cycle[j], cycle[i]
	}

	return cycle, true
}

func (g *Graph) updateEdgeFromPair(pair GraphMessage) error {
	// Check Reserves > 0
	if pair.Reserve0.Cmp(big.NewInt(0)) == 0 || pair.Reserve1.Cmp(big.NewInt(0)) == 0 {
		return errors.New("invalid reserves")
	}

	token0 := pair.Token0
	token1 := pair.Token1
	routerId := pair.Dex

	// Edge: token0 -> token1
	updated := g.updateEdge(token0, token1, routerId, pair.Reserve0, pair.Reserve1)
	if !updated {
		g.addEdge(token0, token1, routerId, pair.Pair, pair.Reserve0, pair.Reserve1)

		if pair.DexCheck {
			*g.dexCheckChan <- DexDexMessage{
				Token0: token0.Address,
				Token1: token1.Address,
				Router: routerId,
			}
		}
	}

	// Edge: token1 -> token0
	updated = g.updateEdge(token1, token0, routerId, pair.Reserve1, pair.Reserve0)
	if !updated {
		g.addEdge(token1, token0, routerId, pair.Pair, pair.Reserve1, pair.Reserve0)
	}

	return nil
}

func (g *Graph) RemoveEdgesByPair(pairId string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	for key, edgeList := range g.Edges {
		// Filter Out pairs
		newEdges := []*Edge{}
		for _, e := range edgeList {
			if e.Pair != pairId {
				newEdges = append(newEdges, e)
			}
		}

		if len(newEdges) == 0 {
			delete(g.Edges, key)
		} else {
			g.Edges[key] = newEdges
		}
	}
}

func (g *Graph) SubscribeToUpdate() *chan time.Duration {
	updateChan := make(chan time.Duration)
	g.subscriptions = append(g.subscriptions, &updateChan)

	return &updateChan
}

func (g *Graph) ResetGraph() {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.nodes = make(map[string]Token)
	g.Edges = make(map[string][]*Edge)
}
