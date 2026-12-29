package graph

import "sort"

// SortedNodeIDs returns all node IDs in deterministic ascending order.
func (g *Graph) SortedNodeIDs() []string {
	ids := make([]string, 0, len(g.Nodes))
	for id := range g.Nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// FanIn returns the number of incoming edges to nodeID.
func (g *Graph) FanIn(nodeID string) int {
	n, ok := g.Nodes[nodeID]
	if !ok {
		return 0
	}
	return len(n.Dependents)
}

// FanOut returns the number of outgoing edges from nodeID.
func (g *Graph) FanOut(nodeID string) int {
	n, ok := g.Nodes[nodeID]
	if !ok {
		return 0
	}
	return len(n.Dependencies)
}

// ReachabilityMetrics holds per-node transitive dependency count and BFS depth
// computed in bulk using reusable integer adjacency lists and generation-stamped
// visited slices (eliminating per-node map allocations).
type ReachabilityMetrics struct {
	Transitive map[string]int
	Depth      map[string]int
	MaxDepth   int
}

// ComputeAllReachability computes bounded transitive dependency counts and BFS
// depths for all nodes in sorted order with minimal allocations.
func (g *Graph) ComputeAllReachability(maxDepth, maxTransitive int) ReachabilityMetrics {
	ids := g.SortedNodeIDs()
	n := len(ids)
	res := ReachabilityMetrics{
		Transitive: make(map[string]int, n),
		Depth:      make(map[string]int, n),
	}
	if n == 0 {
		return res
	}

	idToIdx := make(map[string]int, n)
	for i, id := range ids {
		idToIdx[id] = i
	}
	adj := make([][]int, n)
	for i, id := range ids {
		node := g.Nodes[id]
		if len(node.Dependencies) == 0 {
			continue
		}
		deps := make([]int, 0, len(node.Dependencies))
		for _, d := range node.Dependencies {
			if j, ok := idToIdx[d.ID]; ok {
				deps = append(deps, j)
			}
		}
		adj[i] = deps
	}

	seen := make([]uint32, n)
	var gen uint32
	queue := make([]int, 0, n)
	depths := make([]int, 0, n)

	// Cap transitive BFS budget automatically for very large graphs to keep O(V * budget).
	effTrans := maxTransitive
	if effTrans <= 0 {
		effTrans = 5000
	}
	if n > 250 && effTrans > 250 {
		effTrans = 250
	}

	for start := 0; start < n; start++ {
		if len(adj[start]) == 0 {
			res.Transitive[ids[start]] = 0
			res.Depth[ids[start]] = 0
			continue
		}
		gen++
		if gen == 0 {
			clear(seen)
			gen = 1
		}
		queue = queue[:0]
		depths = depths[:0]

		seen[start] = gen
		queue = append(queue, start)
		depths = append(depths, 0)
		count := 0
		deepest := 0

		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			cd := depths[head]
			if cd > deepest {
				deepest = cd
			}
			// Continue expanding while either depth or transitive budget remains.
			needDepth := maxDepth <= 0 || cd < maxDepth
			needTrans := count < effTrans
			if !needDepth && !needTrans {
				continue
			}
			for _, nxt := range adj[cur] {
				if seen[nxt] == gen {
					continue
				}
				seen[nxt] = gen
				if needTrans {
					count++
				}
				if needDepth || count < effTrans {
					queue = append(queue, nxt)
					depths = append(depths, cd+1)
				}
			}
		}

		res.Transitive[ids[start]] = count
		d := deepest
		if maxDepth > 0 && d > maxDepth {
			d = maxDepth
		}
		res.Depth[ids[start]] = d
		if d > res.MaxDepth {
			res.MaxDepth = d
		}
	}

	return res
}

// TransitiveDependencies returns the count of reachable nodes from start (excluding start itself),
// capped by maxNodes when maxNodes > 0. Uses BFS: O(min(V, maxNodes) + E).
func (g *Graph) TransitiveDependencies(start string, maxNodes int) int {
	if _, ok := g.Nodes[start]; !ok {
		return 0
	}
	visited := map[string]bool{start: true}
	queue := []string{start}
	count := 0

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, dep := range g.Nodes[cur].Dependencies {
			if visited[dep.ID] {
				continue
			}
			visited[dep.ID] = true
			count++
			if maxNodes > 0 && count >= maxNodes {
				return count
			}
			queue = append(queue, dep.ID)
		}
	}
	return count
}

// DependencyDepth computes the maximum shortest-path distance from start to any reachable node.
// Uses BFS: O(V + E). Avoids exponential DFS on cyclic or diamond graphs.
func (g *Graph) DependencyDepth(start string, maxDepth int) int {
	if _, ok := g.Nodes[start]; !ok {
		return 0
	}
	type item struct {
		id    string
		depth int
	}
	visited := map[string]bool{start: true}
	queue := []item{{id: start, depth: 0}}
	deepest := 0

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth > deepest {
			deepest = cur.depth
		}
		if maxDepth > 0 && cur.depth >= maxDepth {
			continue
		}
		for _, d := range g.Nodes[cur.id].Dependencies {
			if !visited[d.ID] {
				visited[d.ID] = true
				queue = append(queue, item{id: d.ID, depth: cur.depth + 1})
			}
		}
	}
	return deepest
}

// RepresentativeChains returns up to maxChains deterministic dependency paths starting from
// root nodes (zero fan-in first, then highest fan-out) using bounded greedy traversal.
// Never enumerates all paths in large graphs.
func (g *Graph) RepresentativeChains(maxChains, maxDepth int) [][]string {
	if maxChains <= 0 {
		maxChains = 10
	}
	if maxDepth <= 0 {
		maxDepth = 8
	}

	ids := g.SortedNodeIDs()
	if len(ids) == 0 {
		return nil
	}

	starts := make([]string, 0, len(ids))
	for _, id := range ids {
		if g.FanOut(id) > 0 {
			starts = append(starts, id)
		}
	}
	sort.Slice(starts, func(i, j int) bool {
		fi, fj := g.FanIn(starts[i]), g.FanIn(starts[j])
		if (fi == 0) != (fj == 0) {
			return fi == 0
		}
		oi, oj := g.FanOut(starts[i]), g.FanOut(starts[j])
		if oi != oj {
			return oi > oj
		}
		return starts[i] < starts[j]
	})

	var chains [][]string
	seenSig := make(map[string]struct{})

	for _, root := range starts {
		if len(chains) >= maxChains {
			break
		}
		path := []string{root}
		inPath := map[string]bool{root: true}
		cur := root
		for len(path) <= maxDepth {
			node := g.Nodes[cur]
			if node == nil || len(node.Dependencies) == 0 {
				break
			}
			best := ""
			bestOut := -1
			for _, dep := range node.Dependencies {
				if inPath[dep.ID] {
					continue
				}
				o := g.FanOut(dep.ID)
				if best == "" || o > bestOut || (o == bestOut && dep.ID < best) {
					best = dep.ID
					bestOut = o
				}
			}
			if best == "" {
				break
			}
			path = append(path, best)
			inPath[best] = true
			cur = best
		}
		if len(path) >= 2 {
			sig := joinChain(path)
			if _, exists := seenSig[sig]; !exists {
				seenSig[sig] = struct{}{}
				chains = append(chains, path)
			}
		}
	}

	sort.Slice(chains, func(i, j int) bool {
		if len(chains[i]) != len(chains[j]) {
			return len(chains[i]) > len(chains[j])
		}
		return joinChain(chains[i]) < joinChain(chains[j])
	})

	return chains
}

func joinChain(path []string) string {
	out := ""
	for i, s := range path {
		if i > 0 {
			out += "->"
		}
		out += s
	}
	return out
}

// WeaklyConnectedComponents returns undirected connected components in deterministic order.
// Time complexity: O(V + E + V log V).
func (g *Graph) WeaklyConnectedComponents() [][]string {
	ids := g.SortedNodeIDs()
	visited := make(map[string]bool, len(ids))
	var components [][]string

	for _, start := range ids {
		if visited[start] {
			continue
		}
		var comp []string
		queue := []string{start}
		visited[start] = true
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			comp = append(comp, cur)
			node := g.Nodes[cur]
			for _, dep := range node.Dependencies {
				if !visited[dep.ID] {
					visited[dep.ID] = true
					queue = append(queue, dep.ID)
				}
			}
			for _, dep := range node.Dependents {
				if !visited[dep.ID] {
					visited[dep.ID] = true
					queue = append(queue, dep.ID)
				}
			}
		}
		sort.Strings(comp)
		components = append(components, comp)
	}

	sort.Slice(components, func(i, j int) bool {
		if len(components[i]) != len(components[j]) {
			return len(components[i]) > len(components[j])
		}
		return components[i][0] < components[j][0]
	})
	return components
}
