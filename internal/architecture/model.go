// Package architecture implements deterministic, language-independent software
// architecture analysis over CodeScope's common IR. It has no dependency on the
// CLI, presentation, or report-rendering layers so it can be reused by future APIs.
package architecture

import "time"

// ResolutionStatus classifies how a dependency import was resolved.
type ResolutionStatus string

const (
	ResolutionInternal    ResolutionStatus = "internal"
	ResolutionExternal    ResolutionStatus = "external"
	ResolutionStdlib      ResolutionStatus = "stdlib"
	ResolutionUnresolved  ResolutionStatus = "unresolved"
	ResolutionUnsupported ResolutionStatus = "unsupported"
)

// Severity levels for architecture findings and violations.
const (
	SeverityCritical      = "critical"
	SeverityHigh          = "high"
	SeverityMedium        = "medium"
	SeverityLow           = "low"
	SeverityInformational = "informational"
)

// Confidence levels for heuristic indicators and scores.
const (
	ConfidenceHigh   = "High"
	ConfidenceMedium = "Medium"
	ConfidenceLow    = "Low"
)

// SchemaVersion versions the serialized architecture report contract.
const SchemaVersion = "1.0"

// Report contains the complete deterministic architecture analysis output.
type Report struct {
	SchemaVersion      string               `json:"schemaVersion"`
	GeneratedAt        time.Time            `json:"generatedAt"`
	Project            string               `json:"project"`
	Root               string               `json:"root,omitempty"`
	Languages          map[string]int       `json:"languages,omitempty"`
	Coverage           CoverageInfo         `json:"coverage"`
	GraphSummary       GraphSummary         `json:"graphSummary"`
	Graph              ArchGraph            `json:"graph"`
	ModuleGraph        ArchGraph            `json:"moduleGraph"`
	DependencyMetrics  DependencyMetrics    `json:"dependencyMetrics"`
	DependencyChains   []DependencyChain    `json:"dependencyChains,omitempty"`
	Cycles             []CycleFinding       `json:"cycles,omitempty"`
	SCCs               []SCCInfo            `json:"sccs,omitempty"`
	Coupling           []CouplingMetrics    `json:"coupling,omitempty"`
	CouplingHotspots   []string             `json:"couplingHotspots,omitempty"`
	Cohesion           []CohesionMetrics    `json:"cohesion,omitempty"`
	Layers             []LayerAssignment    `json:"layers,omitempty"`
	LayerSummary       []LayerSummary       `json:"layerSummary,omitempty"`
	Violations         []Violation          `json:"violations,omitempty"`
	Hotspots           []Hotspot            `json:"hotspots,omitempty"`
	IsolatedComponents []IsolatedComponent  `json:"isolatedComponents,omitempty"`
	ArchitectureHealth ArchitectureHealth   `json:"architecture_health"`
	Findings           []Finding            `json:"findings,omitempty"`
	Recommendations    []Recommendation     `json:"recommendations,omitempty"`
	Notes              []string             `json:"notes,omitempty"`
}

// CoverageInfo quantifies how completely the repository was analyzed.
type CoverageInfo struct {
	DiscoveredFiles    int     `json:"discoveredFiles"`
	SupportedFiles     int     `json:"supportedFiles"`
	AnalyzedFiles      int     `json:"analyzedFiles"`
	PartialFiles       int     `json:"partialFiles"`
	FailedFiles        int     `json:"failedFiles"`
	SkippedFiles       int     `json:"skippedFiles"`
	FileCoverage       float64 `json:"fileCoverage"`       // analyzed / supported (or 0)
	DependencyCoverage float64 `json:"dependencyCoverage"` // resolved_internal / (resolved_internal + unresolved)
	OverallCoverage    float64 `json:"overallCoverage"`
	Confidence         string  `json:"confidence"`
}

// ArchNode represents a stable architectural entity (file, module/package, external, stdlib, or unresolved target).
type ArchNode struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"` // "file", "module", "external", "stdlib", "unresolved"
	Language      string `json:"language,omitempty"`
	Path          string `json:"path,omitempty"`
	Module        string `json:"module,omitempty"`
	Layer         string `json:"layer,omitempty"`
	LayerSource   string `json:"layerSource,omitempty"`
	IncomingCount int    `json:"incomingCount"`
	OutgoingCount int    `json:"outgoingCount"`
	Lines         int    `json:"lines,omitempty"`
	Complexity    int    `json:"complexity,omitempty"`
	IsTest        bool   `json:"isTest,omitempty"`
	IsEntryPoint  bool   `json:"isEntryPoint,omitempty"`
}

// ArchEdge represents a deduplicated directed dependency between two ArchNodes.
type ArchEdge struct {
	ID         string           `json:"id"`
	From       string           `json:"from"`
	To         string           `json:"to"`
	Type       string           `json:"type"` // "import", "reexport", "module_import"
	Resolution ResolutionStatus `json:"resolution"`
	RawImport  string           `json:"rawImport,omitempty"`
	Line       int              `json:"line,omitempty"`
	Weight     int              `json:"weight"`
}

// ArchGraph is a deterministic directed dependency graph.
type ArchGraph struct {
	Nodes []ArchNode `json:"nodes"`
	Edges []ArchEdge `json:"edges"`
}

// GraphSummary provides top-level counts over the dependency graph.
type GraphSummary struct {
	TotalFileNodes        int  `json:"totalFileNodes"`
	TotalFileEdges        int  `json:"totalFileEdges"`
	TotalModuleNodes      int  `json:"totalModuleNodes"`
	TotalModuleEdges      int  `json:"totalModuleEdges"`
	InternalDependencies  int  `json:"internalDependencies"`
	ExternalDependencies  int  `json:"externalDependencies"`
	StdlibDependencies    int  `json:"stdlibDependencies"`
	UnresolvedDependencies int `json:"unresolvedDependencies"`
	UnsupportedDeps       int  `json:"unsupportedDependencies"`
	ConnectedComponents   int  `json:"connectedComponents"`
	TruncatedForRender    bool `json:"truncatedForRender,omitempty"`
}

// DependencyMetrics summarizes structural graph metrics across internal modules/files.
type DependencyMetrics struct {
	TotalNodes             int                    `json:"totalNodes"`
	TotalEdges             int                    `json:"totalEdges"`
	InternalDependencies   int                    `json:"internalDependencies"`
	ExternalDependencies   int                    `json:"externalDependencies"`
	StdlibDependencies     int                    `json:"stdlibDependencies"`
	UnresolvedDependencies int                    `json:"unresolvedDependencies"`
	MaxDepth               int                    `json:"maxDepth"`
	AverageFanIn           float64                `json:"averageFanIn"`
	AverageFanOut          float64                `json:"averageFanOut"`
	HighlyConnected        []NodeConnectivity     `json:"highlyConnected,omitempty"`
	NodeDetails            []NodeDependencyDetail `json:"nodeDetails,omitempty"`
	Formulas               map[string]string      `json:"formulas,omitempty"`
}

// NodeConnectivity captures connectivity ranking for hubs.
type NodeConnectivity struct {
	NodeID     string `json:"nodeId"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	FanIn      int    `json:"fanIn"`
	FanOut     int    `json:"fanOut"`
	Total      int    `json:"total"`
	Transitive int    `json:"transitiveDependencies"`
}

// NodeDependencyDetail holds direct/transitive/depth metrics per internal module node.
type NodeDependencyDetail struct {
	NodeID                 string `json:"nodeId"`
	DirectDependencies     int    `json:"directDependencies"`
	TransitiveDependencies int    `json:"transitiveDependencies"`
	IncomingCount          int    `json:"incomingCount"`
	OutgoingCount          int    `json:"outgoingCount"`
	Depth                  int    `json:"depth"`
}

// DependencyChain shows a representative directed path between architectural entities.
type DependencyChain struct {
	ID     string   `json:"id"`
	Nodes  []string `json:"nodes"`
	Layers []string `json:"layers,omitempty"`
	Length int      `json:"length"`
}

// SCCInfo represents a strongly connected component in the dependency graph.
type SCCInfo struct {
	ID         string   `json:"id"`
	Scope      string   `json:"scope"` // "file" or "module"
	Nodes      []string `json:"nodes"`
	Size       int      `json:"size"`
	IsCyclic   bool     `json:"isCyclic"`
	EdgeCount  int      `json:"internalEdgeCount"`
}

// CycleFinding describes a circular dependency SCC reported once.
type CycleFinding struct {
	ID                 string   `json:"id"`
	Scope              string   `json:"scope"` // "file" or "module"
	AffectedNodes      []string `json:"affectedNodes"`
	RepresentativePath []string `json:"representativePath"`
	NodeCount          int      `json:"nodeCount"`
	InternalEdgeCount  int      `json:"internalEdgeCount"`
	Locations          []string `json:"locations,omitempty"`
	Severity           string   `json:"severity"`
	Explanation        string   `json:"explanation"`
	Remediation        string   `json:"remediation"`
}

// CouplingMetrics captures Robert C. Martin style module coupling metrics.
type CouplingMetrics struct {
	Module               string   `json:"module"`
	Language             string   `json:"language,omitempty"`
	AfferentCoupling     int      `json:"afferentCoupling"`     // Ca
	EfferentCoupling     int      `json:"efferentCoupling"`     // Ce
	Instability          *float64 `json:"instability"`          // Ce/(Ca+Ce), nil when Ca+Ce==0
	InstabilityStatus    string   `json:"instabilityStatus"`    // "computed" or "undefined"
	FanIn                int      `json:"fanIn"`
	FanOut               int      `json:"fanOut"`
	CrossModuleDeps      int      `json:"crossModuleDependencies"`
	Concentration        float64  `json:"concentration"` // fraction of outgoing deps going to top target
	TopDependency        string   `json:"topDependency,omitempty"`
	ExternalDependencies int      `json:"externalDependencies"`
	Flags                []string `json:"flags,omitempty"`
	Explanation          string   `json:"explanation,omitempty"`
}

// CohesionMetrics captures structural module cohesion indicators.
type CohesionMetrics struct {
	Module             string  `json:"module"`
	Language           string  `json:"language,omitempty"`
	CohesionIndicator  float64 `json:"cohesionIndicator"` // 0..1 structural proxy
	InternalComponents int     `json:"internalComponents"`
	InternalRelations  int     `json:"internalRelations"`
	SharedDepPairs     int     `json:"sharedDependencyPairs"`
	ExternalDepCount   int     `json:"externalDependencyCount"`
	LowCohesion        bool    `json:"lowCohesion"`
	Confidence         string  `json:"confidence"`
	Explanation        string  `json:"explanation"`
}

// LayerAssignment records the inferred or user-configured layer for a module/file.
type LayerAssignment struct {
	Module     string   `json:"module"`
	Layer      string   `json:"layer"`
	Confidence float64  `json:"confidence"`
	Source     string   `json:"source"` // "config", "convention", "unknown"
	Signals    []string `json:"signals,omitempty"`
}

// LayerSummary aggregates counts per detected architectural layer.
type LayerSummary struct {
	Layer   string   `json:"layer"`
	Modules []string `json:"modules"`
	Count   int      `json:"count"`
}

// Violation represents a rule-based or high-confidence heuristic architecture violation.
type Violation struct {
	ID             string   `json:"id"`
	RuleID         string   `json:"ruleId"`
	RuleName       string   `json:"ruleName"`
	Severity       string   `json:"severity"`
	AffectedModule string   `json:"affectedModule"`
	SourceFile     string   `json:"sourceFile,omitempty"`
	TargetModule   string   `json:"targetModule,omitempty"`
	DependencyPath []string `json:"dependencyPath,omitempty"`
	Explanation    string   `json:"explanation"`
	ExpectedRule   string   `json:"expectedRule"`
	ActualRelation string   `json:"actualRelation"`
	Remediation    string   `json:"remediation"`
	Confidence     string   `json:"confidence"`
}

// Hotspot captures a normalized static architectural risk score for a file/module.
type Hotspot struct {
	ID           string             `json:"id"`
	Path         string             `json:"path"`
	Module       string             `json:"module"`
	Language     string             `json:"language,omitempty"`
	RiskScore    float64            `json:"riskScore"`    // 0..100
	RiskCategory string             `json:"riskCategory"` // "Critical", "High", "Medium", "Low"
	Contributions map[string]float64 `json:"contributions"`
	Metrics      HotspotMetrics     `json:"metrics"`
	Explanation  string             `json:"explanation"`
	NextAction   string             `json:"nextAction"`
}

// HotspotMetrics lists raw measurements contributing to a hotspot score.
type HotspotMetrics struct {
	CyclomaticComplexity int `json:"cyclomaticComplexity"`
	MaxFuncComplexity    int `json:"maxFunctionComplexity"`
	Lines                int `json:"lines"`
	MaxFuncLines         int `json:"maxFunctionLines"`
	FanIn                int `json:"fanIn"`
	FanOut               int `json:"fanOut"`
	InCycle              bool `json:"inCycle"`
	ViolationCount       int `json:"violationCount"`
}

// IsolatedComponent flags potentially unused, unreachable, or entry-point modules.
type IsolatedComponent struct {
	ID          string `json:"id"`
	Module      string `json:"module"`
	Path        string `json:"path,omitempty"`
	Language    string `json:"language,omitempty"`
	Label       string `json:"label"` // "entry_point", "isolated", "potentially_unused", "unreferenced", "uncertain"
	FanIn       int    `json:"fanIn"`
	FanOut      int    `json:"fanOut"`
	Reachable   bool   `json:"reachable"`
	Explanation string `json:"explanation"`
	Confidence  string `json:"confidence"`
}

// ArchitectureHealth represents the explainable normalized architecture health score.
type ArchitectureHealth struct {
	Score       int                     `json:"score"`
	Rating      string                  `json:"rating"`
	Confidence  string                  `json:"confidence"`
	Coverage    float64                 `json:"coverage"`
	Categories  map[string]int          `json:"categories"`
	Weights     map[string]float64      `json:"weights"`
	Breakdown   []HealthCategoryDetail  `json:"breakdown"`
	Formula     string                  `json:"formula"`
}

// HealthCategoryDetail provides evidence explaining each health score category.
type HealthCategoryDetail struct {
	Category    string   `json:"category"`
	Score       int      `json:"score"`
	Weight      float64  `json:"weight"`
	Penalty     int      `json:"penalty"`
	Evidence    []string `json:"evidence"`
}

// Finding is the unified normalized finding format produced by all architecture engines.
type Finding struct {
	ID              string   `json:"id"`
	RuleID          string   `json:"ruleId,omitempty"`
	Category        string   `json:"category"`
	Severity        string   `json:"severity"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	AffectedFiles   []string `json:"affectedFiles,omitempty"`
	AffectedModules []string `json:"affectedModules,omitempty"`
	Location        string   `json:"location,omitempty"`
	Evidence        []string `json:"evidence,omitempty"`
	Impact          string   `json:"impact"`
	Remediation     string   `json:"remediation"`
	Confidence      string   `json:"confidence"`
	Fingerprint     string   `json:"fingerprint"`
}

// Recommendation is a prioritized, deduplicated actionable improvement.
type Recommendation struct {
	ID              string   `json:"id"`
	Priority        int      `json:"priority"` // 1 = highest
	Severity        string   `json:"severity"`
	Category        string   `json:"category"`
	Title           string   `json:"title"`
	Rationale       string   `json:"rationale"`
	Action          string   `json:"action"`
	AffectedModules []string `json:"affectedModules,omitempty"`
	FindingIDs      []string `json:"findingIds,omitempty"`
}

// Baseline is a deterministic JSON snapshot used for cross-run comparison.
type Baseline struct {
	SchemaVersion string                      `json:"schemaVersion"`
	GeneratedAt   time.Time                   `json:"generatedAt"`
	Project       string                      `json:"project"`
	HealthScore   int                         `json:"healthScore"`
	Rating        string                      `json:"rating"`
	CycleIDs      []string                    `json:"cycleIds,omitempty"`
	Cycles        map[string][]string         `json:"cycles,omitempty"`
	ViolationIDs  []string                    `json:"violationIds,omitempty"`
	Violations    map[string]string           `json:"violations,omitempty"`
	Coupling      map[string]CouplingSnapshot `json:"coupling,omitempty"`
}

// CouplingSnapshot stores minimal coupling metrics per module in a baseline.
type CouplingSnapshot struct {
	Ca          int      `json:"ca"`
	Ce          int      `json:"ce"`
	Instability *float64 `json:"instability,omitempty"`
}

// ComparisonResult captures the delta between a baseline and a current analysis.
type ComparisonResult struct {
	BaselineProject    string          `json:"baselineProject"`
	CurrentProject     string          `json:"currentProject"`
	BaselineHealth     int             `json:"baselineHealth"`
	CurrentHealth      int             `json:"currentHealth"`
	HealthDelta        int             `json:"healthDelta"`
	NewCycles          []string        `json:"newCycles,omitempty"`
	ResolvedCycles     []string        `json:"resolvedCycles,omitempty"`
	NewViolations      []string        `json:"newViolations,omitempty"`
	ResolvedViolations []string        `json:"resolvedViolations,omitempty"`
	CouplingChanges    []CouplingDelta `json:"couplingChanges,omitempty"`
	Regressed          bool            `json:"regressed"`
	Summary            string          `json:"summary"`
}

// CouplingDelta describes a module's coupling change between baseline and current runs.
type CouplingDelta struct {
	Module   string `json:"module"`
	CaBefore int    `json:"caBefore"`
	CaAfter  int    `json:"caAfter"`
	CeBefore int    `json:"ceBefore"`
	CeAfter  int    `json:"ceAfter"`
	Delta    int    `json:"totalDelta"`
}
