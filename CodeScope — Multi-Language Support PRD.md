# Product Requirements Document (PRD)
## CodeScope — Multi-Language Static Analysis Engine

**Product:** CodeScope  
**Repository:** https://github.com/swastik2828/CodeScope  
**Feature:** Multi-Language Support  
**Document Type:** Technical PRD / Engineering Implementation Specification  
**Priority:** High  
**Status:** Planned

---

# 1. Product Overview

CodeScope is a codebase intelligence and static-analysis tool designed to help developers understand the internal structure, quality, dependencies, and architectural health of software projects.

Currently, CodeScope has an existing Go-focused analysis engine. The objective of this feature is to transform CodeScope into a genuinely multi-language static-analysis platform.

The system must be able to analyze projects containing different programming languages through a unified analysis architecture.

Instead of building an independent analysis engine for every language, CodeScope must introduce a common intermediate representation (IR) that allows language-specific parsers to translate source code into a standardized structure.

The existing analysis engine should then operate on this common representation.

## Primary objective

Build a scalable, extensible, language-independent static-analysis pipeline that initially supports:

1. Go
2. JavaScript
3. TypeScript
4. Python

The architecture must allow additional languages to be integrated without rewriting the core analysis engine.

---

# 2. Current Project Context

Before implementing anything, inspect the complete existing repository.

Important existing files include:

- `cmd/codescope/main.go`
- `internal/parser/go_parser.go`
- `internal/ir/models.go`
- `internal/language/language.go`
- `internal/language/registry.go`
- `internal/language/detector.go`
- `internal/language/golang/analyzer.go`
- `internal/language/treesitter/parser.go`
- `internal/analyzer/orchestrator.go`
- `internal/scanner/language.go`

The existing project already contains:

- A Go AST-based parser.
- An initial language abstraction.
- A language registry.
- A language detector.
- Common IR model definitions.
- An initial analysis orchestrator.
- Existing reporting functionality.

However, these components are not yet fully integrated.

Known issues identified during the initial repository inspection:

1. The `Analyzer` interface declares `Definitions()`, while the Go analyzer currently uses `Definition()`.
2. The registry maintains extension mappings, but the detector does not fully use them.
3. The CLI still uses the older Go-specific parsing pipeline.
4. The Go language adapter is incomplete.
5. The Tree-sitter parser implementation is currently only a placeholder.
6. The orchestrator is not fully integrated with the CLI.
7. JavaScript, TypeScript, and Python adapters are not yet implemented.

These are initial observations, not an exhaustive audit. Verify the current repository state before changing anything.

**Important:** Do not assume the above issues are unchanged. Inspect the actual source code and establish the current baseline.

---

# 3. Product Goals

The completed feature must achieve the following:

### G1. Multi-language detection

Automatically identify supported programming languages using file extensions and, where appropriate, filenames or shebangs.

### G2. Unified intermediate representation

Convert language-specific syntax into a common IR.

### G3. Language-independent analysis

Allow downstream analysis modules to work with the common IR rather than depending directly on Go AST structures or another language's AST.

### G4. Extensible architecture

Adding another language should primarily require implementing a new language adapter and registering it.

### G5. Backward compatibility

Existing Go analysis functionality and reports must continue to work.

### G6. Mixed-language repository support

A single repository may contain Go, JavaScript, TypeScript, and Python files. CodeScope must analyze supported files in the same analysis run.

### G7. Reliable static analysis

CodeScope must never execute analyzed source code.

---

# 4. Supported Languages and Scope

## Initial language support

| Language | Extensions | Parsing approach |
|---|---|---|
| Go | `.go` | Native Go AST |
| JavaScript | `.js`, `.jsx`, `.mjs`, `.cjs` | AST-based parser |
| TypeScript | `.ts`, `.tsx`, `.mts`, `.cts` | TypeScript-compatible AST parser |
| Python | `.py`, `.pyw` | AST-based parser |

The implementation must distinguish between language detection and actual parsing support.

A detected extension must not be reported as supported unless a working parser adapter exists.

## Parsing requirements

For each supported language, extract as much of the following information as the language permits:

- File path.
- Programming language.
- Package or module information.
- Functions.
- Methods.
- Classes.
- Interfaces.
- Structs.
- Enums.
- Variables and constants.
- Imports.
- Exports.
- Symbol visibility.
- Source locations.
- Line numbers.
- Basic structural relationships.

If a language does not have an equivalent construct, represent it appropriately or mark the information as unavailable.

Do not fabricate information to make the IR appear complete.

---

# 5. Target Architecture

Implement the following architecture:

Repository
    |
    v
File Scanner
    |
    v
Language Detector
    |
    v
Language Registry
    |
    v
Language-Specific Analyzer
    |
    v
Parser / AST
    |
    v
IR Extractor
    |
    v
Common Intermediate Representation
    |
    v
Language-Independent Analysis Engine
    |
    v
Dependency Graph / Metrics / Architecture Analysis
    |
    v
Existing Reporting Engine

## Architectural principle

Language-specific parsing logic must remain inside language-specific adapters.

The core analyzer must not contain language-specific AST traversal logic.

For example:

- Go-specific AST operations belong inside the Go adapter.
- JavaScript-specific AST operations belong inside the JavaScript adapter.
- TypeScript-specific AST operations belong inside the TypeScript adapter.
- Python-specific AST operations belong inside the Python adapter.

The common analysis engine should consume IR structures.

---

# 6. Common Intermediate Representation (IR)

The existing IR definitions in `internal/ir/models.go` should be reviewed and improved where necessary.

The IR must provide a consistent representation of source-code structures across languages.

## Required entities

### File

Represents a source file.

Required information:

- File path.
- Language.
- Package/module.
- Symbols.
- Imports.
- Exports.
- Dependencies.
- Line metrics.

### Symbol

Represents a source-code declaration.

Supported symbol kinds should include:

- Function.
- Method.
- Class.
- Struct.
- Interface.
- Enum.
- Constant.
- Variable.
- Module.
- Namespace.
- Package.

Required information:

- Name.
- Kind.
- Visibility.
- Source location.
- Parent relationship, where applicable.
- Export status, where applicable.
- Complexity information, where supported.

### Import

Represents an imported module, package, or dependency.

Required information:

- Import path or module name.
- Source location.
- Import type, where applicable.
- Resolved status, where applicable.

### Location

Represents source-code position.

Required information:

- File path.
- Start line.
- End line.
- Start column.
- End column, where available.

### Dependency

Represents relationships between files, modules, or symbols.

The IR should support dependency resolution without forcing every language to use the same import-resolution rules.

## IR design requirements

1. Keep the IR language-neutral.
2. Avoid storing entire language-specific ASTs inside the common IR.
3. Preserve enough source information for downstream analysis.
4. Support optional fields where language capabilities differ.
5. Avoid unnecessary duplicated information.
6. Maintain a consistent representation across all adapters.
7. Introduce tests for IR conversion and serialization.

Do not redesign the entire IR without first documenting the limitations of the current model.

---

# 7. Language Adapter Interface

Review the existing `Analyzer` interface in `internal/language/language.go`.

All language adapters must implement a consistent contract.

The interface should provide functionality equivalent to:

1. Language definition and capabilities.
2. Source parsing.
3. IR extraction.

The exact method signatures must follow the existing project conventions and should be finalized after repository inspection.

Each adapter must:

- Identify its language.
- Declare supported extensions.
- Parse source code.
- Extract common IR.
- Return meaningful errors.
- Respect cancellation contexts.
- Handle invalid or partially written source files gracefully.

The Go adapter must serve as the reference implementation.

Do not create separate interfaces for each language unless a genuine architectural requirement justifies it.

---

# 8. Language Detection and Registry

Improve the existing registry and detector.

## Registry responsibilities

- Register language adapters.
- Maintain language identifiers.
- Maintain extension mappings.
- Maintain filename mappings where required.
- Prevent conflicting registrations.
- Expose safe lookup methods.

## Detector responsibilities

The detector should identify languages using:

1. Filename mappings.
2. File extensions.
3. Shebang detection, where appropriate.

It must distinguish:

- Supported language.
- Recognized but unsupported language.
- Unknown language.

Unknown and unsupported files must not crash repository analysis.

Detection must not be confused with successful parsing.

## Required tests

Test:

- `.go`
- `.js`
- `.jsx`
- `.ts`
- `.tsx`
- `.py`
- `.pyw`
- Unsupported extensions.
- Unknown extensions.
- Filenames without extensions.
- Shebang-based detection.

---

# 9. Language-Specific Implementation Requirements

## 9.1 Go adapter

The existing Go parser is already implemented using Go's native AST packages.

Reuse the existing implementation wherever practical.

Do not build a second independent Go parser.

Required work:

- Fix interface compatibility.
- Integrate the existing Go parser into the adapter.
- Convert existing parsed structures into the common IR.
- Extract functions, methods, imports, and source locations.
- Preserve existing metrics where possible.
- Ensure existing Go analysis results remain functional.

Relevant existing file:

`internal/parser/go_parser.go`

Reference adapter:

`internal/language/golang/analyzer.go`

## 9.2 JavaScript adapter

Implement JavaScript parsing using a suitable maintained AST parser.

Required extraction:

- Functions.
- Arrow functions.
- Classes.
- Methods.
- Variables.
- Constants.
- Imports.
- Exports.
- Module information.
- Source locations.

Support common JavaScript module syntax.

Do not attempt to execute JavaScript.

## 9.3 TypeScript adapter

Implement TypeScript parsing using a TypeScript-compatible AST parser.

Required extraction:

- Functions.
- Classes.
- Interfaces.
- Type aliases.
- Enums.
- Methods.
- Variables.
- Imports.
- Exports.
- Source locations.

Support `.ts` and `.tsx`, along with the other listed TypeScript extensions.

Do not treat TypeScript as ordinary JavaScript and silently discard type-level information.

## 9.4 Python adapter

Implement Python parsing using a suitable maintained parser.

Required extraction:

- Functions.
- Async functions.
- Classes.
- Methods.
- Variables.
- Imports.
- Module-level declarations.
- Source locations.

Support Python's import syntax and nested declarations.

Do not execute Python files during analysis.

---

# 10. Parser Technology Selection

Before introducing parser dependencies, evaluate the available options.

Consider:

- Parser maturity.
- Maintenance status.
- License.
- Performance.
- Memory usage.
- AST completeness.
- Compatibility with the project's Go version.
- Ease of deployment.
- Dependency footprint.

Possible approaches include:

- Native Go AST for Go.
- A maintained Go-compatible JavaScript/TypeScript parser.
- Tree-sitter-based parsing where it provides a practical advantage.
- A maintained Python grammar/parser implementation.

Tree-sitter is an option, not an automatic requirement.

Do not introduce a large dependency merely because it is popular.

Do not use a parser that requires executing the analyzed project's source code.

Document the selected parser and the reasoning behind the choice for every language.

Avoid introducing unnecessary external services or network dependencies at analysis runtime.

---

# 11. Analysis Orchestrator Integration

Review and complete:

`internal/analyzer/orchestrator.go`

The orchestrator should:

1. Receive scanned source files.
2. Detect the language.
3. Find the corresponding adapter.
4. Parse the source.
5. Convert the result into IR.
6. Collect successful results.
7. Report file-specific errors.
8. Respect context cancellation.
9. Handle worker-pool limits safely.

## Reliability requirements

- Zero-worker configurations must not deadlock.
- One malformed source file must not terminate the entire repository analysis.
- Parsing failures must be visible in diagnostics.
- Context cancellation must stop unnecessary work.
- Worker count must be bounded.
- Memory usage must be controlled for large repositories.
- Partial analysis results must be distinguishable from complete results.

The orchestrator must not silently discard important errors.

---

# 12. CLI Integration

The existing CLI currently uses a Go-specific pipeline.

Refactor the CLI to use the common multi-language analysis pipeline.

Preserve:

- Existing command-line options.
- Existing output formats.
- Existing Go analysis behavior.
- Existing report generation functionality.

The user should be able to run CodeScope against a mixed-language repository without manually specifying each language.

Example:

`codescope analyze ./my-project`

The CLI should report:

- Files discovered.
- Files analyzed.
- Files skipped.
- Languages detected.
- Parsing failures.
- Analysis duration.
- Final report location.

The exact CLI output should follow existing project conventions.

Do not break existing commands or flags.

---

# 13. Backward Compatibility

This is a critical requirement.

The existing Go analysis functionality must continue to work.

Before implementing multi-language support:

1. Establish the current test baseline.
2. Record the existing Go analysis behavior.
3. Identify existing report structures.
4. Identify any public or externally consumed data formats.

After implementation:

- Existing Go repositories must still analyze correctly.
- Existing CLI commands must continue working.
- Existing reports must retain their established fields and meanings.
- New language support must not introduce regressions in Go analysis.

If a breaking change is genuinely necessary, document it and explain why before implementing it.

---

# 14. Performance and Resource Management

CodeScope should remain practical on ordinary developer laptops.

Requirements:

- Use bounded worker pools.
- Avoid unnecessary AST retention after IR extraction.
- Avoid repeatedly parsing the same file without a reason.
- Respect existing cache functionality.
- Avoid loading entire repositories into memory unnecessarily.
- Support context cancellation.
- Avoid unbounded goroutine creation.
- Avoid unnecessary dependency downloads during analysis.
- Provide useful diagnostics when resource limits are reached.

The system should be designed to scale without requiring expensive infrastructure.

Do not introduce cloud processing or paid APIs.

---

# 15. Security Requirements

CodeScope is a static-analysis tool.

It must never:

- Execute analyzed source code.
- Run scripts from analyzed repositories.
- Automatically install project dependencies.
- Execute package lifecycle scripts.
- Execute build commands from analyzed repositories.
- Run arbitrary plugins from analyzed repositories.
- Send source code to external services.
- Make network requests simply to resolve dependencies.

Treat repository contents as untrusted input.

Parser errors, malformed files, unusual file sizes, and deeply nested structures must be handled safely.

Any future dependency-resolution feature must have an explicit security design.

---

# 16. Testing Requirements

Testing is mandatory.

Every language adapter must have unit tests.

## Required test categories

### Language detection

- Extension detection.
- Filename detection.
- Shebang detection.
- Unsupported languages.
- Unknown files.

### Parsing

- Valid source code.
- Invalid source code.
- Empty source files.
- Multiple declarations.
- Nested declarations.
- Imports.
- Exports.
- Source locations.

### IR extraction

- Correct symbol kinds.
- Correct visibility.
- Correct parent-child relationships.
- Correct import representation.
- Correct language identification.
- Correct source locations.

### Orchestrator

- Single-file analysis.
- Mixed-language analysis.
- Unsupported files.
- Parser failures.
- Context cancellation.
- Worker-pool behavior.
- Partial results.

### Regression

- Existing Go projects.
- Existing Go metrics.
- Existing reports.
- Existing CLI commands.

## Integration test example

Create a small test repository containing:

- One Go file.
- One JavaScript file.
- One TypeScript file.
- One Python file.

Run a single CodeScope analysis command against it.

Verify that all four files are detected, parsed, converted into IR, and included in the resulting analysis.

Do not mark the feature complete merely because the code compiles.

---

# 17. Implementation Phases

Implement this feature incrementally.

## Phase 0 — Repository audit

- Inspect the entire existing architecture.
- Run the current test suite.
- Run the current build.
- Identify compile errors.
- Identify duplicated logic.
- Document the current pipeline.
- Identify existing functionality that must be preserved.

**Deliverable:** Repository audit and implementation plan.

Do not start large-scale refactoring before completing this phase.

## Phase 1 — Core architecture

- Fix the Analyzer interface.
- Improve registry lookup.
- Complete extension-based detection.
- Review and improve IR definitions.
- Add foundational unit tests.

**Deliverable:** Working language abstraction, registry, and detector.

## Phase 2 — Complete Go adapter

- Integrate existing Go parser.
- Implement IR conversion.
- Add adapter tests.
- Verify existing Go functionality.

**Deliverable:** Fully functioning Go adapter.

This phase must be completed before introducing additional language adapters.

## Phase 3 — Orchestrator

- Complete file processing.
- Implement safe worker-pool behavior.
- Integrate detection and adapter lookup.
- Collect IR.
- Surface diagnostics.
- Add integration tests.

**Deliverable:** Language-independent parsing pipeline working with Go.

## Phase 4 — JavaScript and TypeScript

- Evaluate and select parser technology.
- Implement JavaScript adapter.
- Implement TypeScript adapter.
- Add unit and integration tests.

**Deliverable:** Working JavaScript and TypeScript analysis.

## Phase 5 — Python

- Select parser technology.
- Implement Python adapter.
- Extract supported declarations and imports.
- Add tests.

**Deliverable:** Working Python analysis.

## Phase 6 — CLI and reporting integration

- Connect the common orchestrator to the CLI.
- Preserve existing Go reports.
- Add multi-language reporting.
- Display language-specific file statistics.
- Display unsupported and failed files.

**Deliverable:** End-to-end multi-language CodeScope analysis.

## Phase 7 — Hardening

- Performance testing.
- Memory testing.
- Error handling.
- Security review.
- Regression testing.
- Documentation.

**Deliverable:** Production-quality initial multi-language implementation.

---

# 18. Acceptance Criteria

The feature is complete only when all the following conditions are satisfied.

- [ ] Go adapter implements the common interface.
- [ ] Existing Go parser is reused.
- [ ] Registry supports language and extension lookups.
- [ ] Detector correctly identifies supported languages.
- [ ] JavaScript parsing works.
- [ ] TypeScript parsing works.
- [ ] Python parsing works.
- [ ] All adapters generate the common IR.
- [ ] The orchestrator processes mixed-language repositories.
- [ ] The CLI uses the new common pipeline.
- [ ] Existing Go analysis remains functional.
- [ ] Existing reporting functionality remains functional.
- [ ] Parser errors are surfaced as diagnostics.
- [ ] Unsupported files do not crash analysis.
- [ ] Context cancellation works.
- [ ] Worker-pool behavior is safe.
- [ ] Unit tests pass.
- [ ] Integration tests pass.
- [ ] Regression tests pass.
- [ ] Documentation is updated.

A language must not be advertised as supported until its adapter has working parsing, IR extraction, and tests.

---

# 19. Out of Scope

The following features are not part of this implementation:

- AI-powered code explanations.
- AI-generated refactoring.
- Automatic code modification.
- Automatic dependency installation.
- Runtime code execution.
- Full semantic type checking.
- Compiler-level diagnostics.
- Automatic vulnerability remediation.
- Cloud-based analysis.
- New frontend redesign.
- New billing or subscription features.

These can be considered separately after the multi-language foundation is stable.

---

# 20. Documentation Requirements

Update the project documentation to explain:

- Supported languages.
- Supported file extensions.
- Architecture overview.
- Language adapter interface.
- IR structure.
- Parser technology used.
- How to add another language.
- Current limitations.
- Installation and usage.
- Testing instructions.

Include an architecture diagram in the README.

Do not claim support for language features that have not actually been implemented.

---

# 21. Instructions for Antigravity

You are working on an existing software project, not creating a new one.

Follow these instructions strictly:

1. Inspect the existing repository before making changes.
2. Do not rewrite the project from scratch.
3. Do not delete existing functionality to simplify implementation.
4. Do not replace working code without a clear technical reason.
5. Preserve existing Go analysis behavior.
6. Reuse existing implementations wherever practical.
7. Follow the project's existing coding conventions.
8. Avoid unnecessary dependencies.
9. Do not introduce paid APIs or cloud services.
10. Never execute source code from analyzed repositories.
11. Write tests alongside implementation.
12. Do not mark a phase complete until its acceptance criteria are verified.
13. Document significant architectural decisions.
14. Report incomplete functionality honestly.
15. Never use placeholder implementations and describe them as completed features.

## Required working method

Work phase by phase.

At the beginning of each phase:

- Explain the current state.
- Identify the files that need modification.
- Explain the proposed changes.
- Identify risks and backward-compatibility concerns.

Then implement that phase.

After implementation:

- Run relevant tests.
- Run the project build.
- Fix regressions.
- Summarize files changed.
- Explain architectural decisions.
- Report remaining issues.

Do not move to the next phase if the current phase has unresolved critical failures.

If an architectural decision is unclear, stop and explain the alternatives rather than making a destructive assumption.

## Final delivery report

At completion, provide:

1. Implemented features.
2. Supported languages and constructs.
3. Files created.
4. Files modified.
5. Dependencies added and why.
6. Tests executed and their actual results.
7. Build status.
8. Performance considerations.
9. Security considerations.
10. Known limitations.
11. Remaining technical debt.

**Definition of success:** CodeScope can analyze a mixed Go, JavaScript, TypeScript, and Python repository through one unified pipeline, with language-specific parsing adapters and a common IR, without breaking existing Go functionality.