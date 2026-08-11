package graph

import (
	"fmt"
)

func (g *Graph) DetectCycles() [][]string {
	var  cycles [][]string
	visited := make(map[string]bool)
	recStack := make(map[string]bool)
	var path []string
	
	var dfs func(node string)
	dfs = func(node string) {
		visited[node] = true
		recStack[node] = true
		path = append(path, node)

		for _, neighbor := range g.Edges[node] {
			if !visited[neighbor] {
				dfs(neighbor)
			} else if recStack[neighbor]  {
				cycleIndex := -1
				for i, p := range path {
					if p == neighbor {
						cycleIndex = i 
						break
					}
				}
				if cycleIndex != -1 {
					cycle := make([]string, len(path)-cycleIndex)
					copy(cycle, path[cycleIndex:])
					cycle = append(cycle, neighbor)
					cycles = append(cycles, cycle)
				}
			}
		}
		recStack[node] = false
		path = path[:len(path)-1]
	}

	for node := range g.Nodes {
		if !visited[node] {
			dfs(node)
		}
	}
	return cycles
}

func FormatCycle(cycle []string) string {
	result := ""
	for i, node := range cycle {
		if i > 0 {
			result += "→"
		}
		result += node
	}
	return fmt.Sprintf("⚠ Circular dependency detected: %s", result)
}