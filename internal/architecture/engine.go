package architecture

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/graph"
	"github.com/swastik2828/CodeScope/internal/ir"
)

// AnalyzeInput contains everything needed to run architecture analysis independently of CLI/UI.
type AnalyzeInput struct {
	Project         string
	RepoRoot        string
	Files           []*ir.File
	DiscoveredFiles int
	SupportedFiles  int
	FailedFiles     int
	SkippedFiles    int
	Config          config.ArchitectureConfig
	Now             time.Time
}

// Engine executes the full deterministic architecture analysis pipeline.
type Engine struct{}

func NewEngine() *Engine {
	return &Engine{}
}

// Analyze computes dependency graphs, SCCs/cycles, coupling, cohesion, layers, violations,
// isolated components, static risk hotspots, health score, findings, and recommendations.
func (e *Engine) Analyze(ctx context.Context, in AnalyzeInput) (*Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	// Filter excluded directories/files from architecture analysis.
	filtered := make([]*ir.File, 0, len(in.Files))
	excludedCount := 0
	langCounts := make(map[string]int)
	partialFiles := 0
	for _, f := range in.Files {
		if f == nil {
			continue
		}
		if isExcluded(f.Path, in.Config.ExcludeDirs, in.Config.ExcludeFiles) {
			excludedCount++
			continue
		}
		filtered = append(filtered, f)
		langCounts[f.Language]++
		if f.Partial {
			partialFiles++
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 1. Dependency extraction, classification, and dual (file + module) graph construction.
	rg := ResolveDependencies(in.RepoRoot, filtered)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 2. Strongly connected components & circular dependency detection.
	fileSCCs, fileCycles := detectCycleFindings(rg.FileGraph, "file")
	modSCCs, modCycles := detectCycleFindings(rg.ModuleGraph, "module")

	allSCCs := append(modSCCs, fileSCCs...)
	allCycles := append(modCycles, fileCycles...)

	// 3. Graph & dependency metrics (bounded BFS; no exponential enumeration).
	maxChains := in.Config.Limits.MaxChains
	if maxChains <= 0 {
		maxChains = 15
	}
	maxDepth := in.Config.Limits.MaxChainDepth
	if maxDepth <= 0 {
		maxDepth = 8
	}
	maxTransitive := in.Config.Limits.MaxTransitiveNodes
	if maxTransitive <= 0 {
		maxTransitive = 5000
	}

	depMetrics := computeDependencyMetrics(rg, maxDepth, maxTransitive)

	// 4. Coupling and cohesion metrics.
	coupling, couplingHotspots := ComputeCoupling(rg, in.Config.CouplingThresholds)
	cohesion := ComputeCohesion(rg, in.Config.CouplingThresholds)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 5. Layer detection.
	layers, layerSummary, layerMap := DetectLayers(rg, in.Config)

	// Annotate graph nodes with resolved layers and entry points.
	isolated, entryMods := DetectIsolatedComponents(rg, in.Config)
	annotateGraphNodes(&rg.ModuleArchGraph, layerMap, entryMods, nil)
	annotateGraphNodes(&rg.FileArchGraph, layerMap, entryMods, rg.FileToModule)

	// Build representative dependency chains annotated with layers.
	rawChains := rg.ModuleGraph.RepresentativeChains(maxChains, maxDepth)
	chains := make([]DependencyChain, 0, len(rawChains))
	for _, path := range rawChains {
		var chainLayers []string
		for _, m := range path {
			if la, ok := layerMap[m]; ok {
				chainLayers = append(chainLayers, la.Layer)
			} else {
				chainLayers = append(chainLayers, "unknown")
			}
		}
		chains = append(chains, DependencyChain{
			ID:     "chain-" + stableHash(strings.Join(path, "->")),
			Nodes:  path,
			Layers: chainLayers,
			Length: len(path) - 1,
		})
	}

	// 6. Architectural violations & complexity risk hotspots.
	violations := DetectViolations(rg, layerMap, modCycles, coupling, in.Config)
	hotspots := ComputeHotspots(rg, fileCycles, modCycles, violations)

	// 7. Coverage & confidence calculation.
	coverage := computeCoverage(in, len(filtered), excludedCount, partialFiles, rg.Summary)

	// 8. Explainable health score.
	health := ComputeArchitectureHealth(rg, coverage, fileCycles, modCycles, coupling, cohesion, violations, hotspots)

	// 9. Unified findings & prioritized recommendations.
	findings, recs := AggregateFindings(fileCycles, modCycles, coupling, cohesion, violations, hotspots, isolated)

	// Flag truncation hint if graph exceeds render limit (data in JSON stays complete).
	maxRender := in.Config.Limits.MaxGraphRenderNode
	if maxRender <= 0 {
		maxRender = 250
	}
	summary := rg.Summary
	if len(rg.FileArchGraph.Nodes) > maxRender {
		summary.TruncatedForRender = true
	}

	notes := []string{
		"Static dependency analysis uses parsed AST/structural imports and does not execute target source code.",
		"Layer classifications inferred from naming conventions are heuristic; configure architecture.layers for authoritative rules.",
		"Cohesion indicators are import-based structural proxies and cannot prove semantic cohesion.",
		"Hotspot risk scores are static structural indicators, not bug or outage predictions.",
	}

	return &Report{
		SchemaVersion:      SchemaVersion,
		GeneratedAt:        now,
		Project:            in.Project,
		Root:               in.RepoRoot,
		Languages:          langCounts,
		Coverage:           coverage,
		GraphSummary:       summary,
		Graph:              rg.FileArchGraph,
		ModuleGraph:        rg.ModuleArchGraph,
		DependencyMetrics:  depMetrics,
		DependencyChains:   chains,
		Cycles:             allCycles,
		SCCs:               allSCCs,
		Coupling:           coupling,
		CouplingHotspots:   couplingHotspots,
		Cohesion:           cohesion,
		Layers:             layers,
		LayerSummary:       layerSummary,
		Violations:         violations,
		Hotspots:           hotspots,
		IsolatedComponents: isolated,
		ArchitectureHealth: health,
		Findings:           findings,
		Recommendations:    recs,
		Notes:              notes,
	}, nil
}

func detectCycleFindings(g *graph.Graph, scope string) ([]SCCInfo, []CycleFinding) {
	rawSCCs := g.StronglyConnectedComponents()
	var sccs []SCCInfo
	var cycles []CycleFinding

	for _, scc := range rawSCCs {
		isCyclic := len(scc) > 1
		edgeCount := g.CountInternalEdges(scc)
		idPrefix := "scc"
		if isCyclic {
			idPrefix = "cycle"
		}
		id := fmt.Sprintf("%s-%s-%s", idPrefix, scope, stableHash(scope, strings.Join(scc, ",")))
		sccs = append(sccs, SCCInfo{
			ID:        id,
			Scope:     scope,
			Nodes:     scc,
			Size:      len(scc),
			IsCyclic:  isCyclic,
			EdgeCount: edgeCount,
		})
		if !isCyclic {
			continue
		}
		repPath := g.RepresentativeCycle(scc)
		sev := SeverityHigh
		if scope == "file" && len(scc) == 2 {
			sev = SeverityMedium
		}
		if len(scc) >= 4 {
			sev = SeverityCritical
		}
		cycles = append(cycles, CycleFinding{
			ID:                 id,
			Scope:              scope,
			AffectedNodes:      scc,
			RepresentativePath: repPath,
			NodeCount:          len(scc),
			InternalEdgeCount:  edgeCount,
			Severity:           sev,
			Explanation:        fmt.Sprintf("%s-level strongly connected component with %d nodes and %d internal edges forms a circular dependency.", capitalize(scope), len(scc), edgeCount),
			Remediation:        "Extract shared types/interfaces into a neutral lower-level module or invert one dependency edge to break the cycle.",
		})
	}
	return sccs, cycles
}

func computeDependencyMetrics(rg *ResolvedGraphs, maxDepth, maxTransitive int) DependencyMetrics {
	modIDs := rg.ModuleGraph.SortedNodeIDs()
	reach := rg.ModuleGraph.ComputeAllReachability(maxDepth, maxTransitive)
	totalIn, totalOut := 0, 0
	var details []NodeDependencyDetail
	var connectivity []NodeConnectivity

	for _, id := range modIDs {
		in := rg.ModuleGraph.FanIn(id)
		out := rg.ModuleGraph.FanOut(id)
		trans := reach.Transitive[id]
		depth := reach.Depth[id]
		totalIn += in
		totalOut += out
		details = append(details, NodeDependencyDetail{
			NodeID:                 id,
			DirectDependencies:     out,
			TransitiveDependencies: trans,
			IncomingCount:          in,
			OutgoingCount:          out,
			Depth:                  depth,
		})
		if in+out > 0 {
			connectivity = append(connectivity, NodeConnectivity{
				NodeID:     id,
				Name:       id,
				Type:       "module",
				FanIn:      in,
				FanOut:     out,
				Total:      in + out,
				Transitive: trans,
			})
		}
	}

	sort.Slice(connectivity, func(i, j int) bool {
		if connectivity[i].Total != connectivity[j].Total {
			return connectivity[i].Total > connectivity[j].Total
		}
		return connectivity[i].NodeID < connectivity[j].NodeID
	})
	if len(connectivity) > 10 {
		connectivity = connectivity[:10]
	}

	avgIn, avgOut := 0.0, 0.0
	if len(modIDs) > 0 {
		avgIn = round3(float64(totalIn) / float64(len(modIDs)))
		avgOut = round3(float64(totalOut) / float64(len(modIDs)))
	}

	return DependencyMetrics{
		TotalNodes:             len(modIDs),
		TotalEdges:             len(rg.ModuleGraph.Edges),
		InternalDependencies:   rg.Summary.InternalDependencies,
		ExternalDependencies:   rg.Summary.ExternalDependencies,
		StdlibDependencies:     rg.Summary.StdlibDependencies,
		UnresolvedDependencies: rg.Summary.UnresolvedDependencies,
		MaxDepth:               reach.MaxDepth,
		AverageFanIn:           avgIn,
		AverageFanOut:          avgOut,
		HighlyConnected:        connectivity,
		NodeDetails:            details,
		Formulas: map[string]string{
			"instability":   "Ce / (Ca + Ce), undefined when Ca + Ce == 0",
			"depth":         "maximum shortest-path BFS distance over internal module graph (capped at max_chain_depth)",
			"transitive":    "distinct reachable internal modules via BFS (capped at max_transitive_nodes; auto-capped at 250 for >250-module graphs)",
			"concentration": "unique (fromFile, toModule) edges to top dependency module / total outgoing cross-module file-to-module edges",
		},
	}
}

func annotateGraphNodes(ag *ArchGraph, layerMap map[string]LayerAssignment, entryMods map[string]bool, fileToMod map[string]string) {
	for i := range ag.Nodes {
		n := &ag.Nodes[i]
		mod := n.ID
		if fileToMod != nil {
			if m, ok := fileToMod[n.ID]; ok {
				mod = m
			} else {
				continue
			}
		} else if n.Type != "module" {
			continue
		}
		if la, ok := layerMap[mod]; ok {
			n.Layer = la.Layer
			n.LayerSource = la.Source
		}
		if entryMods[mod] {
			n.IsEntryPoint = true
		}
	}
}

func computeCoverage(in AnalyzeInput, analyzedCount, excludedCount, partialCount int, sum GraphSummary) CoverageInfo {
	supported := in.SupportedFiles - excludedCount
	if supported < 0 {
		supported = 0
	}
	if in.SupportedFiles <= 0 {
		supported = analyzedCount + in.FailedFiles
	}
	discovered := in.DiscoveredFiles - excludedCount
	if discovered < supported {
		discovered = supported
	}

	fileCov := 0.0
	if supported > 0 {
		fileCov = round3(clamp01(float64(analyzedCount) / float64(supported)))
	}
	depAttempts := sum.InternalDependencies + sum.UnresolvedDependencies
	depCov := 1.0
	if depAttempts > 0 {
		depCov = round3(clamp01(float64(sum.InternalDependencies) / float64(depAttempts)))
	}
	overall := round3(clamp01(0.70*fileCov + 0.30*depCov))

	conf := ConfidenceHigh
	if overall < 0.55 || partialCount > analyzedCount/2 {
		conf = ConfidenceLow
	} else if overall < 0.85 || in.FailedFiles > 0 || partialCount > 0 {
		conf = ConfidenceMedium
	}

	return CoverageInfo{
		DiscoveredFiles:    discovered,
		SupportedFiles:     supported,
		AnalyzedFiles:      analyzedCount,
		PartialFiles:       partialCount,
		FailedFiles:        in.FailedFiles,
		SkippedFiles:       in.SkippedFiles,
		FileCoverage:       fileCov,
		DependencyCoverage: depCov,
		OverallCoverage:    overall,
		Confidence:         conf,
	}
}

func isExcluded(relPath string, excludeDirs, excludeFiles []string) bool {
	for _, pat := range excludeDirs {
		if matchGlob(pat, relPath) {
			return true
		}
	}
	for _, pat := range excludeFiles {
		if matchGlob(pat, relPath) {
			return true
		}
	}
	return false
}
