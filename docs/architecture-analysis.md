# CodeScope — Advanced Architecture Analysis Engine

## Overview

CodeScope's Advanced Architecture Analysis engine (`internal/architecture`) analyzes the common multi-language Intermediate Representation (`internal/ir`) produced for **Go, JavaScript, TypeScript, and Python** and emits deterministic, explainable, evidence-backed architecture intelligence.

It has no dependency on the CLI or HTML rendering layers, allowing future reuse by a web API.

```text
Source Code -> Scanner / Limits -> Language Detector & Registry -> Language Analyzers
            -> Common IR -> Orchestrator
            -> internal/architecture.Engine (Graph, SCC, Coupling, Cohesion, Layers, Rules, Hotspots, Isolation, Health, Findings)
            -> model.AnalysisReport (JSON / HTML / Baseline Comparison)
```

## Dependency Graph Model & Resolution

- **Dual graphs**: builds both a **file-level graph** (`Graph`) and a **module/package-level graph** (`ModuleGraph`).
- **Node identity**:
  - Files: slash-normalized relative path (`internal/svc/service.go`)
  - Modules: directory path (`internal/svc`, or `root` for top-level files)
  - Auxiliary nodes: `std:<lang>:<import>`, `ext:<lang>:<pkg>`, `unres:<lang>:<import>`, `unsup:<lang>:<import>`
- **Resolution classes**: `internal`, `external`, `stdlib`, `unresolved`, `unsupported`.
- **Language rules**:
  - Go: `go.mod` module prefix resolves all files in the target package directory; Go stdlib prefix table classifies standard library; dotted first segments classify third-party modules. Go intra-package files no longer generate false bidirectional `"package"` cycles.
  - JS/TS: relative paths (including NodeNext `.js → .ts` mapping and `index.*`), `tsconfig.json` `baseUrl`/`paths` aliases, `node:` stdlib imports, `http(s)://` marked `unsupported`, bare specifiers marked `external`.
  - Python: relative dot imports (`from . import x`), curated stdlib set, internal suffix-index lookup, otherwise `external`.
- **Deterministic output**: nodes, edges, SCCs, cycles, findings, and recommendations are sorted deterministically across concurrent analysis runs.

## Graph Algorithms & Complexity

| Algorithm | Package | Time Complexity | Space Complexity |
|---|---|---|---|
| Dependency indexing & graph build | `internal/architecture/resolver.go` | O(F + I) | O(F + E) |
| Tarjan Strongly Connected Components | `internal/graph/scc.go` | O(V + E + V log V) | O(V) |
| Representative cycle path (BFS) | `internal/graph/scc.go` | O(V_scc + E_scc) | O(V_scc) |
| Transitive dependencies (bounded BFS) | `internal/graph/metrics.go` | O(min(V, maxNodes) + E) | O(V) |
| Dependency depth (bounded BFS) | `internal/graph/metrics.go` | O(V + E) | O(V) |
| Representative chains (greedy bounded) | `internal/graph/metrics.go` | O(maxChains × maxDepth) | O(maxDepth) |
| Weakly connected components | `internal/graph/metrics.go` | O(V + E + V log V) | O(V) |

Exponential path enumeration is intentionally avoided.

## Formulas

### Coupling (`internal/architecture/coupling.go`)
- **Ca** (afferent coupling): incoming internal module edges.
- **Ce** (efferent coupling): outgoing internal module edges.
- **Instability**: `I = Ce / (Ca + Ce)`. When `Ca + Ce == 0`, `instability` is `null` and `instabilityStatus` is `"undefined"` (no division by zero).
- **Concentration**: `edges_to_top_target / total_outgoing_cross_module_edges`.

### Cohesion (`internal/architecture/cohesion.go`)
Import-based structural proxy in `[0, 1]`:
- Non-Go multi-file modules: `0.40 * internalDensity + 0.35 * sharedDepRatio + 0.25 * internalRatio`
- Go multi-file packages: `0.45 + 0.30 * sharedDepRatio + 0.25 * internalRatio` (always `Low` confidence because intra-package calls are not file imports)
- Single-file modules: conservative baseline with `Low` confidence.

### Layer Inference (`internal/architecture/layers.go`)
1. User-configured `architecture.layers` glob rules (`confidence: 1.0`, `source: "config"`).
2. Multi-signal convention inference (directory segments, file naming hints, import hints, type-heavy declarations for `domain`).
3. Reverse-layer heuristics fire **only** when both endpoints have confidence `>= min_layer_confidence` (default `0.65`).

### Static Risk Hotspots (`internal/architecture/hotspots.go`)
Normalized 0–100 static structural risk indicator (not a bug prediction):
```text
RiskScore = 100 * (0.35 * ComplexityNorm + 0.30 * CouplingNorm + 0.20 * CycleNorm + 0.15 * ViolationNorm)
```
where:
- `ComplexityNorm = 0.45*min(fileComp/40,1) + 0.30*min(maxFuncComp/20,1) + 0.15*min(LOC/500,1) + 0.10*min(maxFuncLOC/100,1)`
- `CouplingNorm = min((fanIn + fanOut) / 16, 1)`
- `CycleNorm = 1` if in a cycle else `0`
- `ViolationNorm = min(violationCount / 4, 1)`

### Architecture Health Score (`internal/architecture/health.go`)
```text
score = round(0.25 * dependency_integrity
            + 0.20 * coupling
            + 0.15 * cohesion
            + 0.20 * architecture_rules
            + 0.20 * complexity_risk)
```
- **No double-counting**: `ARCH-LAYER-CYCLE` and `ARCH-EXCESSIVE-FANOUT` are excluded from `architecture_rules` because cycles and coupling are already scored in `dependency_integrity` and `coupling`.
- **Coverage cap**: scores are capped at `60` when `fileCoverage < 0.50`, and `85` when `fileCoverage < 0.80`.

## Configuration Example (`.codescope.yaml`)

```yaml
limits:
  max_files: 100000
  max_file_size: 10485760
  max_repository_size: 524288000
  workers: 0

qualityGate:
  minimumHealth: 75
  maxCriticalIssues: 0
  maxHighIssues: -1
  maxCycles: 0

architecture:
  min_layer_confidence: 0.65
  entry_points:
    - "cmd/**"
  exclude_dirs:
    - "**/generated/**"
  layers:
    - name: presentation
      patterns: ["presentation/**", "**/handlers/**", "**/controllers/**"]
    - name: application
      patterns: ["application/**", "**/services/**", "**/usecases/**"]
    - name: domain
      patterns: ["domain/**", "**/entities/**"]
    - name: infrastructure
      patterns: ["infrastructure/**", "**/repositories/**"]
  dependency_rules:
    - from: presentation
      may_depend_on: [application, domain]
    - from: application
      may_depend_on: [domain, infrastructure]
    - from: domain
      may_depend_on: []
  forbidden_imports:
    - from: "domain/**"
      target: "database/*"
      reason: "Keep domain DB-agnostic"
      severity: critical
  severity_overrides:
    ARCH-EXCESSIVE-FANOUT: low
  coupling_thresholds:
    max_fan_out: 12
    max_fan_in: 15
    max_cross_module: 10
    high_instability: 0.80
    low_cohesion: 0.30
    high_concentration: 0.50
    min_coupling_for_hotspot: 5
  limits:
    max_chains: 15
    max_chain_depth: 8
    max_graph_render_nodes: 250
    max_transitive_nodes: 5000
```

## CLI Usage

```bash
# Standard analysis (now embeds architecture report under schemaVersion 2.1)
codescope analyze .
codescope analyze . --format json --out ./out
codescope analyze . --ci

# Advanced architecture commands
codescope architecture analyze .
codescope architecture analyze . --config .codescope.yaml --format json --save-baseline baseline.json
codescope architecture analyze . --baseline baseline.json --ci
codescope architecture graph . --scope module --format dot
codescope architecture report . --out ./report
codescope architecture compare --baseline baseline.json --current current.json --format text --ci
```

## Known Limitations

- Call-graph edges and inheritance/type-reference graphs are not yet extracted by the pure-Go parsers; cohesion and isolation are structural import-level proxies.
- Cross-language runtime communication (e.g. HTTP/gRPC between Go and TS services) is intentionally not inferred without explicit evidence.
- HTML force-directed graph caps rendered nodes at 250 highest-connectivity nodes for browser responsiveness; full graph data remains available in JSON output.
