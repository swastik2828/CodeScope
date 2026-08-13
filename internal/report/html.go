package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/swastik2828/CodeScope/internal/model"
)

// GenerateViewer creates the HTML presentation layer.
func GenerateViewer(report model.AnalysisReport, outputDir string, singleFile bool) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create report directory: %w", err)
	}

	jsonBytes, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize analysis: %w", err)
	}

	// Always ensure report is generated in requested outputDir
	var mainErr error
	if singleFile {
		mainErr = generateSingleFileReport(outputDir, jsonBytes)
	} else {
		mainErr = generateStandardReport(outputDir, jsonBytes)
	}

	// Mirror output to .codebase directory to satisfy .codebase reports
	codebaseDir := filepath.Join(".", ".codebase")
	codebaseReportDir := filepath.Join(codebaseDir, "report")
	_ = os.MkdirAll(codebaseDir, 0755)
	_ = os.MkdirAll(codebaseReportDir, 0755)
	if singleFile {
		_ = generateSingleFileReport(codebaseDir, jsonBytes)
		_ = generateSingleFileReport(codebaseReportDir, jsonBytes)
	} else {
		_ = generateStandardReport(codebaseDir, jsonBytes)
		_ = generateStandardReport(codebaseReportDir, jsonBytes)
	}

	return mainErr
}

func generateStandardReport(outputDir string, jsonBytes []byte) error {
	jsonPath := filepath.Join(outputDir, "analysis.json")
	if err := os.WriteFile(jsonPath, jsonBytes, 0644); err != nil {
		return err
	}

	htmlContent := getHTMLTemplate("fetch('./analysis.json').then(r => r.json()).then(initApp).catch(e => document.getElementById('app').innerHTML = 'Error loading data: ' + e);")
	
	htmlPath := filepath.Join(outputDir, "index.html")
	return os.WriteFile(htmlPath, []byte(htmlContent), 0644)
}

func generateSingleFileReport(outputDir string, jsonBytes []byte) error {
	dataScript := fmt.Sprintf("const analysisData = %s;\ninitApp(analysisData);", string(jsonBytes))
	htmlContent := getHTMLTemplate(dataScript)

	htmlPath := filepath.Join(outputDir, "codescope-report.html")
	_ = os.WriteFile(htmlPath, []byte(htmlContent), 0644)

	// Also write index.html for convenient viewing
	indexPath := filepath.Join(outputDir, "index.html")
	return os.WriteFile(indexPath, []byte(htmlContent), 0644)
}

func getHTMLTemplate(dataInjectionScript string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>CodeScope Architecture & Visual Connection Explorer</title>
    <style>
        :root {
            --bg-color: #0d1117;
            --glass-bg: rgba(30, 41, 59, 0.65);
            --glass-border: rgba(139, 92, 246, 0.25);
            --neon-blue: #38bdf8;
            --neon-purple: #a855f7;
            --neon-cyan: #06b6d4;
            --neon-pink: #ec4899;
            --neon-emerald: #10b981;
            --text-primary: #f8fafc;
            --text-secondary: #94a3b8;
            --danger: #f43f5e;
            --success: #10b981;
        }

        * { box-sizing: border-box; }

        body {
            margin: 0;
            font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
            background-color: var(--bg-color);
            color: var(--text-primary);
            display: flex;
            height: 100vh;
            overflow: hidden;
        }

        .gradient-text {
            background: linear-gradient(90deg, var(--neon-blue), var(--neon-purple));
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
            font-weight: bold;
        }

        .glass-panel {
            background: var(--glass-bg);
            backdrop-filter: blur(12px);
            -webkit-backdrop-filter: blur(12px);
            border: 1px solid var(--glass-border);
            border-radius: 12px;
            padding: 1.5rem;
            box-shadow: 0 8px 32px 0 rgba(0, 0, 0, 0.37);
        }

        /* Sidebar */
        #sidebar {
            width: 260px;
            background: var(--glass-bg);
            border-right: 1px solid var(--glass-border);
            display: flex;
            flex-direction: column;
            padding: 1.5rem 1rem;
            z-index: 10;
        }

        #sidebar h1 { margin-top: 0; font-size: 1.5rem; margin-bottom: 2rem; }
        
        .nav-item {
            padding: 0.75rem 1rem;
            margin-bottom: 0.5rem;
            border-radius: 8px;
            cursor: pointer;
            color: var(--text-secondary);
            transition: all 0.2s ease;
            display: flex;
            align-items: center;
            gap: 0.5rem;
            font-weight: 500;
        }

        .nav-item:hover, .nav-item.active {
            background: rgba(139, 92, 246, 0.15);
            color: var(--neon-blue);
            border-left: 3px solid var(--neon-purple);
        }

        #main-content {
            flex: 1;
            padding: 2rem;
            overflow-y: auto;
            display: flex;
            flex-direction: column;
        }

        .view-section { display: none; animation: fadeIn 0.3s ease; height: 100%; }
        .view-section.active { display: flex; flex-direction: column; }

        @keyframes fadeIn { from { opacity: 0; transform: translateY(8px); } to { opacity: 1; transform: translateY(0); } }

        /* Dashboard Grid */
        .dashboard-grid {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
            gap: 1.5rem;
            margin-bottom: 2rem;
        }

        .stat-card h3 { margin: 0 0 0.5rem 0; font-size: 0.85rem; color: var(--text-secondary); text-transform: uppercase; letter-spacing: 0.05em; }
        .stat-card .value { font-size: 2.2rem; font-weight: bold; margin: 0; }

        /* Tables */
        table { width: 100%; border-collapse: collapse; margin-top: 0.5rem; }
        th, td { padding: 0.85rem 1rem; text-align: left; border-bottom: 1px solid var(--glass-border); font-size: 0.9rem; }
        th { color: var(--neon-blue); font-weight: 600; position: sticky; top: 0; background: var(--bg-color); z-index: 1; }
        tr:hover { background: rgba(255,255,255,0.03); }
        
        .file-link { cursor: pointer; color: var(--neon-purple); text-decoration: none; font-weight: 500; }
        .file-link:hover { text-decoration: underline; color: var(--neon-blue); }

        .badge {
            padding: 0.25rem 0.75rem;
            border-radius: 9999px;
            font-size: 0.75rem;
            font-weight: 600;
            background: rgba(56, 189, 248, 0.12);
            color: var(--neon-blue);
            border: 1px solid rgba(56, 189, 248, 0.25);
            display: inline-block;
        }

        /* Detail View */
        .detail-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 1.5rem; margin-top: 1.5rem; }
        .edge-item { padding: 0.6rem 0.8rem; border-left: 3px solid var(--neon-purple); margin-bottom: 0.5rem; background: rgba(0,0,0,0.25); border-radius: 0 6px 6px 0; font-family: monospace; font-size: 0.85rem; cursor: pointer; }
        .edge-item:hover { background: rgba(139, 92, 246, 0.15); color: var(--neon-blue); }

        /* Visual Graph Controls & Canvas */
        .graph-toolbar {
            display: flex;
            gap: 1rem;
            align-items: center;
            margin-bottom: 1rem;
            flex-wrap: wrap;
        }

        .btn {
            background: rgba(139, 92, 246, 0.15);
            border: 1px solid var(--glass-border);
            color: var(--text-primary);
            padding: 0.5rem 1rem;
            border-radius: 8px;
            cursor: pointer;
            font-size: 0.85rem;
            font-weight: 500;
            transition: all 0.2s ease;
        }

        .btn:hover, .btn.active {
            background: rgba(139, 92, 246, 0.35);
            color: var(--neon-blue);
            border-color: var(--neon-blue);
        }

        .search-input {
            background: rgba(15, 23, 42, 0.8);
            border: 1px solid var(--glass-border);
            color: var(--text-primary);
            padding: 0.5rem 1rem;
            border-radius: 8px;
            font-size: 0.85rem;
            outline: none;
            width: 240px;
        }
        .search-input:focus { border-color: var(--neon-blue); }

        #graph-viewport {
            position: relative;
            flex: 1;
            min-height: 500px;
            background: #090d14;
            border-radius: 12px;
            border: 1px solid var(--glass-border);
            overflow: hidden;
        }

        #graph-canvas {
            width: 100%;
            height: 100%;
            display: block;
            cursor: grab;
        }
        #graph-canvas:active { cursor: grabbing; }

        .graph-legend {
            position: absolute;
            bottom: 1rem;
            right: 1rem;
            background: rgba(15, 23, 42, 0.85);
            backdrop-filter: blur(8px);
            border: 1px solid var(--glass-border);
            padding: 0.75rem 1rem;
            border-radius: 8px;
            font-size: 0.75rem;
            z-index: 5;
        }
        .legend-item { display: flex; align-items: center; gap: 0.5rem; margin-bottom: 0.3rem; }
        .legend-color { width: 10px; height: 10px; border-radius: 50%; }

        .graph-tooltip {
            position: absolute;
            pointer-events: none;
            background: rgba(15, 23, 42, 0.95);
            border: 1px solid var(--neon-blue);
            padding: 0.75rem 1rem;
            border-radius: 8px;
            font-size: 0.8rem;
            display: none;
            z-index: 20;
            box-shadow: 0 4px 20px rgba(0,0,0,0.5);
        }
    </style>
</head>
<body>
    <div id="sidebar">
        <h1 class="gradient-text">CodeScope</h1>
        <div class="nav-item active" onclick="switchView('overview')">📊 Overview Dashboard</div>
        <div class="nav-item" onclick="switchView('architecture')">🌐 Connection Graphics</div>
        <div class="nav-item" onclick="switchView('files')">📁 File Explorer</div>
        <div class="nav-item" onclick="switchView('issues')">⚠️ Issues & Risk</div>
    </div>

    <div id="main-content">
        <div id="app">Initializing interactive engine...</div>
        
        <div id="overview" class="view-section active">
            <h2 class="gradient-text">Repository Architecture Overview</h2>
            <div class="dashboard-grid" id="dashboard-stats"></div>
            
            <div class="glass-panel" style="margin-top: 1rem;">
                <h3 style="margin-top: 0; color: var(--neon-blue)">Quick Start File-to-File Explorer</h3>
                <p style="color: var(--text-secondary)">Click on "Connection Graphics" tab or select any file below to visually explore incoming and outgoing file dependencies.</p>
            </div>
        </div>

        <div id="architecture" class="view-section">
            <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom: 0.5rem;">
                <h2 class="gradient-text" style="margin:0">File-to-File Connection Graphics</h2>
                <div>
                    <button class="btn active" id="btn-view-graph" onclick="toggleArchView('graph')">Visual Network Graph</button>
                    <button class="btn" id="btn-view-table" onclick="toggleArchView('table')">Dependency Table</button>
                </div>
            </div>

            <!-- Visual Graph Container -->
            <div id="visual-graph-container" style="display:flex; flex-direction:column; flex:1;">
                <div class="graph-toolbar">
                    <input type="text" id="graph-search" class="search-input" placeholder="🔍 Search file in graph..." oninput="onSearchGraph(this.value)" />
                    <select id="graph-lang-filter" class="search-input" style="width: auto;" onchange="onFilterLang(this.value)">
                        <option value="">All Languages</option>
                    </select>
                    <button class="btn" onclick="togglePhysics()" id="btn-physics">⏸️ Pause Layout</button>
                    <button class="btn" onclick="resetGraphView()">🎯 Center View</button>
                    <button class="btn" onclick="fitGraphView()">🔍 Fit Graph</button>
                </div>

                <div id="graph-viewport">
                    <canvas id="graph-canvas"></canvas>
                    <div id="graph-tooltip" class="graph-tooltip"></div>
                    <div class="graph-legend">
                        <div style="font-weight:600; margin-bottom:0.4rem; color:var(--neon-blue)">Graph Legend</div>
                        <div class="legend-item"><div class="legend-color" style="background:#38bdf8"></div> Go File</div>
                        <div class="legend-item"><div class="legend-color" style="background:#a855f7"></div> Outbound Dependency</div>
                        <div class="legend-item"><div class="legend-color" style="background:#06b6d4"></div> Inbound Dependent</div>
                        <div style="margin-top:0.4rem; color:var(--text-secondary); font-size:0.7rem">Drag nodes • Wheel zoom</div>
                    </div>
                </div>
            </div>

            <!-- Edges Table Container -->
            <div id="edges-table-container" class="glass-panel" style="display:none; flex:1; overflow-y:auto;">
                <table id="edges-table">
                    <thead><tr><th>Source File (From)</th><th>Connection Type</th><th>Target File (To)</th><th>Weight</th></tr></thead>
                    <tbody></tbody>
                </table>
            </div>
        </div>

        <div id="files" class="view-section">
            <h2 class="gradient-text">File Inventory</h2>
            <div class="glass-panel" style="padding: 0; overflow-x: auto;">
                <table id="files-table">
                    <thead><tr><th>File Path</th><th>Package / Directory</th><th>LOC</th><th>Complexity</th><th>Functions</th><th>Visual Link</th></tr></thead>
                    <tbody></tbody>
                </table>
            </div>
        </div>

        <div id="file-detail" class="view-section">
            <button onclick="switchView('files')" class="btn" style="width:fit-content; margin-bottom:1rem;">← Back to Files</button>
            <h2 class="gradient-text" id="detail-title">File Details</h2>
            <div class="glass-panel">
                <div class="dashboard-grid" id="detail-stats"></div>
                
                <h3 style="color:var(--neon-blue); margin-top:1rem;">Declared Functions & Methods</h3>
                <div id="detail-functions" style="margin-bottom:1.5rem;"></div>

                <div class="detail-grid">
                    <div>
                        <h3 style="color:var(--neon-cyan)">Outbound Connected Files (Imports)</h3>
                        <div id="detail-imports"></div>
                    </div>
                    <div>
                        <h3 style="color:var(--neon-purple)">Inbound Connected Files (Used By)</h3>
                        <div id="detail-dependents"></div>
                    </div>
                </div>
            </div>
        </div>
        
        <div id="issues" class="view-section">
            <h2 class="gradient-text">Detected Architectural Issues</h2>
            <div class="glass-panel" id="issues-list"></div>
        </div>
    </div>

    <script>
        let globalData = null;

        // Force Graph State
        let nodes = [];
        let edges = [];
        let nodeMap = new Map();
        let canvas, ctx;
        let transform = { x: 0, y: 0, k: 1 };
        let isDraggingNode = null;
        let isPanning = false;
        let startPan = { x: 0, y: 0 };
        let hoveredNode = null;
        let selectedNode = null;
        let physicsRunning = true;
        let animFrameId = null;
        let searchQuery = "";
        let selectedLang = "";

        const langColors = {
            'Go': '#38bdf8',
            'JavaScript': '#f59e0b',
            'TypeScript': '#3b82f6',
            'Python': '#10b981',
            'C': '#a855f7',
            'C++': '#ec4899',
            'Java': '#06b6d4',
            'Rust': '#f43f5e',
            'HTML': '#e44d26',
            'CSS': '#264de4'
        };

        function getNodeColor(node) {
            return langColors[node.language] || '#8b5cf6';
        }

        function initApp(data) {
            globalData = data;
            document.getElementById('app').style.display = 'none';
            renderOverview();
            renderFiles();
            renderEdgesTable();
            renderIssues();
            initLangFilter();
            initVisualGraph();
        }

        function switchView(viewId) {
            document.querySelectorAll('.view-section').forEach(el => el.classList.remove('active'));
            document.querySelectorAll('.nav-item').forEach(el => el.classList.remove('active'));
            
            const targetSection = document.getElementById(viewId);
            if (targetSection) targetSection.classList.add('active');
            
            const navItems = document.querySelectorAll('.nav-item');
            for (let item of navItems) {
                if (item.innerText.toLowerCase().includes(viewId.split('-')[0])) {
                    item.classList.add('active');
                }
            }

            if (viewId === 'architecture') {
                setTimeout(resizeCanvas, 50);
            }
        }

        function toggleArchView(mode) {
            const graphCont = document.getElementById('visual-graph-container');
            const tableCont = document.getElementById('edges-table-container');
            const btnGraph = document.getElementById('btn-view-graph');
            const btnTable = document.getElementById('btn-view-table');

            if (mode === 'graph') {
                graphCont.style.display = 'flex';
                tableCont.style.display = 'none';
                btnGraph.classList.add('active');
                btnTable.classList.remove('active');
                resizeCanvas();
            } else {
                graphCont.style.display = 'none';
                tableCont.style.display = 'block';
                btnGraph.classList.remove('active');
                btnTable.classList.add('active');
            }
        }

        function renderOverview() {
            const stats = document.getElementById('dashboard-stats');
            const meta = globalData.metadata || {};
            const health = globalData.health || {};
            
            stats.innerHTML = 
                '<div class="glass-panel stat-card">' +
                    '<h3>Health Score</h3>' +
                    '<p class="value gradient-text">' + (health.overall || 0) + '/100</p>' +
                '</div>' +
                '<div class="glass-panel stat-card">' +
                    '<h3>Repository Target</h3>' +
                    '<p class="value" style="font-size:1.4rem; word-break:break-all;">' + (meta.name || 'Local') + '</p>' +
                '</div>' +
                '<div class="glass-panel stat-card">' +
                    '<h3>Total Files</h3>' +
                    '<p class="value">' + (globalData.files ? globalData.files.length : 0) + '</p>' +
                '</div>' +
                '<div class="glass-panel stat-card">' +
                    '<h3>File Connections</h3>' +
                    '<p class="value">' + (globalData.graph && globalData.graph.edges ? globalData.graph.edges.length : 0) + '</p>' +
                '</div>';
        }

        function renderFiles() {
            const tbody = document.querySelector('#files-table tbody');
            const files = globalData.files || [];
            
            tbody.innerHTML = files.map(f => 
                '<tr>' +
                    '<td><span class="file-link" onclick="openFileDetail(\'' + f.path + '\')">' + f.path + '</span></td>' +
                    '<td><span class="badge">' + (f.package || 'main') + '</span></td>' +
                    '<td>' + (f.lines || 0) + '</td>' +
                    '<td>' + (f.complexity || 0) + '</td>' +
                    '<td>' + (f.functions ? f.functions.length : 0) + '</td>' +
                    '<td><button class="btn" style="padding:0.25rem 0.6rem; font-size:0.75rem;" onclick="focusNodeInGraph(\'' + f.path + '\')">Inspect Graph</button></td>' +
                '</tr>'
            ).join('');
        }

        function renderEdgesTable() {
            const tbody = document.querySelector('#edges-table tbody');
            const rawEdges = globalData.graph && globalData.graph.edges ? globalData.graph.edges : [];
            
            tbody.innerHTML = rawEdges.map(e => 
                '<tr>' +
                    '<td style="color:var(--neon-cyan); font-family:monospace;">' + e.from + '</td>' +
                    '<td><span class="badge">' + e.type + '</span></td>' +
                    '<td style="color:var(--neon-purple); font-family:monospace;">' + e.to + '</td>' +
                    '<td>' + e.weight + '</td>' +
                '</tr>'
            ).join('');
        }

        function openFileDetail(path) {
            const file = globalData.files.find(f => f.path === path);
            if (!file) return;

            document.getElementById('detail-title').innerText = file.path;
            
            document.getElementById('detail-stats').innerHTML = 
                '<div class="glass-panel stat-card"><h3>Package</h3><p class="value" style="font-size:1.3rem">' + (file.package || 'N/A') + '</p></div>' +
                '<div class="glass-panel stat-card"><h3>Language</h3><p class="value" style="font-size:1.3rem">' + (file.language || 'Go') + '</p></div>' +
                '<div class="glass-panel stat-card"><h3>LOC</h3><p class="value" style="font-size:1.3rem">' + (file.lines || 0) + '</p></div>' +
                '<div class="glass-panel stat-card"><h3>Complexity</h3><p class="value" style="font-size:1.3rem">' + (file.complexity || 0) + '</p></div>';

            const funcs = file.functions || [];
            document.getElementById('detail-functions').innerHTML = funcs.length ? 
                '<div style="display:grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 0.75rem;">' +
                funcs.map(fn => 
                    '<div style="background:rgba(0,0,0,0.3); border:1px solid var(--glass-border); padding:0.6rem 0.8rem; border-radius:6px;">' +
                        '<div style="font-weight:600; color:var(--neon-blue); font-family:monospace;">' + fn.name + '()</div>' +
                        '<div style="font-size:0.75rem; color:var(--text-secondary)">Complexity: ' + (fn.complexity || 1) + ' | Lines: ' + (fn.lines || 0) + '</div>' +
                    '</div>'
                ).join('') + '</div>' :
                '<p style="color:var(--text-secondary)">No functions extracted.</p>';

            const rawEdges = globalData.graph && globalData.graph.edges ? globalData.graph.edges : [];
            const imports = rawEdges.filter(e => e.from === path);
            const dependents = rawEdges.filter(e => e.to === path);

            document.getElementById('detail-imports').innerHTML = imports.length ? 
                imports.map(e => '<div class="edge-item" onclick="openFileDetail(\'' + e.to + '\')">➔ ' + e.to + '</div>').join('') : 
                '<p style="color:var(--text-secondary)">No outbound internal dependencies.</p>';

            document.getElementById('detail-dependents').innerHTML = dependents.length ? 
                dependents.map(e => '<div class="edge-item" onclick="openFileDetail(\'' + e.from + '\')">⬅ ' + e.from + '</div>').join('') : 
                '<p style="color:var(--text-secondary)">No internal files import this.</p>';

            switchView('file-detail');
        }

        function renderIssues() {
            const container = document.getElementById('issues-list');
            const issues = globalData.issues || [];
            
            if (issues.length === 0) {
                container.innerHTML = '<p style="color:var(--success)">✅ Clean architecture! No circular dependencies or critical issues detected.</p>';
                return;
            }

            container.innerHTML = issues.map(i => 
                '<div style="border-left: 4px solid var(--danger); padding: 1rem; margin-bottom: 1rem; background:rgba(0,0,0,0.2); border-radius: 0 8px 8px 0;">' +
                    '<h3 style="margin:0 0 0.5rem 0; font-size:1rem;">' + i.rule + ' <span class="badge" style="background:rgba(244,63,94,0.15);color:var(--danger);border-color:var(--danger)">' + i.severity + '</span></h3>' +
                    '<p style="margin:0 0 0.4rem 0; color:var(--text-secondary); font-size:0.85rem;">Target: <span style="color:var(--text-primary); font-family:monospace;">' + i.file + '</span></p>' +
                    '<p style="margin:0; font-size:0.9rem;">' + i.description + '</p>' +
                '</div>'
            ).join('');
        }

        function initLangFilter() {
            const select = document.getElementById('graph-lang-filter');
            const files = globalData.files || [];
            const langs = new Set(files.map(f => f.language).filter(Boolean));
            langs.forEach(l => {
                const opt = document.createElement('option');
                opt.value = l;
                opt.innerText = l;
                select.appendChild(opt);
            });
        }

        // VISUAL GRAPH ENGINE IMPLEMENTATION
        function initVisualGraph() {
            canvas = document.getElementById('graph-canvas');
            ctx = canvas.getContext('2d');
            resizeCanvas();
            window.addEventListener('resize', resizeCanvas);

            const fileList = globalData.files || [];
            const rawEdges = globalData.graph && globalData.graph.edges ? globalData.graph.edges : [];

            // Build Nodes
            const total = fileList.length;
            const radius = Math.min(canvas.width, canvas.height) * 0.35;
            
            nodes = fileList.map((f, i) => {
                const angle = (i / (total || 1)) * 2 * Math.PI;
                const node = {
                    id: f.path,
                    label: f.path.split('/').pop(),
                    fullPath: f.path,
                    language: f.language || 'Go',
                    package: f.package || 'main',
                    lines: f.lines || 10,
                    complexity: f.complexity || 1,
                    x: (canvas.width / 2) + radius * Math.cos(angle) + (Math.random() * 40 - 20),
                    y: (canvas.height / 2) + radius * Math.sin(angle) + (Math.random() * 40 - 20),
                    vx: 0,
                    vy: 0,
                    r: Math.max(12, Math.min(26, Math.sqrt(f.lines || 10) * 1.5))
                };
                nodeMap.set(f.path, node);
                return node;
            });

            // Build Edges
            edges = [];
            rawEdges.forEach(e => {
                const source = nodeMap.get(e.from);
                const target = nodeMap.get(e.to);
                if (source && target && source !== target) {
                    edges.push({ source, target, type: e.type || 'import', weight: e.weight || 1 });
                }
            });

            // Event Listeners for Drag, Zoom, Pan, Hover
            canvas.addEventListener('mousedown', onMouseDown);
            canvas.addEventListener('mousemove', onMouseMove);
            canvas.addEventListener('mouseup', onMouseUp);
            canvas.addEventListener('wheel', onWheel, { passive: false });
            canvas.addEventListener('click', onClickCanvas);

            runPhysicsLoop();
        }

        function resizeCanvas() {
            if (!canvas) return;
            const viewport = document.getElementById('graph-viewport');
            if (viewport) {
                canvas.width = viewport.clientWidth;
                canvas.height = viewport.clientHeight;
            }
        }

        function runPhysicsLoop() {
            if (physicsRunning) {
                stepPhysics();
            }
            drawGraph();
            animFrameId = requestAnimationFrame(runPhysicsLoop);
        }

        function stepPhysics() {
            const repulsion = 1200;
            const springLength = 140;
            const springK = 0.05;
            const centerK = 0.01;

            const cx = canvas.width / 2;
            const cy = canvas.height / 2;

            // Repulsion
            for (let i = 0; i < nodes.length; i++) {
                for (let j = i + 1; j < nodes.length; j++) {
                    const n1 = nodes[i];
                    const n2 = nodes[j];
                    let dx = n2.x - n1.x;
                    let dy = n2.y - n1.y;
                    let dist = Math.sqrt(dx * dx + dy * dy) || 1;
                    if (dist < 300) {
                        let force = (repulsion) / (dist * dist);
                        let fx = (dx / dist) * force;
                        let fy = (dy / dist) * force;
                        n1.vx -= fx;
                        n1.vy -= fy;
                        n2.vx += fx;
                        n2.vy += fy;
                    }
                }
            }

            // Springs
            edges.forEach(e => {
                let dx = e.target.x - e.source.x;
                let dy = e.target.y - e.source.y;
                let dist = Math.sqrt(dx * dx + dy * dy) || 1;
                let force = (dist - springLength) * springK;
                let fx = (dx / dist) * force;
                let fy = (dy / dist) * force;
                e.source.vx += fx;
                e.source.vy += fy;
                e.target.vx -= fx;
                e.target.vy -= fy;
            });

            // Center Gravity & Velocity integration
            nodes.forEach(n => {
                if (n === isDraggingNode) return;
                n.vx += (cx - n.x) * centerK;
                n.vy += (cy - n.y) * centerK;

                n.vx *= 0.82;
                n.vy *= 0.82;

                n.x += n.vx;
                n.y += n.vy;
            });
        }

        function drawGraph() {
            if (!ctx) return;
            ctx.clearRect(0, 0, canvas.width, canvas.height);

            ctx.save();
            ctx.translate(transform.x, transform.y);
            ctx.scale(transform.k, transform.k);

            // Determine active highlight sets
            let activeNodeSet = new Set();
            let outEdges = new Set();
            let inEdges = new Set();

            const focusNode = hoveredNode || selectedNode;
            if (focusNode) {
                activeNodeSet.add(focusNode);
                edges.forEach(e => {
                    if (e.source === focusNode) {
                        activeNodeSet.add(e.target);
                        outEdges.add(e);
                    } else if (e.target === focusNode) {
                        activeNodeSet.add(e.source);
                        inEdges.add(e);
                    }
                });
            }

            // Draw Edges
            edges.forEach(e => {
                const isOut = outEdges.has(e);
                const isIn = inEdges.has(e);
                const isDim = focusNode && !isOut && !isIn;

                ctx.beginPath();
                ctx.moveTo(e.source.x, e.source.y);
                ctx.lineTo(e.target.x, e.target.y);

                if (isOut) {
                    ctx.strokeStyle = '#06b6d4';
                    ctx.lineWidth = 2.5;
                } else if (isIn) {
                    ctx.strokeStyle = '#a855f7';
                    ctx.lineWidth = 2.5;
                } else {
                    ctx.strokeStyle = isDim ? 'rgba(148, 163, 184, 0.06)' : 'rgba(148, 163, 184, 0.22)';
                    ctx.lineWidth = 1;
                }
                ctx.stroke();

                // Arrow head
                const angle = Math.atan2(e.target.y - e.source.y, e.target.x - e.source.x);
                const targetR = e.target.r + 4;
                const arrowX = e.target.x - targetR * Math.cos(angle);
                const arrowY = e.target.y - targetR * Math.sin(angle);

                ctx.beginPath();
                ctx.fillStyle = isOut ? '#06b6d4' : (isIn ? '#a855f7' : (isDim ? 'rgba(148, 163, 184, 0.1)' : 'rgba(148, 163, 184, 0.4)'));
                ctx.moveTo(arrowX, arrowY);
                ctx.lineTo(arrowX - 8 * Math.cos(angle - Math.PI / 6), arrowY - 8 * Math.sin(angle - Math.PI / 6));
                ctx.lineTo(arrowX - 8 * Math.cos(angle + Math.PI / 6), arrowY - 8 * Math.sin(angle + Math.PI / 6));
                ctx.closePath();
                ctx.fill();
            });

            // Draw Nodes
            nodes.forEach(n => {
                const isMatchSearch = searchQuery && n.fullPath.toLowerCase().includes(searchQuery);
                const isMatchLang = !selectedLang || n.language === selectedLang;
                const isFocused = focusNode === n;
                const isConnected = focusNode && activeNodeSet.has(n);
                const isDim = (focusNode && !isConnected) || (!isMatchLang);

                ctx.save();
                ctx.globalAlpha = isDim ? 0.2 : 1.0;

                // Node Glow Ring
                if (isFocused || isMatchSearch) {
                    ctx.beginPath();
                    ctx.arc(n.x, n.y, n.r + 8, 0, 2 * Math.PI);
                    ctx.fillStyle = isFocused ? 'rgba(56, 189, 248, 0.3)' : 'rgba(245, 158, 11, 0.3)';
                    ctx.fill();
                }

                // Node Body
                ctx.beginPath();
                ctx.arc(n.x, n.y, n.r, 0, 2 * Math.PI);
                ctx.fillStyle = getNodeColor(n);
                ctx.fill();
                ctx.lineWidth = isFocused ? 3 : 1.5;
                ctx.strokeStyle = '#ffffff';
                ctx.stroke();

                // Node Label
                ctx.font = isFocused ? 'bold 12px sans-serif' : '11px sans-serif';
                ctx.fillStyle = isDim ? 'rgba(248, 250, 252, 0.3)' : '#f8fafc';
                ctx.textAlign = 'center';
                ctx.fillText(n.label, n.x, n.y + n.r + 14);

                ctx.restore();
            });

            ctx.restore();
        }

        // Interactivity Helpers
        function getCanvasPos(e) {
            const rect = canvas.getBoundingClientRect();
            const mouseX = e.clientX - rect.left;
            const mouseY = e.clientY - rect.top;
            const worldX = (mouseX - transform.x) / transform.k;
            const worldY = (mouseY - transform.y) / transform.k;
            return { mouseX, mouseY, worldX, worldY };
        }

        function findNodeAt(worldX, worldY) {
            for (let i = nodes.length - 1; i >= 0; i--) {
                const n = nodes[i];
                const dx = worldX - n.x;
                const dy = worldY - n.y;
                if (dx * dx + dy * dy <= (n.r + 4) * (n.r + 4)) {
                    return n;
                }
            }
            return null;
        }

        function onMouseDown(e) {
            const { mouseX, mouseY, worldX, worldY } = getCanvasPos(e);
            const n = findNodeAt(worldX, worldY);
            if (n) {
                isDraggingNode = n;
            } else {
                isPanning = true;
                startPan = { x: mouseX - transform.x, y: mouseY - transform.y };
            }
        }

        function onMouseMove(e) {
            const { mouseX, mouseY, worldX, worldY } = getCanvasPos(e);
            const tooltip = document.getElementById('graph-tooltip');

            if (isDraggingNode) {
                isDraggingNode.x = worldX;
                isDraggingNode.y = worldY;
                isDraggingNode.vx = 0;
                isDraggingNode.vy = 0;
            } else if (isPanning) {
                transform.x = mouseX - startPan.x;
                transform.y = mouseY - startPan.y;
            } else {
                const n = findNodeAt(worldX, worldY);
                hoveredNode = n;
                if (n) {
                    tooltip.style.display = 'block';
                    tooltip.style.left = (mouseX + 15) + 'px';
                    tooltip.style.top = (mouseY + 15) + 'px';
                    tooltip.innerHTML = 
                        '<strong style="color:var(--neon-blue)">' + n.fullPath + '</strong><br/>' +
                        'Package: ' + n.package + ' | Lang: ' + n.language + '<br/>' +
                        'Lines: ' + n.lines + ' | Complexity: ' + n.complexity;
                } else {
                    tooltip.style.display = 'none';
                }
            }
        }

        function onMouseUp() {
            isDraggingNode = null;
            isPanning = false;
        }

        function onWheel(e) {
            e.preventDefault();
            const { mouseX, mouseY } = getCanvasPos(e);
            const zoomFactor = e.deltaY < 0 ? 1.1 : 0.9;
            const newK = Math.max(0.2, Math.min(4.0, transform.k * zoomFactor));

            transform.x = mouseX - (mouseX - transform.x) * (newK / transform.k);
            transform.y = mouseY - (mouseY - transform.y) * (newK / transform.k);
            transform.k = newK;
        }

        function onClickCanvas(e) {
            const { worldX, worldY } = getCanvasPos(e);
            const n = findNodeAt(worldX, worldY);
            if (n) {
                selectedNode = n;
                openFileDetail(n.fullPath);
            }
        }

        function togglePhysics() {
            physicsRunning = !physicsRunning;
            document.getElementById('btn-physics').innerText = physicsRunning ? '⏸️ Pause Layout' : '▶️ Resume Layout';
        }

        function resetGraphView() {
            transform = { x: 0, y: 0, k: 1 };
        }

        function fitGraphView() {
            if (nodes.length === 0) return;
            let minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity;
            nodes.forEach(n => {
                if (n.x < minX) minX = n.x;
                if (n.x > maxX) maxX = n.x;
                if (n.y < minY) minY = n.y;
                if (n.y > maxY) maxY = n.y;
            });

            const gw = (maxX - minX) || 100;
            const gh = (maxY - minY) || 100;
            const scaleX = (canvas.width * 0.8) / gw;
            const scaleY = (canvas.height * 0.8) / gh;
            const k = Math.min(scaleX, scaleY, 1.5);

            transform.k = k;
            transform.x = (canvas.width / 2) - ((minX + maxX) / 2) * k;
            transform.y = (canvas.height / 2) - ((minY + maxY) / 2) * k;
        }

        function onSearchGraph(val) {
            searchQuery = val.trim().toLowerCase();
        }

        function onFilterLang(val) {
            selectedLang = val;
        }

        function focusNodeInGraph(path) {
            switchView('architecture');
            toggleArchView('graph');
            const n = nodeMap.get(path);
            if (n) {
                selectedNode = n;
                transform.k = 1.2;
                transform.x = (canvas.width / 2) - n.x * 1.2;
                transform.y = (canvas.height / 2) - n.y * 1.2;
            }
        }

        ` + dataInjectionScript + `
    </script>
</body>
</html>`
}