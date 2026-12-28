# CodeScope

**Understand any codebase at a glance.**

CodeScope is an open-source **static analysis and codebase intelligence CLI built with Go**.

It analyzes a codebase without executing the application and transforms raw source code into useful insights about **architecture, dependencies, complexity, structural issues, and overall codebase health**.

Whether you're exploring an unfamiliar GitHub repository, reviewing your own project, or trying to understand how a codebase is structured, CodeScope gives you a high-level view in seconds.

---

## ✨ Features

### 🏗️ Architecture Mapping

Automatically analyzes the repository structure and identifies project and module boundaries, helping you understand how the codebase is organized.

### 🕸️ Dependency Graph

Builds a directed graph of internal dependencies to show how different files and modules are connected.

This makes it easier to identify tightly coupled areas and understand dependency relationships.

### 🔄 Circular Dependency Detection

Detects circular dependency chains that can create architectural problems and make a codebase harder to maintain.

### 📊 Complexity Metrics

CodeScope calculates useful structural metrics including:

* Lines of code
* File counts
* Function counts
* Cyclomatic complexity
* Dependency information
* Structural relationships

### ❤️ Codebase Health Score

Generates a deterministic health score based on the characteristics identified during analysis.

The score provides a quick way to understand the overall structural condition of a project.

### 📑 Interactive HTML Reports

Generate a standalone, heavily styled HTML dashboard containing the analysis results.

Instead of dealing with raw terminal output, you can explore your codebase through a visual report.

---

## 🚀 Why CodeScope?

Large codebases can become difficult to understand.

Before modifying an unfamiliar repository, developers often need to answer questions like:

* How is this project structured?
* Which modules depend on each other?
* Are there circular dependencies?
* Which areas are the most complex?
* How large is the codebase?
* How many functions and files does it contain?
* What does the overall architecture look like?
* Is the codebase structurally healthy?

CodeScope attempts to answer these questions automatically.

**Understand the codebase before changing the codebase.**

---

## 📦 Installation

### Prerequisites

Make sure you have **Go 1.26 or later** installed.

Check your Go version:

```bash
go version
```

### Build from source

Clone the repository:

```bash
git clone https://github.com/swastik2828/CodeScope.git
cd CodeScope
```

Build CodeScope:

```bash
go build -o codescope ./cmd/codescope
```

You can then run the binary directly:

```bash
./codescope
```

Optionally, move it into your PATH:

```bash
sudo mv codescope /usr/local/bin/
```

You can now use:

```bash
codescope
```

---

# 🔍 Usage

CodeScope supports analyzing both **local projects** and **GitHub repositories**.

## Analyze a Local Project

Navigate to the project you want to analyze and run:

```bash
./codescope analyze .
```

Or, if CodeScope is available globally:

```bash
codescope analyze .
```

You can also provide a specific local project path:

```bash
codescope analyze /path/to/project
```

---

## 🌐 Analyze a GitHub Repository

You don't need to manually clone a repository before analyzing it.

Use:

```bash
./codescope analyze github.com/[user]/repo_name
```

For example:

```bash
./codescope analyze github.com/swastik2828/CLI-to-do
```

CodeScope will retrieve the repository and analyze its codebase.

This makes it possible to quickly inspect repositories directly from the command line.

---

# 📈 What CodeScope Analyzes

The analysis pipeline examines multiple aspects of a repository:

```text
Repository
    │
    ├── Architecture
    │
    ├── Files & Modules
    │
    ├── Dependencies
    │
    ├── Dependency Cycles
    │
    ├── Functions
    │
    ├── Complexity
    │
    └── Codebase Health
```

The collected information is then processed to generate a structured analysis and visual report.

---

# 📊 Reports

After analysis, CodeScope generates an interactive HTML report containing the discovered information.

The report is designed to provide a more useful representation of the repository than simple terminal statistics.

It brings together:

* Repository structure
* File information
* Dependency relationships
* Dependency cycles
* Complexity metrics
* Codebase statistics
* Health evaluation

---

# 🧠 How It Works

CodeScope follows a static-analysis approach.

It **does not execute the application being analyzed**.

### Multi-Language Architecture

```text
Repository
    │
    ▼
File Scanner & Ignore Filter (internal/scanner)
    │
    ▼
Language Detector (filename → extension → shebang)
    │
    ▼
Language Registry (internal/language)
    │
    ▼
Language-Specific Adapters
  ├── Go         (internal/language/golang     → native go/ast via internal/parser)
  ├── JavaScript (internal/language/javascript → pure-Go AST parser via internal/language/jsts)
  ├── TypeScript (internal/language/typescript → pure-Go AST parser via internal/language/jsts)
  └── Python     (internal/language/python     → pure-Go indentation-aware parser)
    │
    ▼
Common Intermediate Representation (internal/ir)
    │
    ▼
Analysis Orchestrator (internal/analyzer — bounded worker pool, timeouts, diagnostics)
    │
    ▼
Dependency Graph, Cycle Detection, Complexity & Health Metrics
    │
    ▼
JSON / Interactive HTML Reports (internal/report)
```

### Supported Languages

| Language | Extensions | Parser | Extracted Constructs |
|---|---|---|---|
| Go | `.go` | Native Go stdlib (`go/parser`, `go/ast`, `go/token`) | Package, functions, methods, structs, interfaces, type aliases, constants, variables, imports, exports, complexity, locations, line metrics |
| JavaScript | `.js`, `.jsx`, `.mjs`, `.cjs` | Pure-Go AST parser (zero CGO) | Functions, arrow functions, classes, methods, constants, variables, ESM/CommonJS imports & exports, complexity, locations, line metrics |
| TypeScript | `.ts`, `.tsx`, `.mts`, `.cts` | Pure-Go TypeScript AST parser (zero CGO) | All JS constructs plus interfaces, type aliases, enums, namespaces, visibility modifiers (`public`/`private`/`protected`) |
| Python | `.py`, `.pyw` | Pure-Go indentation-aware parser (zero CGO) | Functions, `async def`, classes, methods, module/class variables & constants, imports (`import`, `from ... import ...`), `__all__` exports, visibility conventions, complexity, locations, line metrics |

### Language Adapter Interface & IR

Every language adapter implements `language.Analyzer` (`internal/language/language.go`):

- `Definitions() LanguageDefinition` — language ID, display name, extensions, filenames, parser type, and capability flags.
- `Parse(ctx context.Context, source []byte) (*ParsedUnit, error)` — parses source code safely with context cancellation.
- `Extract(ctx context.Context, parsed *ParsedUnit) (*ir.File, error)` — converts the parsed representation into the normalized IR (`internal/ir/models.go`).

To add another language:

1. Create a package under `internal/language/<lang>/` implementing `language.Analyzer`.
2. Reuse `ir.File`, `ir.Symbol`, `ir.Import`, `ir.Export`, `ir.Dependency`, `ir.Location`, and `ir.CountLines`.
3. Register the adapter in `analyzer.NewDefaultRegistry()` (`internal/analyzer/pipeline.go`).
4. Add unit and integration tests covering valid code, malformed input, empty files, and context cancellation.

### Current Limitations

- JavaScript, TypeScript, and Python adapters use pure-Go structural parsers (zero external dependencies, zero CGO) rather than full compiler grammars; obscure syntax edge cases may not be modeled completely.
- Semantic type checking, full cross-file symbol resolution, and runtime execution analysis are out of scope.
- `internal/language/treesitter` is reserved as an optional placeholder for future CGO-based Tree-sitter bindings and is not active.

### Testing

Run the full test suite (including race detection) and static checks:

```bash
go test -race ./...
go vet ./...
go build ./...
```

---

# 🛠️ Technology

CodeScope is primarily built with:

* **Go**
* Static Analysis
* Graph Algorithms
* Dependency Analysis
* Cyclomatic Complexity
* CLI Engineering
* HTML/CSS/JavaScript for reports

The project is intentionally built as a CLI so that codebase analysis can become part of a developer's normal workflow.

---

# 🎯 Use Cases

CodeScope can be useful for:

### 👨‍💻 Developers

Quickly understand an unfamiliar repository before making changes.

### 🔎 Code Reviews

Get additional architectural context when reviewing a project.

### 🏢 Large Projects

Identify dependency relationships and potentially problematic structures.

### 🎓 Learning

Study how real-world repositories are organized and connected.

### 🌐 Open Source Exploration

Analyze public GitHub repositories without manually downloading them first.

### 🧹 Refactoring

Identify complex areas and structural relationships that may require attention.

---

# 🗺️ Roadmap

CodeScope is actively evolving.

Potential areas for future development include:

* [ ] Deeper language-specific static analysis
* [ ] More advanced architecture detection
* [ ] Improved dependency visualization
* [ ] More sophisticated health scoring
* [ ] Dead-code detection
* [ ] Technical-debt indicators
* [ ] Security-oriented analysis
* [ ] Additional complexity metrics
* [ ] More detailed module-level insights
* [ ] Improved report customization
* [ ] Support for additional programming languages

Have an idea?

**Open an issue and suggest it.**

---

# 🤝 Contributing

Contributions are welcome!

If you'd like to improve CodeScope:

1. Fork the repository
2. Create a feature branch

```bash
git checkout -b feature/my-feature
```

3. Make your changes
4. Test your changes
5. Commit your work

```bash
git commit -m "feat: add my feature"
```

6. Push your branch

```bash
git push origin feature/my-feature
```

7. Open a Pull Request

Before submitting a PR, please make sure your changes are focused, documented where necessary, and don't break existing functionality.

---

# 🐛 Reporting Issues

Found a bug or unexpected analysis result?

Please open a GitHub issue and include:

* Operating system
* Go version
* CodeScope version/commit
* Command used
* Repository or project type being analyzed
* Expected behavior
* Actual behavior
* Relevant error output

The more context you provide, the easier it is to reproduce and fix the problem.

---

# ⭐ Support the Project

If CodeScope is useful to you, consider:

⭐ Starring the repository
🐛 Reporting bugs
💡 Suggesting features
🔧 Contributing code
📢 Sharing the project

Every contribution helps improve the project.

---

## 📄 License

CodeScope is licensed under the MIT License.

See the [LICENSE](LICENSE) file for details.

---

## 🔗 Links

**Repository:**
https://github.com/swastik2828/CodeScope

**Author:**
https://github.com/swastik2828

---

> **CodeScope — Understand any codebase at a glance.**
