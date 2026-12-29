package graph

// Edge represents a directed dependency relationship between two graph nodes.
type Edge struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Type   string `json:"type"` // e.g., "import", "package", "reexport"
	Weight int    `json:"weight"`
}

// Graph represents a directed dependency graph with deduplicated edges.
type Graph struct {
	Nodes   map[string]*Node
	Edges   []Edge
	edgeSet map[string]struct{}
}

type Node struct {
	ID           string
	Dependencies []*Node
	Dependents   []*Node
}

func NewGraph() *Graph {
	return &Graph{
		Nodes:   make(map[string]*Node),
		Edges:   make([]Edge, 0),
		edgeSet: make(map[string]struct{}),
	}
}

// EnsureNode creates a node if it does not already exist.
func (g *Graph) EnsureNode(id string) *Node {
	if n, exists := g.Nodes[id]; exists {
		return n
	}
	n := &Node{ID: id}
	g.Nodes[id] = n
	return n
}

// AddEdge inserts a directed edge idempotently (deduplicated by from->to).
func (g *Graph) AddEdge(from, to, edgeType string, weight int) {
	if g.edgeSet == nil {
		g.edgeSet = make(map[string]struct{})
	}
	fromNode := g.EnsureNode(from)
	toNode := g.EnsureNode(to)

	id := from + "->" + to
	if _, exists := g.edgeSet[id]; exists {
		return
	}
	g.edgeSet[id] = struct{}{}

	fromNode.Dependencies = append(fromNode.Dependencies, toNode)
	toNode.Dependents = append(toNode.Dependents, fromNode)

	g.Edges = append(g.Edges, Edge{
		ID:     id,
		From:   from,
		To:     to,
		Type:   edgeType,
		Weight: weight,
	})
}
