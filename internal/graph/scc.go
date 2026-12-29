package graph

import "sort"

// StronglyConnectedComponents returns all SCCs in deterministic sorted order.
// Uses an iterative Tarjan algorithm to avoid Go call-stack overflow on very deep graphs.
// Time complexity: O(V + E + V log V). Space complexity: O(V + E).
func (g *Graph) StronglyConnectedComponents() [][]string {
	ids := g.SortedNodeIDs()
	n := len(ids)
	if n == 0 {
		return nil
	}

	idToIdx := make(map[string]int, n)
	for i, id := range ids {
		idToIdx[id] = i
	}

	adj := make([][]int, n)
	for i, id := range ids {
		node := g.Nodes[id]
		deps := make([]int, 0, len(node.Dependencies))
		for _, dep := range node.Dependencies {
			if j, ok := idToIdx[dep.ID]; ok {
				deps = append(deps, j)
			}
		}
		sort.Ints(deps)
		adj[i] = deps
	}

	index := 0
	indices := make([]int, n)
	lowlink := make([]int, n)
	onStack := make([]bool, n)
	for i := range indices {
		indices[i] = -1
	}

	var tarjanStack []int
	var sccs [][]string

	type frame struct {
		v    int
		next int
	}
	var callStack []frame

	for root := 0; root < n; root++ {
		if indices[root] != -1 {
			continue
		}
		indices[root] = index
		lowlink[root] = index
		index++
		tarjanStack = append(tarjanStack, root)
		onStack[root] = true
		callStack = append(callStack, frame{v: root, next: 0})

		for len(callStack) > 0 {
			f := &callStack[len(callStack)-1]
			v := f.v
			if f.next < len(adj[v]) {
				w := adj[v][f.next]
				f.next++
				if indices[w] == -1 {
					indices[w] = index
					lowlink[w] = index
					index++
					tarjanStack = append(tarjanStack, w)
					onStack[w] = true
					callStack = append(callStack, frame{v: w, next: 0})
				} else if onStack[w] && indices[w] < lowlink[v] {
					lowlink[v] = indices[w]
				}
				continue
			}

			// Post-order return for v.
			callStack = callStack[:len(callStack)-1]
			if len(callStack) > 0 {
				parent := callStack[len(callStack)-1].v
				if lowlink[v] < lowlink[parent] {
					lowlink[parent] = lowlink[v]
				}
			}
			if lowlink[v] == indices[v] {
				var scc []string
				for {
					w := tarjanStack[len(tarjanStack)-1]
					tarjanStack = tarjanStack[:len(tarjanStack)-1]
					onStack[w] = false
					scc = append(scc, ids[w])
					if w == v {
						break
					}
				}
				sort.Strings(scc)
				sccs = append(sccs, scc)
			}
		}
	}

	sort.Slice(sccs, func(i, j int) bool {
		if len(sccs[i]) != len(sccs[j]) {
			return len(sccs[i]) > len(sccs[j])
		}
		return sccs[i][0] < sccs[j][0]
	})

	return sccs
}

// DetectCycles finds all circular dependencies (SCCs with size > 1) in deterministic order.
// Time complexity: O(V + E + V log V).
func (g *Graph) DetectCycles() [][]string {
	sccs := g.StronglyConnectedComponents()
	var cycles [][]string
	for _, scc := range sccs {
		if len(scc) > 1 {
			cycles = append(cycles, scc)
		}
	}
	return cycles
}

// RepresentativeCycle returns a deterministic simple cycle path inside the given SCC node set.
// Uses bounded BFS from the lexicographically smallest node in the component.
// Time complexity: O(V_scc + E_scc).
func (g *Graph) RepresentativeCycle(scc []string) []string {
	if len(scc) < 2 {
		return nil
	}
	sorted := make([]string, len(scc))
	copy(sorted, scc)
	sort.Strings(sorted)

	members := make(map[string]bool, len(sorted))
	for _, id := range sorted {
		members[id] = true
	}

	start := sorted[0]
	parent := make(map[string]string, len(sorted))
	visited := map[string]bool{start: true}
	queue := []string{start}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		node, ok := g.Nodes[cur]
		if !ok {
			continue
		}

		deps := make([]string, 0, len(node.Dependencies))
		for _, d := range node.Dependencies {
			if members[d.ID] && d.ID != cur {
				deps = append(deps, d.ID)
			}
		}
		sort.Strings(deps)

		for _, next := range deps {
			if next == start {
				rev := []string{cur}
				for p := cur; p != start; {
					prev, exists := parent[p]
					if !exists {
						break
					}
					rev = append(rev, prev)
					p = prev
				}
				path := make([]string, 0, len(rev)+1)
				for i := len(rev) - 1; i >= 0; i-- {
					path = append(path, rev[i])
				}
				path = append(path, start)
				return path
			}
			if !visited[next] {
				visited[next] = true
				parent[next] = cur
				queue = append(queue, next)
			}
		}
	}

	out := append([]string(nil), sorted...)
	return append(out, start)
}

// CountInternalEdges counts directed edges where both endpoints are inside scc.
func (g *Graph) CountInternalEdges(scc []string) int {
	members := make(map[string]bool, len(scc))
	for _, id := range scc {
		members[id] = true
	}
	count := 0
	for _, id := range scc {
		node, ok := g.Nodes[id]
		if !ok {
			continue
		}
		seen := make(map[string]bool, len(node.Dependencies))
		for _, dep := range node.Dependencies {
			if members[dep.ID] && dep.ID != id && !seen[dep.ID] {
				seen[dep.ID] = true
				count++
			}
		}
	}
	return count
}
