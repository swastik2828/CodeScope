# CodeScope
**Understand any codebase at a glance.**

CodeScope is a static analysis and codebase intelligence CLI built in Go. It automatically maps repository architecture, dependencies, complexity, and potential structural issues without executing any code.

![Demo GIF Placeholder]

## Features
* **Architecture Mapping:** Automatically detects project structures and module boundaries.
* **Dependency Graph:** Builds a directed graph of all internal dependencies.
* **Cycle Detection:** Identifies critical architectural flaws like circular dependencies.
* **Complexity Metrics:** Calculates lines of code, function counts, and cyclomatic complexity.
* **Health Score:** Generates a deterministic codebase health rating.
* **Interactive Reports:** Outputs a standalone, heavily styled HTML dashboard.

## Installation
Ensure you have Go 1.21+ installed, then build the binary:
```bash
go build -o codescope ./cmd/codescope
sudo mv codescope /usr/local/bin/