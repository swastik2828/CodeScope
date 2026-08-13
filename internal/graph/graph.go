package graph

import "github.com/swastik2828/CodeScope/internal/model"

// Graph represents a directed dependency graph
type Graph struct {
	Nodes map[string]*Node
	Edges []model.Edge
}

type Node struct {
	ID           string
	Dependencies []*Node
	Dependents   []*Node
}

func NewGraph() *Graph {
	return &Graph{
		Nodes: make(map[string]*Node),
		Edges: make([]model.Edge, 0),
	}
}

func (g *Graph) AddEdge(from, to, edgeType string, weight int) {
	if _, exists := g.Nodes[from]; !exists {
		g.Nodes[from] = &Node{ID: from}
	}
	if _, exists := g.Nodes[to]; !exists {
		g.Nodes[to] = &Node{ID: to}
	}

	g.Nodes[from].Dependencies = append(g.Nodes[from].Dependencies, g.Nodes[to])
	g.Nodes[to].Dependents = append(g.Nodes[to].Dependents, g.Nodes[from])

	g.Edges = append(g.Edges, model.Edge{
		ID:     from + "->" + to,
		From:   from,
		To:     to,
		Type:   edgeType,
		Weight: weight,
	})
}