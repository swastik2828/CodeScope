package graph

import "github.com/swastik2828/CodeScope/internal/model"


type Graph struct {
	Nodes map[string]bool
	Edges map[string][]string
}

func NewGraph() *Graph {
	return &Graph{
		Nodes: make(map[string]bool),
		Edges: make(map[string][]string),
	}
}

func (g *Graph) Addnode(node string) {
	g.Nodes[node] = true
}

func (g *Graph) AddEdge(from, to string) {
	g.Nodes[from] = true
	g.Nodes[to] = true
	g.Edges[from] = append(g.Edges[from], to)
}

func (g *Graph) BuildFromFiles(files []*model.ParsedFile, baseModule string) {
	for _, file := range files {
		g.Addnode(file.Package)
		for _, imp := range file.Imports {
			if len(baseModule) > 0 && imp[:len(baseModule)] == baseModule {
				g.AddEdge(file.Package, imp)
			}
		}
	}
}