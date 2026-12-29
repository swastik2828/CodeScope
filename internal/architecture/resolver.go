package architecture

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/swastik2828/CodeScope/internal/graph"
	"github.com/swastik2828/CodeScope/internal/ir"
)

// goStdlibTop lists Go standard library top-level package prefixes so imports without
// a go.mod match can still be accurately classified as stdlib vs external/unresolved.
var goStdlibTop = map[string]bool{
	"archive": true, "bufio": true, "bytes": true, "cmp": true, "compress": true,
	"container": true, "context": true, "crypto": true, "database": true, "debug": true,
	"embed": true, "encoding": true, "errors": true, "expvar": true, "flag": true,
	"fmt": true, "go": true, "hash": true, "html": true, "image": true, "index": true,
	"io": true, "iter": true, "log": true, "maps": true, "math": true, "mime": true,
	"net": true, "os": true, "path": true, "plugin": true, "reflect": true,
	"regexp": true, "runtime": true, "slices": true, "sort": true, "strconv": true,
	"strings": true, "structs": true, "sync": true, "syscall": true, "testing": true,
	"text": true, "time": true, "unicode": true, "unique": true, "unsafe": true, "weak": true,
}

// pythonStdlib lists common Python standard library top-level modules.
var pythonStdlib = map[string]bool{
	"abc": true, "argparse": true, "ast": true, "asyncio": true, "base64": true,
	"bisect": true, "builtins": true, "calendar": true, "codecs": true, "collections": true,
	"concurrent": true, "configparser": true, "contextlib": true, "contextvars": true,
	"copy": true, "csv": true, "ctypes": true, "dataclasses": true, "datetime": true,
	"decimal": true, "difflib": true, "email": true, "encodings": true, "enum": true,
	"errno": true, "fcntl": true, "filecmp": true, "fnmatch": true, "fractions": true,
	"ftplib": true, "functools": true, "gc": true, "getpass": true, "gettext": true,
	"glob": true, "gzip": true, "hashlib": true, "heapq": true, "hmac": true,
	"html": true, "http": true, "importlib": true, "inspect": true, "io": true,
	"ipaddress": true, "itertools": true, "json": true, "keyword": true, "linecache": true,
	"locale": true, "logging": true, "lzma": true, "math": true, "mimetypes": true,
	"multiprocessing": true, "numbers": true, "operator": true, "os": true,
	"pathlib": true, "pdb": true, "pickle": true, "pkgutil": true, "platform": true,
	"posixpath": true, "pprint": true, "profile": true, "pstats": true, "queue": true,
	"random": true, "re": true, "reprlib": true, "resource": true, "runpy": true,
	"secrets": true, "select": true, "shlex": true, "shutil": true, "signal": true,
	"socket": true, "socketserver": true, "sqlite3": true, "ssl": true,
	"stat": true, "statistics": true, "string": true, "struct": true, "subprocess": true,
	"sys": true, "sysconfig": true, "tarfile": true, "tempfile": true, "textwrap": true,
	"threading": true, "time": true, "timeit": true, "tkinter": true, "token": true,
	"tokenize": true, "tomllib": true, "traceback": true, "tracemalloc": true, "types": true,
	"typing": true, "unittest": true, "urllib": true, "uuid": true, "venv": true,
	"warnings": true, "weakref": true, "webbrowser": true, "xml": true, "xmlrpc": true,
	"zipfile": true, "zipimport": true, "zlib": true, "zoneinfo": true, "__future__": true,
}

// ResolvedGraphs bundles both file-level and module-level dependency graphs built from IR.
type ResolvedGraphs struct {
	FileArchGraph   ArchGraph
	ModuleArchGraph ArchGraph
	FileGraph       *graph.Graph // Internal-only directed file graph (for SCC/metrics)
	ModuleGraph     *graph.Graph // Internal-only directed module graph (for SCC/metrics)
	FileByPath      map[string]*ir.File
	ModuleFiles     map[string][]*ir.File
	ModuleLang      map[string]string
	Summary         GraphSummary
	// Per-module raw resolved & external dependency sets
	ModuleExternalDeps map[string]map[string]struct{}
	ModuleAllRawEdges  []ArchEdge
	FileToModule       map[string]string
}

type tsConfigPaths struct {
	baseURL string
	paths   map[string][]string
}

// ResolveDependencies indexes IR files in O(F) and builds deterministic file- and module-level graphs.
func ResolveDependencies(repoRoot string, files []*ir.File) *ResolvedGraphs {
	goModule := readGoModulePath(repoRoot)
	tsCfg := readTSConfigPaths(repoRoot)

	rg := &ResolvedGraphs{
		FileGraph:          graph.NewGraph(),
		ModuleGraph:        graph.NewGraph(),
		FileByPath:         make(map[string]*ir.File, len(files)),
		ModuleFiles:        make(map[string][]*ir.File),
		ModuleLang:         make(map[string]string),
		ModuleExternalDeps: make(map[string]map[string]struct{}),
		FileToModule:       make(map[string]string, len(files)),
	}

	// Sort input files deterministically by path.
	sortedFiles := make([]*ir.File, len(files))
	copy(sortedFiles, files)
	sort.Slice(sortedFiles, func(i, j int) bool {
		return sortedFiles[i].Path < sortedFiles[j].Path
	})

	goDirFiles := make(map[string][]string)
	pySuffixIndex := make(map[string][]string)
	allPathSet := make(map[string]*ir.File, len(sortedFiles))

	for _, f := range sortedFiles {
		clean := filepath.ToSlash(f.Path)
		rg.FileByPath[clean] = f
		allPathSet[clean] = f
		mod := moduleDir(clean)
		rg.FileToModule[clean] = mod
		rg.ModuleFiles[mod] = append(rg.ModuleFiles[mod], f)
		if rg.ModuleLang[mod] == "" {
			rg.ModuleLang[mod] = f.Language
		} else if rg.ModuleLang[mod] != f.Language {
			rg.ModuleLang[mod] = "mixed"
		}
		if rg.ModuleExternalDeps[mod] == nil {
			rg.ModuleExternalDeps[mod] = make(map[string]struct{})
		}

		rg.FileGraph.EnsureNode(clean)
		rg.ModuleGraph.EnsureNode(mod)

		if f.Language == "go" && !isTestFile(clean) {
			dir := path.Dir(clean)
			if dir != "." {
				goDirFiles[dir] = append(goDirFiles[dir], clean)
			} else {
				goDirFiles["root"] = append(goDirFiles["root"], clean)
			}
		}
		if f.Language == "python" {
			base := strings.TrimSuffix(clean, ".py")
			segs := strings.Split(base, "/")
			for i := range segs {
				suffix := strings.Join(segs[i:], "/")
				pySuffixIndex[suffix] = append(pySuffixIndex[suffix], clean)
			}
		}
	}

	// Deduplicated arch node & edge maps.
	fileNodes := make(map[string]*ArchNode, len(sortedFiles))
	modNodes := make(map[string]*ArchNode, len(rg.ModuleFiles))
	fileEdges := make(map[string]*ArchEdge)
	modEdges := make(map[string]*ArchEdge)

	for _, f := range sortedFiles {
		clean := filepath.ToSlash(f.Path)
		mod := rg.FileToModule[clean]
		fileNodes[clean] = &ArchNode{
			ID:         clean,
			Name:       path.Base(clean),
			Type:       "file",
			Language:   f.Language,
			Path:       clean,
			Module:     mod,
			Lines:      f.Lines.Total,
			Complexity: f.Complexity,
			IsTest:     isTestFile(clean),
		}
	}

	for mod, mfiles := range rg.ModuleFiles {
		totalLines := 0
		totalComp := 0
		allTest := true
		for _, f := range mfiles {
			totalLines += f.Lines.Total
			totalComp += f.Complexity
			if !isTestFile(f.Path) {
				allTest = false
			}
		}
		modNodes[mod] = &ArchNode{
			ID:         mod,
			Name:       mod,
			Type:       "module",
			Language:   rg.ModuleLang[mod],
			Module:     mod,
			Lines:      totalLines,
			Complexity: totalComp,
			IsTest:     allTest,
		}
	}

	addFileEdge := func(from, to, edgeType string, res ResolutionStatus, raw string, line int) {
		if from == to {
			return
		}
		id := from + "->" + to + ":" + edgeType
		if existing, ok := fileEdges[id]; ok {
			existing.Weight++
			return
		}
		e := &ArchEdge{
			ID:         id,
			From:       from,
			To:         to,
			Type:       edgeType,
			Resolution: res,
			RawImport:  raw,
			Line:       line,
			Weight:     1,
		}
		fileEdges[id] = e
		rg.ModuleAllRawEdges = append(rg.ModuleAllRawEdges, *e)
		if res == ResolutionInternal {
			rg.FileGraph.AddEdge(from, to, edgeType, 1)
		}
	}

	addModEdge := func(from, to, edgeType string, res ResolutionStatus, raw string, line int) {
		if from == to {
			return
		}
		id := from + "->" + to + ":" + edgeType
		if existing, ok := modEdges[id]; ok {
			existing.Weight++
			return
		}
		modEdges[id] = &ArchEdge{
			ID:         id,
			From:       from,
			To:         to,
			Type:       edgeType,
			Resolution: res,
			RawImport:  raw,
			Line:       line,
			Weight:     1,
		}
		if res == ResolutionInternal {
			rg.ModuleGraph.AddEdge(from, to, edgeType, 1)
		}
	}

	ensureAuxNode := func(m map[string]*ArchNode, id, name, nodeType, lang string) {
		if _, ok := m[id]; ok {
			return
		}
		m[id] = &ArchNode{
			ID:       id,
			Name:     name,
			Type:     nodeType,
			Language: lang,
		}
	}

	for _, f := range sortedFiles {
		srcPath := filepath.ToSlash(f.Path)
		srcMod := rg.FileToModule[srcPath]
		srcDir := path.Dir(srcPath)

		for _, imp := range f.Imports {
			raw := strings.TrimSpace(imp.Source)
			if raw == "" {
				continue
			}

			targets, status := classifyAndResolveImport(srcPath, srcDir, f.Language, raw, imp.Names, goModule, tsCfg, allPathSet, goDirFiles, pySuffixIndex)
			edgeType := "import"
			switch status {
			case ResolutionInternal:
				srcIsTest := isTestFile(srcPath)
				for _, tgt := range targets {
					addFileEdge(srcPath, tgt, edgeType, ResolutionInternal, raw, imp.Location.StartLine)
					// Do not let test files create false production module-level coupling or cycles.
					if srcIsTest {
						continue
					}
					tgtMod := rg.FileToModule[tgt]
					if tgtMod != "" && tgtMod != srcMod {
						addModEdge(srcMod, tgtMod, "module_import", ResolutionInternal, raw, imp.Location.StartLine)
					}
				}
			case ResolutionStdlib:
				id := "std:" + f.Language + ":" + raw
				ensureAuxNode(fileNodes, id, raw, "stdlib", f.Language)
				ensureAuxNode(modNodes, id, raw, "stdlib", f.Language)
				addFileEdge(srcPath, id, edgeType, ResolutionStdlib, raw, imp.Location.StartLine)
				addModEdge(srcMod, id, "module_import", ResolutionStdlib, raw, imp.Location.StartLine)
				rg.ModuleExternalDeps[srcMod][id] = struct{}{}
			case ResolutionExternal:
				id := "ext:" + f.Language + ":" + externalPkgRoot(f.Language, raw)
				ensureAuxNode(fileNodes, id, externalPkgRoot(f.Language, raw), "external", f.Language)
				ensureAuxNode(modNodes, id, externalPkgRoot(f.Language, raw), "external", f.Language)
				addFileEdge(srcPath, id, edgeType, ResolutionExternal, raw, imp.Location.StartLine)
				addModEdge(srcMod, id, "module_import", ResolutionExternal, raw, imp.Location.StartLine)
				rg.ModuleExternalDeps[srcMod][id] = struct{}{}
			case ResolutionUnsupported:
				id := "unsup:" + f.Language + ":" + raw
				ensureAuxNode(fileNodes, id, raw, "unresolved", f.Language)
				ensureAuxNode(modNodes, id, raw, "unresolved", f.Language)
				addFileEdge(srcPath, id, edgeType, ResolutionUnsupported, raw, imp.Location.StartLine)
				addModEdge(srcMod, id, "module_import", ResolutionUnsupported, raw, imp.Location.StartLine)
			default: // ResolutionUnresolved
				id := "unres:" + f.Language + ":" + raw
				ensureAuxNode(fileNodes, id, raw, "unresolved", f.Language)
				ensureAuxNode(modNodes, id, raw, "unresolved", f.Language)
				addFileEdge(srcPath, id, edgeType, ResolutionUnresolved, raw, imp.Location.StartLine)
				addModEdge(srcMod, id, "module_import", ResolutionUnresolved, raw, imp.Location.StartLine)
			}
		}
	}

	// Tally incoming/outgoing counts on file and module nodes.
	for _, e := range fileEdges {
		if fn, ok := fileNodes[e.From]; ok {
			fn.OutgoingCount++
		}
		if tn, ok := fileNodes[e.To]; ok {
			tn.IncomingCount++
		}
		switch e.Resolution {
		case ResolutionInternal:
			rg.Summary.InternalDependencies++
		case ResolutionExternal:
			rg.Summary.ExternalDependencies++
		case ResolutionStdlib:
			rg.Summary.StdlibDependencies++
		case ResolutionUnresolved:
			rg.Summary.UnresolvedDependencies++
		case ResolutionUnsupported:
			rg.Summary.UnsupportedDeps++
		}
	}

	for _, e := range modEdges {
		if mn, ok := modNodes[e.From]; ok {
			mn.OutgoingCount++
		}
		if tn, ok := modNodes[e.To]; ok {
			tn.IncomingCount++
		}
	}

	rg.FileArchGraph = finalizeArchGraph(fileNodes, fileEdges)
	rg.ModuleArchGraph = finalizeArchGraph(modNodes, modEdges)
	rg.Summary.TotalFileNodes = len(rg.FileArchGraph.Nodes)
	rg.Summary.TotalFileEdges = len(rg.FileArchGraph.Edges)
	rg.Summary.TotalModuleNodes = len(rg.ModuleArchGraph.Nodes)
	rg.Summary.TotalModuleEdges = len(rg.ModuleArchGraph.Edges)
	rg.Summary.ConnectedComponents = len(rg.ModuleGraph.WeaklyConnectedComponents())
	return rg
}

func finalizeArchGraph(nodeMap map[string]*ArchNode, edgeMap map[string]*ArchEdge) ArchGraph {
	nodes := make([]ArchNode, 0, len(nodeMap))
	for _, n := range nodeMap {
		nodes = append(nodes, *n)
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].ID < nodes[j].ID
	})

	edges := make([]ArchEdge, 0, len(edgeMap))
	for _, e := range edgeMap {
		edges = append(edges, *e)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		return edges[i].Type < edges[j].Type
	})

	return ArchGraph{Nodes: nodes, Edges: edges}
}

func classifyAndResolveImport(
	srcPath, srcDir, lang, raw string,
	names []string,
	goModule string,
	tsCfg tsConfigPaths,
	allFiles map[string]*ir.File,
	goDirFiles map[string][]string,
	pySuffixIndex map[string][]string,
) ([]string, ResolutionStatus) {
	cleanImp := filepath.ToSlash(raw)
	switch lang {
	case "go":
		if goModule != "" && (cleanImp == goModule || strings.HasPrefix(cleanImp, goModule+"/")) {
			relDir := strings.TrimPrefix(cleanImp, goModule)
			relDir = strings.TrimPrefix(relDir, "/")
			if relDir == "" {
				relDir = "root"
			}
			if tgts, ok := goDirFiles[relDir]; ok && len(tgts) > 0 {
				var out []string
				for _, t := range tgts {
					if t != srcPath {
						out = append(out, t)
					}
				}
				if len(out) > 0 {
					sort.Strings(out)
					return out, ResolutionInternal
				}
			}
			return nil, ResolutionUnresolved
		}
		if isGoStdlib(cleanImp) {
			return nil, ResolutionStdlib
		}
		if strings.HasPrefix(cleanImp, "./") || strings.HasPrefix(cleanImp, "../") {
			relDir := path.Clean(path.Join(srcDir, cleanImp))
			if tgts, ok := goDirFiles[relDir]; ok && len(tgts) > 0 {
				sort.Strings(tgts)
				return tgts, ResolutionInternal
			}
			return nil, ResolutionUnresolved
		}
		// Heuristic: imports containing a dot in the first segment are third-party Go modules.
		firstSeg := strings.SplitN(cleanImp, "/", 2)[0]
		if strings.Contains(firstSeg, ".") {
			return nil, ResolutionExternal
		}
		return nil, ResolutionUnresolved

	case "javascript", "typescript":
		if strings.HasPrefix(cleanImp, "http://") || strings.HasPrefix(cleanImp, "https://") {
			return nil, ResolutionUnsupported
		}
		if strings.HasPrefix(cleanImp, "node:") {
			return nil, ResolutionStdlib
		}
		if strings.HasPrefix(cleanImp, "./") || strings.HasPrefix(cleanImp, "../") {
			base := path.Clean(path.Join(srcDir, cleanImp))
			if tgt, ok := resolveJSTSCandidate(base, srcPath, allFiles); ok {
				return []string{tgt}, ResolutionInternal
			}
			return nil, ResolutionUnresolved
		}
		// Try tsconfig.json path aliases if configured.
		if tgt, matched := resolveTSAlias(cleanImp, srcPath, tsCfg, allFiles); matched {
			if tgt != "" {
				return []string{tgt}, ResolutionInternal
			}
			return nil, ResolutionUnresolved
		}
		// Bare specifier -> external npm/node package.
		return nil, ResolutionExternal

	case "python":
		dotCount := 0
		for dotCount < len(cleanImp) && cleanImp[dotCount] == '.' {
			dotCount++
		}
		trimmed := cleanImp[dotCount:]
		relMod := strings.ReplaceAll(trimmed, ".", "/")

		if dotCount > 0 {
			baseDir := srcDir
			for up := 1; up < dotCount; up++ {
				baseDir = path.Dir(baseDir)
			}
			var candidates []string
			if relMod != "" {
				base := path.Clean(path.Join(baseDir, relMod))
				candidates = append(candidates, base+".py", base+"/__init__.py")
				for _, n := range names {
					sub := path.Clean(path.Join(base, n))
					candidates = append(candidates, sub+".py", sub+"/__init__.py")
				}
			} else {
				for _, n := range names {
					sub := path.Clean(path.Join(baseDir, n))
					candidates = append(candidates, sub+".py", sub+"/__init__.py")
				}
			}
			targets := matchExistingFiles(candidates, srcPath, "python", allFiles)
			if len(targets) > 0 {
				return targets, ResolutionInternal
			}
			return nil, ResolutionUnresolved
		}

		topPkg := strings.SplitN(trimmed, ".", 2)[0]
		if pythonStdlib[topPkg] {
			return nil, ResolutionStdlib
		}

		// Try exact / suffix internal Python module lookup.
		var found []string
		seen := make(map[string]bool)
		searchKeys := []string{relMod, relMod + "/__init__"}
		for _, n := range names {
			if n != "" {
				searchKeys = append(searchKeys, relMod+"/"+n, relMod+"/"+n+"/__init__")
			}
		}
		for _, key := range searchKeys {
			for _, fpath := range pySuffixIndex[key] {
				if fpath != srcPath && !seen[fpath] {
					seen[fpath] = true
					found = append(found, fpath)
				}
			}
		}
		if len(found) > 0 {
			sort.Strings(found)
			return found, ResolutionInternal
		}
		return nil, ResolutionExternal
	}

	return nil, ResolutionUnsupported
}

func resolveJSTSCandidate(base, srcPath string, allFiles map[string]*ir.File) (string, bool) {
	stripped := base
	for _, ext := range []string{".js", ".jsx", ".mjs", ".cjs"} {
		if strings.HasSuffix(base, ext) {
			stripped = strings.TrimSuffix(base, ext)
			break
		}
	}
	candidates := []string{
		base,
		stripped + ".ts", stripped + ".tsx", stripped + ".mts", stripped + ".cts",
		stripped + ".js", stripped + ".jsx", stripped + ".mjs", stripped + ".cjs",
		base + "/index.ts", base + "/index.tsx", base + "/index.js", base + "/index.jsx",
	}
	for _, cand := range candidates {
		cand = strings.TrimPrefix(path.Clean(cand), "./")
		if f, ok := allFiles[cand]; ok && cand != srcPath && (f.Language == "javascript" || f.Language == "typescript") {
			return cand, true
		}
	}
	return "", false
}

func resolveTSAlias(imp, srcPath string, cfg tsConfigPaths, allFiles map[string]*ir.File) (string, bool) {
	if len(cfg.paths) == 0 && cfg.baseURL == "" {
		return "", false
	}
	for pat, replacements := range cfg.paths {
		if strings.HasSuffix(pat, "/*") {
			prefix := strings.TrimSuffix(pat, "*")
			if strings.HasPrefix(imp, prefix) {
				rest := strings.TrimPrefix(imp, prefix)
				for _, repl := range replacements {
					base := path.Clean(path.Join(cfg.baseURL, strings.TrimSuffix(repl, "*")+rest))
					if tgt, ok := resolveJSTSCandidate(base, srcPath, allFiles); ok {
						return tgt, true
					}
				}
				return "", true
			}
		} else if imp == pat {
			for _, repl := range replacements {
				base := path.Clean(path.Join(cfg.baseURL, repl))
				if tgt, ok := resolveJSTSCandidate(base, srcPath, allFiles); ok {
					return tgt, true
				}
			}
			return "", true
		}
	}
	return "", false
}

func matchExistingFiles(candidates []string, srcPath, lang string, allFiles map[string]*ir.File) []string {
	var out []string
	seen := make(map[string]bool)
	for _, c := range candidates {
		c = strings.TrimPrefix(path.Clean(c), "./")
		if c == srcPath || seen[c] {
			continue
		}
		if f, ok := allFiles[c]; ok && f.Language == lang {
			seen[c] = true
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

func isGoStdlib(imp string) bool {
	if imp == "" {
		return false
	}
	top := strings.SplitN(imp, "/", 2)[0]
	if strings.Contains(top, ".") {
		return false
	}
	return goStdlibTop[top]
}

func externalPkgRoot(lang, raw string) string {
	switch lang {
	case "javascript", "typescript":
		if strings.HasPrefix(raw, "@") {
			parts := strings.SplitN(raw, "/", 3)
			if len(parts) >= 2 {
				return parts[0] + "/" + parts[1]
			}
			return raw
		}
		return strings.SplitN(raw, "/", 2)[0]
	case "python":
		return strings.SplitN(strings.TrimLeft(raw, "."), ".", 2)[0]
	default:
		return raw
	}
}

func readGoModulePath(repoRoot string) string {
	if repoRoot == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "module ") {
			mod := strings.TrimSpace(strings.TrimPrefix(trimmed, "module "))
			return strings.Trim(mod, `"`)
		}
	}
	return ""
}

func readTSConfigPaths(repoRoot string) tsConfigPaths {
	if repoRoot == "" {
		return tsConfigPaths{}
	}
	data, err := os.ReadFile(filepath.Join(repoRoot, "tsconfig.json"))
	if err != nil {
		return tsConfigPaths{}
	}
	// Strip // line comments (outside strings) and /* ... */ block comments before JSON decoding.
	cleaned := stripJSONComments(string(data))
	var parsed struct {
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return tsConfigPaths{}
	}
	return tsConfigPaths{
		baseURL: parsed.CompilerOptions.BaseURL,
		paths:   parsed.CompilerOptions.Paths,
	}
}

func stripJSONComments(src string) string {
	var out strings.Builder
	out.Grow(len(src))
	inStr := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inStr {
			out.WriteByte(ch)
			if ch == '\\' && i+1 < len(src) {
				i++
				out.WriteByte(src[i])
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			out.WriteByte(ch)
			continue
		}
		if ch == '/' && i+1 < len(src) && src[i+1] == '/' {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				out.WriteByte('\n')
			}
			continue
		}
		if ch == '/' && i+1 < len(src) && src[i+1] == '*' {
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		out.WriteByte(ch)
	}
	return out.String()
}
