package graph

import (
	"reflect"
	"testing"
)

func TestGraphDeduplicationAndDeterministicMetrics(t *testing.T) {
	g := NewGraph()
	g.AddEdge("api", "svc", "import", 1)
	g.AddEdge("api", "svc", "import", 1) // duplicate ignored
	g.AddEdge("svc", "repo", "import", 1)
	g.AddEdge("repo", "db", "import", 1)
	g.AddEdge("isolated", "isolated", "import", 1)

	if len(g.Edges) != 4 {
		t.Errorf("expected 4 deduplicated edges, got %d", len(g.Edges))
	}
	if g.FanOut("api") != 1 || g.FanIn("svc") != 1 {
		t.Errorf("unexpected fan-in/fan-out: api_out=%d svc_in=%d", g.FanOut("api"), g.FanIn("svc"))
	}
	if got := g.TransitiveDependencies("api", 10); got != 3 {
		t.Errorf("TransitiveDependencies(api) = %d; want 3", got)
	}
	if got := g.TransitiveDependencies("api", 2); got != 2 {
		t.Errorf("capped TransitiveDependencies(api, 2) = %d; want 2", got)
	}
	if got := g.DependencyDepth("api", 10); got != 3 {
		t.Errorf("DependencyDepth(api) = %d; want 3", got)
	}

	chains := g.RepresentativeChains(5, 6)
	if len(chains) == 0 || !reflect.DeepEqual(chains[0], []string{"api", "svc", "repo", "db"}) {
		t.Errorf("expected longest chain [api svc repo db], got %+v", chains)
	}

	wcc := g.WeaklyConnectedComponents()
	if len(wcc) != 2 {
		t.Errorf("expected 2 weakly connected components, got %+v", wcc)
	}
}

func TestRepresentativeCycleAndInternalEdges(t *testing.T) {
	g := NewGraph()
	g.AddEdge("c", "a", "import", 1)
	g.AddEdge("a", "b", "import", 1)
	g.AddEdge("b", "c", "import", 1)
	g.AddEdge("b", "a", "import", 1)

	cycles := g.DetectCycles()
	if len(cycles) != 1 || !reflect.DeepEqual(cycles[0], []string{"a", "b", "c"}) {
		t.Fatalf("expected deterministic sorted SCC [a b c], got %+v", cycles)
	}
	rep := g.RepresentativeCycle(cycles[0])
	if len(rep) < 3 || rep[0] != rep[len(rep)-1] {
		t.Errorf("expected closed representative cycle path, got %v", rep)
	}
	if edges := g.CountInternalEdges(cycles[0]); edges != 4 {
		t.Errorf("CountInternalEdges = %d; want 4", edges)
	}
}

func TestIterativeTarjanDeepGraph(t *testing.T) {
	g := NewGraph()
	const n = 2000
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		from := "n" + string(rune('a'+(i%26))) + "_" + itoa(i)
		to := "n" + string(rune('a'+(next%26))) + "_" + itoa(next)
		g.AddEdge(from, to, "import", 1)
	}
	cycles := g.DetectCycles()
	if len(cycles) != 1 || len(cycles[0]) != n {
		t.Fatalf("expected 1 SCC of size %d, got %d SCCs", n, len(cycles))
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
