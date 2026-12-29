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

Generate self-contained, heavily styled HTML dashboards containing the analysis results:

* **Multi-language color coding & dynamic themes** — distinct colors for Go, JavaScript, TypeScript, Python, Java, C/C++, C#, Rust, PHP, Ruby, Kotlin, Swift, SQL, Shell, HTML, CSS, and more, with UI accents that adapt to the dominant or filtered language
* **Dynamic graph legend & language breakdown** — proportional stacked bar, clickable language chips, and an interactive legend that filters the dependency graph live
* **Color-coded file explorer & details** — language badges in the inventory table and language-tinted function/detail cards
* **High-contrast Health Score card** — semantic color readout with progress bar and confidence indicator
* **Offline-ready & downloadable** — JSON data is safely embedded directly in `index.html` (no `file://` CORS issues), with one-click **Download HTML** and **Download JSON** buttons in the sidebar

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

Optionally, install it into a directory on your `PATH` so you can run `codescope` globally:

```bash
# User-local install (no sudo required if ~/.local/bin is on your PATH)
go build -o ~/.local/bin/codescope ./cmd/codescope

# Or system-wide install
sudo mv codescope /usr/local/bin/
```

When you pull or make future changes, re-run the build command above to update the installed binary.

You can now use:

```bash
codescope analyze .
```

---

# 🔍 Usage

CodeScope supports analyzing both **local projects** and **GitHub repositories**.

Pass **one target** per command: `.` (or a local path) for a local folder, **or** a GitHub repository. Flags can be placed either before or after the target.

## Analyze a Local Project

Navigate to the project you want to analyze and run:

```bash
codescope analyze .
```

Or specify a local project path:

```bash
codescope analyze /path/to/project
```

Running `codescope analyze` with no target defaults to `.`.

---

## 🌐 Analyze a GitHub Repository

You don't need to manually clone a repository before analyzing it. All of these formats are supported:

```bash
codescope analyze https://github.com/swastik2828/CLI-to-do
codescope analyze https://github.com/swastik2828/CLI-to-do/tree/main
codescope analyze github.com/swastik2828/CLI-to-do
codescope analyze swastik2828/CLI-to-do
codescope analyze git@github.com:swastik2828/CLI-to-do.git
```

CodeScope automatically clones (or downloads a zip archive of) the repository into a temporary directory, resolves the repository's default branch (or the branch in `--branch` / `/tree/<branch>`), and analyzes it. Query strings (`?tab=...`) and URL fragments (`#...`) are stripped automatically; quote URLs containing `?` or `&` in your shell.

## Save Reports to a Custom Local Folder

Use `--out` (or `-o`) to save `analysis.json`, `index.html`, and standalone `codescope-report.html` directly to any local directory (`~/` is expanded automatically):

```bash
codescope analyze . --out ~/Downloads/my-project-report
codescope analyze https://github.com/owner/repo -o ~/Downloads/repo-report
```

## CLI Flags

| Flag | Default | Description |
|---|---|---|
| `--branch <name>` | *(repo default / URL branch)* | Branch to analyze for GitHub repositories |
| `--format <fmt>` | `html` | Output format (`html`, `html-single`, `json`) |
| `--out <dir>`, `-o <dir>` | `.codescope/report` | Local output directory for report files (skips `.codebase/` mirroring when set) |
| `--ci` | `false` | Enable CI mode (exits with code `2` if health score is below threshold) |

> Passing `.` together with a GitHub URL returns a usage error instead of silently analyzing `.`.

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

After analysis, CodeScope generates both a machine-readable JSON report and an interactive HTML dashboard containing:

* Repository structure & language breakdown (with color-coded bar and clickable filter chips)
* File inventory with language badges & per-file detail views
* Interactive dependency graph with dynamic per-language legend, edge direction legend (`#06b6d4` outbound, `#a855f7` inbound), search, zoom, and filtering
* Dependency cycles & architectural issues
* Complexity metrics & codebase statistics
* High-contrast Health Score card with progress bar and confidence score

### Output Locations

* **Default:** `./.codescope/report/` relative to the directory where you ran `codescope` (also mirrored to `./.codebase/` and `./.codebase/report/`).
* **Custom (`--out` / `-o`):** writes `analysis.json`, `index.html`, and standalone `codescope-report.html` directly to the specified folder without mirroring to `./.codebase/`.
* At the end of every run, CodeScope prints the exact **absolute paths** to the generated `HTML report` and `JSON report`.

### Offline Viewing & Downloads

* Generated `index.html` files embed the analysis JSON safely (with `</` escaped so embedded code snippets never break HTML parsing), so you can double-click them directly via `file://` with no local server required.
* Use the **Download HTML** and **Download JSON** buttons in the dashboard sidebar to save a standalone `codescope-report.html` or `analysis.json` from the browser at any time.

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
| JavaScript | `.js`, `.jsx`, `.mjs`, `.cjs` | Pure-Go AST parser (zero CGO, JSX-aware lexer) | Functions, nested functions, arrow functions, async functions, classes, methods (including arrow-function fields), constants, variables, comma-separated declarations, ESM/CommonJS imports & exports (with named import/re-export lists and `export default`), complexity, locations, line metrics |
| TypeScript | `.ts`, `.tsx`, `.mts`, `.cts` | Pure-Go TypeScript AST parser (zero CGO, TSX-aware lexer) | All JS constructs plus interfaces (including generic constraints), type aliases, enums & `const enum`, namespaces & `declare module`, abstract classes/methods, object return types, visibility modifiers (`public`/`private`/`protected`), JSX/TSX tags, fragments, generic JSX elements, NodeNext `.js -> .ts` import resolution |
| Python | `.py`, `.pyw` | Pure-Go indentation-aware parser (zero CGO) | Functions, `async def`, nested functions/classes, lambda assignments, single-line `def`/`class` suites, PEP 695 generic headers, classes, methods, module/class variables & constants, decorators, imports (`import`, `from ... import ...` with relative member resolution), `__all__` exports, visibility conventions, string-safe complexity, locations, `"""`/`'''` line metrics |

### Language Adapter Interface & IR

Every language adapter implements `language.Analyzer` (`internal/language/language.go`):

- `Definitions() LanguageDefinition` — language ID, display name, extensions, filenames, parser type, and capability flags.
- `Parse(ctx context.Context, source []byte) (*ParsedUnit, error)` — parses source code safely with context cancellation.
- `Extract(ctx context.Context, parsed *ParsedUnit) (*ir.File, error)` — converts the parsed representation into the normalized IR (`internal/ir/models.go`).

Adapters whose parsing depends on the file path/extension (such as the JS/TS adapters distinguishing `.jsx`/`.tsx` from `.js`/`.ts`) can optionally implement `language.PathAwareAnalyzer` (`ParseFile(ctx context.Context, path string, source []byte)`), which the orchestrator calls automatically when available.

To add another language:

1. Create a package under `internal/language/<lang>/` implementing `language.Analyzer`.
2. Reuse `ir.File`, `ir.Symbol`, `ir.Import`, `ir.Export`, `ir.Dependency`, `ir.Location`, and `ir.CountLines`.
3. Register the adapter in `analyzer.NewDefaultRegistry()` (`internal/analyzer/pipeline.go`).
4. Add unit and integration tests covering valid code, malformed input, empty files, and context cancellation.

### Unsupported Languages, Diagnostics & Reliability

- **Detection vs support:** The detector recognizes additional extensions (e.g., `.java`, `.c`, `.cpp`, `.rs`, `.php`, `.cs`, `.rb`, `.kt`, `.swift`, `.sql`, `.sh`, `.html`, `.css`) and filenames (`Dockerfile`, `Makefile`), but reports them as **recognized and unsupported** rather than analyzing them or silently skipping them.
- **Per-file isolation:** Syntax errors, binary files (NUL bytes), oversized files, timeouts, and read errors are isolated per file and recorded with language, stage, category, status (`failed`/`partial`/`skipped`), and `line:col` location when available. Invalid UTF-8 files are flagged as `partial`.
- **Go module resolution:** When `go.mod` is present, Go import edges match against the module path to avoid false collisions with standard library packages.
- **Rich JSON & HTML reports:** Both formats include `supportedFiles`, `unsupportedFiles`, `unknownFiles`, `languagesDetected`, per-language structural stats (`functions`, `methods`, `classes`, `structs`, `interfaces`, `enums`, `typeAliases`, `imports`, `exports`, `complexity`), `diagnostics`, `skipped` details, and a partial-analysis warning banner in the dashboard.

### Current Limitations

- JavaScript, TypeScript, and Python adapters use pure-Go structural parsers (zero external dependencies, zero CGO) rather than full compiler grammars; obscure syntax edge cases (such as Python 3.12 PEP 701 f-strings containing unescaped matching quotes inside `{...}`, or dynamically computed `import()`/`require()` paths) may not be modeled completely.
- Semantic type checking, full cross-file symbol resolution, and runtime execution analysis are out of scope.
- `internal/language/treesitter` is reserved as an optional placeholder for future CGO-based Tree-sitter bindings and is not active.

### Testing

Run the full test suite (including race detection), static checks, and build verification:

```bash
go test ./...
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
