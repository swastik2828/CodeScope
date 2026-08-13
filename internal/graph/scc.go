package graph

import "math"

// tarjanNode holds state for Tarjan's Strongly Connected Components algorithm
type tarjanNode struct {
	index   int
	lowlink int
	onStack bool
}

// DetectCycles finds all circular dependencies (SCCs with size > 1)
func (g *Graph) DetectCycles() [][]string {
	var index int
	var stack []string
	state := make(map[string]*tarjanNode)
	var cycles [][]string

	var strongconnect func(nodeID string)
	strongconnect = func(nodeID string) {
		state[nodeID] = &tarjanNode{
			index:   index,
			lowlink: index,
			onStack: true,
		}
		index++
		stack = append(stack, nodeID)

		for _, dep := range g.Nodes[nodeID].Dependencies {
			depID := dep.ID
			if state[depID] == nil {
				strongconnect(depID)
				state[nodeID].lowlink = int(math.Min(float64(state[nodeID].lowlink), float64(state[depID].lowlink)))
			} else if state[depID].onStack {
				state[nodeID].lowlink = int(math.Min(float64(state[nodeID].lowlink), float64(state[depID].index)))
			}
		}

		if state[nodeID].lowlink == state[nodeID].index {
			var scc []string
			for {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				state[top].onStack = false
				scc = append(scc, top)
				if top == nodeID {
					break
				}
			}
			// Only components with >1 node are considered structural cycles
			if len(scc) > 1 {
				cycles = append(cycles, scc)
			}
		}
	}

	for id := range g.Nodes {
		if state[id] == nil {
			strongconnect(id)
		}
	}

	return cycles
}