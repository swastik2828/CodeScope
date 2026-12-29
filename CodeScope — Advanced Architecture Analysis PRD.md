# Product Requirements Document
## CodeScope — Advanced Architecture Analysis Engine

**Project:** CodeScope  
**Feature:** Advanced Architecture Analysis  
**Priority:** Critical  
**Implementation:** Existing Go backend  
**Target languages:** Go, JavaScript, TypeScript, Python  
**Objective:** Build a production-grade, deterministic, extensible architecture analysis engine integrated into the existing CodeScope analysis pipeline.

---

# 1. Product Vision

CodeScope should evolve from a codebase metrics analyzer into a software architecture intelligence platform.

It should help developers understand:

- How their codebase is structured.
- How different modules communicate.
- Which modules depend on other modules.
- Where circular dependencies exist.
- Which components are excessively coupled.
- Which modules have poor cohesion.
- Whether the architecture follows a healthy dependency direction.
- Which areas have the greatest architectural risk.
- What improvements would have the greatest impact.

The system must analyze actual source-code structures rather than relying on superficial file counts or hardcoded scores.

The output should be actionable, explainable, and reproducible.

# 2. Existing System — Mandatory Initial Audit

Before writing code, inspect the existing repository and understand the current architecture.

Inspect at minimum:

- `internal/analyzer/`
- `internal/language/`
- `internal/language/golang/`
- `internal/language/jsts/`
- Python language adapter.
- Common IR definitions.
- Dependency graph implementation, if present.
- Existing cycle detection.
- Complexity calculations.
- Health scoring.
- JSON report generation.
- HTML report generation.
- CLI commands.
- Existing test fixtures.

Identify which architecture-analysis capabilities already exist.

Create an implementation gap report containing:

1. Existing working features.
2. Incomplete features.
3. Incorrect or unreliable calculations.
4. Missing data in the common IR.
5. Required integrations.
6. Required tests.

Do not duplicate existing functionality.

Do not rewrite working implementations just because a different implementation is possible.

# 3. Core Architecture

Preserve the existing CodeScope architecture.

The target logical architecture should be:

```text
                Source Code
                     |
                     v
              File Scanner
                     |
                     v
             Language Detection
                     |
                     v
            Language Analyzers
                     |
                     v
          Common Intermediate IR
                     |
                     v
            Analysis Orchestrator
                     |
          +----------+----------+
          |                     |
          v                     v
   Code Quality Engine   Architecture Engine
          |                     |
          |              Dependency Graph
          |                     |
          |              Cycle Detection
          |                     |
          |              Coupling Analysis
          |                     |
          |              Cohesion Analysis
          |                     |
          |              Layer Detection
          |                     |
          |              Violation Detection
          |                     |
          +----------+----------+
                     |
                     v
             Findings Aggregator
                     |
                     v
             Architecture Report
                     |
              +------+------+
              |             |
             JSON          HTML
```

The architecture engine must be independent of the CLI and report presentation.

The same analysis results should eventually be reusable by a web API without reimplementing the analysis logic.

# 4. Feature 1 — Dependency Graph Intelligence

## 4.1 Dependency extraction

Build a reliable dependency extraction system using information from the existing language adapters and IR.

Extract applicable relationships such as:

- File imports.
- Module imports.
- Package dependencies.
- Internal module references.
- Class and interface relationships, where represented.
- Function or symbol references where reliable.
- Re-export relationships.
- Cross-directory dependencies.

The implementation must distinguish:

- Internal project dependencies.
- External library dependencies.
- Standard library dependencies.
- Unresolved dependencies.
- Unsupported dependency relationships.

Do not treat every import as a successfully resolved internal dependency.

## 4.2 Dependency graph

Build a directed graph.

Each node should represent an identifiable architectural entity, such as a module, package, or file.

Each directed edge should represent a dependency relationship.

The graph should support:

- Node identity.
- Node type.
- Language.
- File path.
- Module or package path.
- Incoming dependency count.
- Outgoing dependency count.
- Edge type.
- Dependency resolution status.
- Source location when available.

Use stable node identifiers.

Avoid duplicate nodes and duplicate edges.

Preserve deterministic output ordering.

## 4.3 Dependency metrics

Calculate:

- Total nodes.
- Total edges.
- Internal dependencies.
- External dependencies.
- Unresolved dependencies.
- Direct dependencies.
- Transitive dependencies.
- Incoming dependency count.
- Outgoing dependency count.
- Dependency depth.
- Highly connected modules.

Clearly document how each metric is calculated.

## 4.4 Dependency chains

Identify important dependency paths.

For example:

```text
HTTP Handler
    |
    v
Service
    |
    v
Repository
    |
    v
Database Layer
```

Provide dependency paths that help developers understand how one module reaches another.

Avoid enumerating every possible path in large graphs. Apply configurable limits and deterministic traversal.

# 5. Feature 2 — Circular Dependency Detection

Implement reliable circular dependency detection.

Examples:

Direct cycle:

```text
Module A -> Module B
Module B -> Module A
```

Indirect cycle:

```text
Module A -> Module B
Module B -> Module C
Module C -> Module A
```

Requirements:

1. Detect direct cycles.
2. Detect indirect cycles.
3. Identify strongly connected components.
4. Identify all cyclic components.
5. Provide representative cycle paths.
6. Report affected modules.
7. Calculate cycle sizes.
8. Distinguish file-level and module-level cycles where possible.

Use an appropriate graph algorithm, such as Tarjan's or Kosaraju's strongly connected components algorithm.

Do not use naive recursive path enumeration for large graphs.

Report each cyclic component once rather than generating hundreds of duplicate cycle findings.

Each finding should include:

- Cycle identifier.
- Affected nodes.
- Representative cycle path.
- Number of nodes.
- Number of internal edges.
- Relevant source locations.
- Severity.
- Explanation.
- Suggested remediation.

Do not label unresolved external imports as circular dependencies.

# 6. Feature 3 — Coupling Analysis

Implement quantitative module coupling analysis.

Measure applicable indicators:

- Afferent coupling (Ca): dependencies coming into a module.
- Efferent coupling (Ce): dependencies going out of a module.
- Instability: `Ce / (Ca + Ce)`.
- Dependency fan-in.
- Dependency fan-out.
- Cross-module dependency count.
- Dependency concentration.

When both Ca and Ce are zero, instability must be represented safely as undefined or a documented neutral value. Never allow division-by-zero errors.

Identify:

- Highly coupled modules.
- Modules with excessive outgoing dependencies.
- Modules depended upon by too many other modules.
- Dependency concentration hotspots.
- Potentially fragile architectural boundaries.

Use configurable thresholds rather than arbitrary fixed universal thresholds.

Coupling findings must explain why a module is considered problematic.

# 7. Feature 4 — Cohesion Analysis

Implement measurable cohesion indicators.

Assess whether a module's components appear to belong together.

Use available information such as:

- Shared internal dependencies.
- Function and class relationships.
- Imports between internal components.
- Module responsibilities inferred from structural relationships.
- Dependency concentration.
- Internal versus external references.

Do not pretend that semantic cohesion can be measured perfectly using imports alone.

Where information is insufficient, report limited confidence.

Provide:

- Cohesion indicator.
- Number of internal components.
- Internal relationship count.
- External dependency count.
- Explanation.
- Confidence level.

Identify potentially low-cohesion modules.

# 8. Feature 5 — Architectural Layer Detection

Build an architecture-layer inference system.

The engine should identify common architectural layers when evidence exists.

Examples:

- Presentation.
- API or transport.
- Application or service.
- Domain or business logic.
- Data access or repository.
- Infrastructure.
- Configuration.
- Utilities.
- Testing.

Use multiple signals:

1. Directory and package naming.
2. File naming conventions.
3. Import relationships.
4. Structural declarations.
5. Existing configuration where available.

Layer detection must be configurable.

Allow developers to define or override architectural rules using a configuration file.

Example configuration:

```yaml
architecture:
  layers:
    - name: presentation
      patterns:
        - "**/handlers/**"
        - "**/controllers/**"

    - name: application
      patterns:
        - "**/services/**"
        - "**/usecases/**"

    - name: domain
      patterns:
        - "**/domain/**"
        - "**/entities/**"

    - name: infrastructure
      patterns:
        - "**/repositories/**"
        - "**/database/**"

  dependency_rules:
    - from: presentation
      may_depend_on:
        - application
        - domain

    - from: application
      may_depend_on:
        - domain
        - infrastructure

    - from: domain
      may_depend_on: []
```

This is an illustrative configuration. Adapt its schema to the existing configuration conventions.

Do not assume that every project follows the same architecture.

Support:

- Conventional layer detection.
- User-defined layer mappings.
- Unknown or unclassified modules.
- Confidence scores.
- Explicit user overrides.

# 9. Feature 6 — Architectural Violation Detection

Implement a rule-based architecture violation engine.

Detect violations such as:

- Presentation layer depending directly on infrastructure.
- Domain layer depending on presentation.
- Unexpected reverse dependencies.
- Circular dependencies between layers.
- Modules importing forbidden packages.
- Cross-boundary dependency violations.
- Excessive dependency fan-out.
- Dependency on an unknown or disallowed module.

Violations must be based on explicit rules or documented heuristics.

Each violation must include:

- Unique finding ID.
- Rule ID.
- Rule name.
- Severity.
- Affected module.
- Source file.
- Dependency path.
- Explanation.
- Expected architecture rule.
- Actual relationship.
- Suggested remediation.

Support configurable severity levels:

- Critical.
- High.
- Medium.
- Low.
- Informational.

Do not create false architectural violations when no architectural rules have been defined and the inferred layer confidence is low.

# 10. Feature 7 — Complexity Hotspots and Change Risk

Integrate existing code complexity results with architecture metrics.

Identify hotspots using available measurements:

- High cyclomatic complexity.
- Large files.
- Excessive function or method size.
- High coupling.
- High dependency fan-in or fan-out.
- Participation in dependency cycles.
- Architectural violations.

Calculate a transparent risk indicator.

Example conceptual model:

```text
Risk Score =
    Complexity Contribution
  + Coupling Contribution
  + Cycle Contribution
  + Violation Contribution
```

The actual formula must be designed, documented, normalized, and tested.

Avoid adding incompatible raw metrics directly together.

Provide:

- Risk score.
- Risk category.
- Contributing metrics.
- Explanation.
- Affected files and modules.
- Suggested next action.

Do not claim to predict actual production failures or bugs.

This is a static architectural risk indicator, not a predictive guarantee.

# 11. Feature 8 — Dead and Isolated Component Detection

Identify potentially unused or isolated architectural components.

Detect:

- Modules with no incoming internal dependencies.
- Modules with no outgoing internal dependencies.
- Unreferenced declarations when reference analysis is sufficiently reliable.
- Isolated dependency graph components.
- Potentially unreachable modules from configured entry points.

Important distinctions:

A module with no incoming dependencies is not necessarily dead code.

It may be:

- An application entry point.
- A CLI command.
- A plugin.
- A public library API.
- A framework-discovered component.
- A dynamically loaded module.

Support configurable entry points and exclusions.

Use labels such as:

- Potentially unused.
- Isolated.
- Unreferenced.
- Entry point.
- Uncertain.

Never automatically delete source code.

# 12. Feature 9 — Architecture Health Score

Create an architecture health scoring system.

The score should provide a high-level understanding of architectural quality.

Use documented indicators such as:

- Dependency cycle impact.
- Coupling.
- Cohesion.
- Architectural violations.
- Complexity hotspots.
- Dependency concentration.
- Unresolved internal dependencies.

The score must be:

- Deterministic.
- Explainable.
- Normalized.
- Consistent.
- Configurable.
- Testable.

Requirements:

1. Define the scoring formula.
2. Normalize individual metrics.
3. Avoid double-counting related findings.
4. Explain how each category affects the final score.
5. Provide category-level scores.
6. Include data coverage and confidence.
7. Support projects with insufficient analysis data.
8. Avoid giving an impressive score to a project simply because very little was successfully analyzed.

A score should never be presented without its underlying evidence.

Example output:

```json
{
  "architecture_health": {
    "score": 76,
    "rating": "Good",
    "confidence": "Medium",
    "coverage": 0.91,
    "categories": {
      "dependency_integrity": 85,
      "coupling": 72,
      "cohesion": 78,
      "architecture_rules": 70,
      "complexity_risk": 75
    }
  }
}
```

The numbers above are illustrative only. Actual scores must come from the implemented scoring algorithm.

# 13. Feature 10 — Findings and Recommendations Engine

Create a centralized findings aggregation mechanism.

All architecture engines must return findings in a common format.

Each finding should include:

- ID.
- Category.
- Severity.
- Title.
- Description.
- Affected files.
- Affected modules.
- Source location where available.
- Evidence.
- Impact.
- Suggested remediation.
- Confidence.
- Rule identifier where applicable.

Recommendations must be based on actual findings.

Examples:

- Break a circular dependency between two modules.
- Reduce the number of outgoing dependencies from a module.
- Move infrastructure dependencies behind an abstraction.
- Split an excessively coupled module.
- Review an isolated component.
- Move a dependency into an appropriate architectural layer.

Prioritize findings by impact and severity.

Avoid duplicate recommendations for the same underlying issue.

# 14. Feature 11 — Architecture Comparison and Baselines

Provide the foundation for comparing architecture results between runs.

Support:

- Saving an architecture baseline.
- Comparing current analysis with a previous analysis.
- Newly introduced cycles.
- Resolved cycles.
- Increased or decreased coupling.
- Newly introduced violations.
- Resolved violations.
- Changes in architecture health.

Use stable finding and node identities where possible.

Do not introduce a database requirement just for this feature. Use the existing project storage and output conventions.

If persistent history is not part of the existing backend, provide a deterministic JSON baseline format that can be stored and compared through CLI commands.

# 15. Multi-Language Architecture Analysis

All four supported languages must be handled through the common architecture analysis engine.

Languages:

- Go.
- JavaScript.
- TypeScript.
- Python.

Requirements:

1. Reuse the existing language adapters.
2. Extract relationships from the common IR.
3. Preserve language-specific information.
4. Resolve internal project dependencies where possible.
5. Avoid treating external packages as internal project modules.
6. Support mixed-language projects.
7. Clearly identify unresolved relationships.
8. Do not fabricate symbol relationships when parsing information is insufficient.

Cross-language dependency detection should only be reported when an actual relationship can be established through reliable evidence.

Do not assume that two files communicate simply because they share a directory or naming convention.

# 16. Configuration and Customization

Introduce a project-level architecture configuration mechanism if one does not already exist.

Support:

- Custom layer mappings.
- Dependency direction rules.
- Excluded directories.
- Excluded files.
- Entry points.
- Custom module boundaries.
- Severity overrides.
- Coupling thresholds.
- Analysis limits.

Configuration must be validated.

Invalid configuration should produce understandable errors.

Provide sensible defaults without requiring every user to configure the project.

# 17. CLI Integration

Extend the existing CLI without breaking existing commands.

Provide an architecture analysis command using the current CLI conventions.

A possible interface:

```bash
codescope architecture analyze ./project
```

Additional commands may include:

```bash
codescope architecture graph ./project

codescope architecture report ./project

codescope architecture compare \
  --baseline baseline.json \
  --current current.json
```

These are proposed interfaces. Adapt them to the actual existing CLI architecture.

Support:

- JSON output.
- HTML output.
- Human-readable terminal summaries.
- Custom configuration files.
- Baseline comparison.
- Appropriate exit codes.
- Useful error messages.

Do not create unnecessary command aliases or duplicate existing functionality.

# 18. Reporting

Extend the existing reporting system.

## JSON report

Include:

- Project metadata.
- Analysis metadata.
- Language distribution.
- Dependency graph summary.
- Dependency metrics.
- Cycles.
- Strongly connected components.
- Coupling metrics.
- Cohesion indicators.
- Layer detection.
- Architectural violations.
- Complexity hotspots.
- Isolated components.
- Architecture health score.
- Findings.
- Recommendations.
- Coverage and confidence.

Keep the schema versioned.

Do not unnecessarily break existing JSON report consumers.

## HTML report

The report should be structured and readable.

Include:

1. Architecture overview.
2. Architecture health score.
3. Dependency statistics.
4. Circular dependency findings.
5. Coupling and cohesion.
6. Layer visualization.
7. Architectural violations.
8. Complexity hotspots.
9. Isolated components.
10. Prioritized recommendations.

The architecture graph should be understandable for medium and large projects.

Do not render thousands of nodes in one uncontrolled visualization.

Provide filtering, grouping, and limits.

If the current HTML reporting architecture cannot support interactive visualizations cleanly, design a modular visualization layer without rewriting the report system.

# 19. Performance and Scalability

The architecture engine must be designed for real-world codebases.

Requirements:

- Avoid unnecessary repeated parsing.
- Reuse the existing parsed IR.
- Avoid duplicate graph construction.
- Use efficient graph algorithms.
- Avoid exponential path enumeration.
- Use bounded concurrency.
- Respect existing file and parser limits.
- Support cancellation.
- Handle large graphs without uncontrolled memory consumption.
- Provide configurable analysis limits.
- Maintain deterministic results despite concurrent processing.

Prefer algorithms with appropriate time and space complexity.

Document complexity for major graph algorithms.

# 20. Security and Reliability

Treat source repositories as untrusted input.

Ensure:

- No source code execution during static analysis.
- No arbitrary shell execution from repository files.
- Safe path handling.
- Symlink traversal protections.
- Directory exclusion support.
- No path traversal outside the analysis root.
- Bounded memory and processing.
- Safe HTML escaping.
- Safe JSON serialization.
- No sensitive source contents in diagnostic logs.
- No automatic source-code modification.

The engine must not install project dependencies or run project scripts automatically.

# 21. Testing Strategy

Testing is mandatory.

Create realistic test fixtures and assert expected results.

## Unit tests

Test:

- Graph construction.
- Node identity.
- Edge identity.
- Duplicate dependencies.
- Internal dependency resolution.
- External dependency classification.
- Strongly connected components.
- Cycle detection.
- Coupling calculations.
- Cohesion indicators.
- Layer classification.
- Rule evaluation.
- Health scoring.
- Finding aggregation.
- Baseline comparison.

## Integration tests

Test complete analysis using:

- Go-only project.
- JavaScript-only project.
- TypeScript-only project.
- Python-only project.
- Mixed-language project.
- Projects with cycles.
- Projects with invalid source files.
- Projects with unresolved dependencies.
- Projects with custom architecture rules.
- Projects with excluded directories.

## Accuracy tests

Create fixtures with known expected results.

For example:

```text
project/
├── presentation/
│   └── handler.go
├── application/
│   └── service.go
├── domain/
│   └── entity.go
└── infrastructure/
    └── repository.go
```

Test both valid dependency directions and intentionally introduced violations.

Verify exact expected nodes, edges, cycles, and findings.

Do not rely solely on snapshot tests or checking that the application does not crash.

## Performance tests

Include synthetic graph fixtures of increasing sizes.

Measure:

- Graph construction.
- SCC detection.
- Coupling calculations.
- Layer analysis.
- Report serialization.

Set practical performance budgets based on observed benchmarks.

Avoid arbitrary performance claims without measurements.

## Required commands

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

Run benchmarks where relevant.

If static analysis tools are installed, run them and report their actual results.

# 22. Documentation

Update documentation with:

- Architecture engine overview.
- Dependency graph model.
- Graph algorithms.
- Coupling formulas.
- Cohesion methodology.
- Layer inference methodology.
- Configuration format.
- Violation rule format.
- Health score formula.
- Confidence and coverage definitions.
- CLI usage.
- JSON schema.
- HTML report usage.
- Known limitations.
- Performance characteristics.

All formulas must be documented.

Do not advertise inferred architecture as guaranteed truth.

# 23. Implementation Phases

Complete all phases.

## Phase 1 — Audit and Design

- Inspect the complete existing backend.
- Map current architecture capabilities.
- Identify missing functionality.
- Review IR and dependency extraction.
- Design the architecture engine integration.
- Prepare an implementation checklist.

Do not modify working code during this audit.

## Phase 2 — Dependency Graph Foundation

- Implement graph models.
- Implement node and edge identity.
- Implement dependency resolution.
- Build deterministic graph construction.
- Add graph validation.
- Add graph unit tests.

## Phase 3 — Graph Intelligence

- Implement SCC detection.
- Implement cycle reporting.
- Implement dependency chains.
- Implement fan-in and fan-out.
- Implement coupling metrics.
- Implement cohesion indicators.

## Phase 4 — Architectural Intelligence

- Implement layer inference.
- Implement custom layer configuration.
- Implement architectural rules.
- Implement violation detection.
- Implement isolated component detection.
- Implement complexity hotspot aggregation.

## Phase 5 — Health and Recommendations

- Implement normalized scoring.
- Implement category scores.
- Implement confidence and coverage.
- Implement finding aggregation.
- Implement recommendation prioritization.

## Phase 6 — Reporting and CLI

- Integrate the architecture engine into the CLI.
- Update JSON reports.
- Update HTML reports.
- Add architecture configuration.
- Add baseline comparison.

## Phase 7 — Hardening and Validation

- Run all unit tests.
- Run all integration tests.
- Run mixed-language tests.
- Run race tests.
- Run benchmarks.
- Fix regressions.
- Verify security boundaries.
- Update documentation.

Do not stop after completing one phase.

# 24. Non-Goals

The following are deliberately outside this task:

- Web application development.
- Authentication.
- Subscription and billing.
- Multi-user project management.
- Cloud deployment.
- AI-generated code modifications.
- Automatic refactoring.
- Automatic source-code deletion.
- Runtime profiling.
- Full semantic compiler analysis.
- Automatic discovery of every framework-specific dependency.
- Additional programming language adapters beyond the existing four.

Keep the architecture extensible for these future capabilities.

# 25. Definition of Done

The feature is complete only when:

- [ ] Existing analysis functionality remains intact.
- [ ] Dependency graph construction is correct.
- [ ] Nodes and edges are stable and deterministic.
- [ ] Internal and external dependencies are distinguished.
- [ ] Direct and indirect cycles are detected.
- [ ] Strongly connected components are identified.
- [ ] Coupling metrics are calculated correctly.
- [ ] Cohesion indicators are documented.
- [ ] Architectural layers can be inferred.
- [ ] Users can configure custom layers.
- [ ] Architectural violations are detected.
- [ ] Complexity hotspots are identified.
- [ ] Isolated components are reported responsibly.
- [ ] Architecture health scoring is explainable.
- [ ] Findings have evidence and confidence.
- [ ] Recommendations are actionable.
- [ ] All four supported languages are integrated.
- [ ] Mixed-language projects are supported.
- [ ] JSON reports are correct and versioned.
- [ ] HTML reports are usable.
- [ ] Baseline comparison works.
- [ ] Performance is measured.
- [ ] Security boundaries are tested.
- [ ] All required Go verification commands pass.
- [ ] Documentation is updated.

# 26. Strict Instructions for Antigravity

1. Inspect before implementing.
2. Preserve the existing architecture.
3. Do not rewrite working modules unnecessarily.
4. Do not duplicate existing dependency or complexity calculations.
5. Do not hardcode architecture scores.
6. Do not fabricate dependencies.
7. Do not confuse heuristics with verified facts.
8. Do not silently ignore analysis failures.
9. Do not introduce unnecessary dependencies.
10. Do not add unrelated features.
11. Do not remove existing CLI or report functionality.
12. Do not mark tests successful without executing them.
13. Do not sacrifice deterministic output for concurrency.
14. Do not claim production readiness without evidence.
15. Keep the engine modular and reusable by a future web API.

If an architectural change is required, explain its necessity and impact before applying it.

# 27. Final Deliverables

Provide:

1. Initial repository audit.
2. Feature gap report.
3. Architecture implementation summary.
4. Updated architecture diagram.
5. List of new files.
6. List of modified files.
7. Graph algorithm documentation.
8. Coupling and cohesion formulas.
9. Architecture health scoring formula.
10. Example architecture configuration.
11. Example JSON output.
12. Example HTML report.
13. Unit and integration test results.
14. Race-test results.
15. Benchmark results.
16. Security validation results.
17. Remaining limitations.
18. Final completion checklist.

For every major feature, provide evidence of implementation and testing.

### Final Product Requirement

CodeScope must be capable of examining a real project and producing a technically defensible explanation of its architecture.

A developer should be able to answer:

- What depends on what?
- Where are the circular dependencies?
- Which modules are excessively coupled?
- Which architectural boundaries are being violated?
- Which components have potential cohesion problems?
- Where is architectural risk concentrated?
- What should be fixed first?
- Why is CodeScope recommending that fix?

**Build the actual analysis engine, not a demonstration of one. Complete every in-scope phase, preserve existing functionality, validate the results, and leave the codebase maintainable for future web integration.**