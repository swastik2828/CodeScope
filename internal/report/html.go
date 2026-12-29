package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/swastik2828/CodeScope/internal/model"
)

// GenerateViewer creates the HTML presentation layer and mirrors output to .codebase for backward compatibility.
func GenerateViewer(report model.AnalysisReport, outputDir string, singleFile bool) error {
	return GenerateReportFiles(report, outputDir, singleFile, true)
}

// GenerateReportFiles writes analysis.json and interactive HTML reports to outputDir.
// When mirrorCodebase is true, reports are also mirrored to ./.codebase and ./.codebase/report.
func GenerateReportFiles(report model.AnalysisReport, outputDir string, singleFile bool, mirrorCodebase bool) error {
	if err := os.MkdirAll(outputDir, 0750); err != nil {
		return fmt.Errorf("failed to create report directory: %w", err)
	}

	jsonBytes, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize analysis: %w", err)
	}

	var mainErr error
	if singleFile {
		mainErr = generateSingleFileReport(outputDir, jsonBytes)
	} else {
		mainErr = generateStandardReport(outputDir, jsonBytes)
	}

	if mirrorCodebase && mainErr == nil {
		codebaseDir := filepath.Join(".", ".codebase")
		codebaseReportDir := filepath.Join(codebaseDir, "report")
		if err := os.MkdirAll(codebaseDir, 0750); err == nil {
			if singleFile {
				_ = generateSingleFileReport(codebaseDir, jsonBytes)
			} else {
				_ = generateStandardReport(codebaseDir, jsonBytes)
			}
		}
		if err := os.MkdirAll(codebaseReportDir, 0750); err == nil {
			if singleFile {
				_ = generateSingleFileReport(codebaseReportDir, jsonBytes)
			} else {
				_ = generateStandardReport(codebaseReportDir, jsonBytes)
			}
		}
	}

	return mainErr
}

// GenerateJSONOnly writes analysis.json without generating HTML files.
func GenerateJSONOnly(report model.AnalysisReport, outputDir string) error {
	if err := os.MkdirAll(outputDir, 0750); err != nil {
		return fmt.Errorf("failed to create report directory: %w", err)
	}
	jsonBytes, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize analysis: %w", err)
	}
	return os.WriteFile(filepath.Join(outputDir, "analysis.json"), jsonBytes, 0640)
}

// safeJSONForScript prevents embedded JSON strings containing `</script>` from breaking HTML parsing.
func safeJSONForScript(jsonBytes []byte) string {
	return strings.ReplaceAll(string(jsonBytes), "</", `<\/`)
}

func generateStandardReport(outputDir string, jsonBytes []byte) error {
	jsonPath := filepath.Join(outputDir, "analysis.json")
	if err := os.WriteFile(jsonPath, jsonBytes, 0644); err != nil {
		return err
	}

	dataScript := fmt.Sprintf("const analysisData = %s;\ninitApp(analysisData);", safeJSONForScript(jsonBytes))
	htmlContent := getHTMLTemplate(dataScript)

	htmlPath := filepath.Join(outputDir, "index.html")
	return os.WriteFile(htmlPath, []byte(htmlContent), 0644)
}

func generateSingleFileReport(outputDir string, jsonBytes []byte) error {
	jsonPath := filepath.Join(outputDir, "analysis.json")
	if err := os.WriteFile(jsonPath, jsonBytes, 0640); err != nil {
		return fmt.Errorf("failed to write analysis.json: %w", err)
	}

	dataScript := fmt.Sprintf("const analysisData = %s;\ninitApp(analysisData);", safeJSONForScript(jsonBytes))
	htmlContent := getHTMLTemplate(dataScript)

	htmlPath := filepath.Join(outputDir, "codescope-report.html")
	if err := os.WriteFile(htmlPath, []byte(htmlContent), 0640); err != nil {
		return fmt.Errorf("failed to write codescope-report.html: %w", err)
	}

	indexPath := filepath.Join(outputDir, "index.html")
	return os.WriteFile(indexPath, []byte(htmlContent), 0640)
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
            --theme-accent: #38bdf8;
            --theme-accent-secondary: #a855f7;
            --theme-soft-bg: rgba(139, 92, 246, 0.15);
            --theme-glow: rgba(56, 189, 248, 0.30);
            --neon-blue: var(--theme-accent);
            --neon-purple: var(--theme-accent-secondary);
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
            background-image: radial-gradient(circle at 15% 10%, var(--theme-soft-bg), transparent 38%),
                              radial-gradient(circle at 85% 90%, rgba(15, 23, 42, 0.9), transparent 45%);
            color: var(--text-primary);
            display: flex;
            height: 100vh;
            overflow: hidden;
        }

        .gradient-text {
            color: var(--theme-accent);
            background: linear-gradient(90deg, var(--theme-accent), var(--theme-accent-secondary));
            background-clip: text;
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
            font-weight: bold;
        }

        .health-bar-track {
            width: 100%;
            height: 8px;
            border-radius: 9999px;
            background: rgba(148, 163, 184, 0.2);
            margin-top: 0.6rem;
            overflow: hidden;
        }
        .health-bar-fill {
            height: 100%;
            border-radius: 9999px;
            transition: width 0.3s ease;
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

        #sidebar h1 { margin-top: 0; font-size: 1.5rem; margin-bottom: 1.5rem; }

        #sidebar-actions {
            margin-top: auto;
            display: flex;
            flex-direction: column;
            gap: 0.45rem;
            margin-bottom: 0.75rem;
        }
        .sidebar-btn {
            width: 100%;
            text-align: left;
            display: flex;
            align-items: center;
            gap: 0.45rem;
            padding: 0.55rem 0.8rem;
            font-size: 0.8rem;
        }
        #active-theme-indicator {
            padding: 0.75rem;
            border-radius: 8px;
            border: 1px solid var(--glass-border);
            background: rgba(15, 23, 42, 0.55);
            font-size: 0.78rem;
            color: var(--text-secondary);
        }
        #active-theme-indicator .theme-dot {
            display: inline-block;
            width: 9px;
            height: 9px;
            border-radius: 50%;
            margin-right: 0.45rem;
            vertical-align: middle;
        }
        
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
            background: var(--theme-soft-bg);
            color: var(--theme-accent);
            border-left: 3px solid var(--theme-accent-secondary);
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
            margin-bottom: 1.5rem;
        }

        .stat-card h3 { margin: 0 0 0.5rem 0; font-size: 0.85rem; color: var(--text-secondary); text-transform: uppercase; letter-spacing: 0.05em; }
        .stat-card .value { font-size: 2.2rem; font-weight: bold; margin: 0; }

        /* Language Breakdown */
        .lang-bar {
            display: flex;
            height: 12px;
            border-radius: 9999px;
            overflow: hidden;
            background: rgba(15, 23, 42, 0.8);
            border: 1px solid rgba(148, 163, 184, 0.18);
            margin: 0.85rem 0 1rem 0;
        }
        .lang-bar-seg {
            height: 100%;
            transition: width 0.3s ease;
            cursor: pointer;
        }
        .lang-bar-seg:hover { filter: brightness(1.2); }
        .lang-chips {
            display: flex;
            flex-wrap: wrap;
            gap: 0.75rem;
        }
        .lang-chip {
            display: inline-flex;
            align-items: center;
            gap: 0.5rem;
            padding: 0.5rem 0.85rem;
            border-radius: 10px;
            background: rgba(15, 23, 42, 0.65);
            border: 1px solid rgba(148, 163, 184, 0.22);
            cursor: pointer;
            transition: transform 0.15s ease, border-color 0.15s ease;
            font-size: 0.85rem;
        }
        .lang-chip:hover { transform: translateY(-1px); }
        .lang-dot {
            width: 10px;
            height: 10px;
            border-radius: 50%;
            flex-shrink: 0;
        }

        /* Tables */
        table { width: 100%; border-collapse: collapse; margin-top: 0.5rem; }
        th, td { padding: 0.85rem 1rem; text-align: left; border-bottom: 1px solid var(--glass-border); font-size: 0.9rem; }
        th { color: var(--theme-accent); font-weight: 600; position: sticky; top: 0; background: var(--bg-color); z-index: 1; }
        tr:hover { background: rgba(255,255,255,0.03); }
        
        .file-link { cursor: pointer; color: var(--theme-accent-secondary); text-decoration: none; font-weight: 500; }
        .file-link:hover { text-decoration: underline; color: var(--theme-accent); }

        .badge {
            padding: 0.25rem 0.75rem;
            border-radius: 9999px;
            font-size: 0.75rem;
            font-weight: 600;
            background: var(--theme-soft-bg);
            color: var(--theme-accent);
            border: 1px solid var(--glass-border);
            display: inline-flex;
            align-items: center;
            gap: 0.35rem;
            white-space: nowrap;
        }

        /* Detail View */
        .detail-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 1.5rem; margin-top: 1.5rem; }
        .edge-item { padding: 0.6rem 0.8rem; border-left: 3px solid var(--theme-accent-secondary); margin-bottom: 0.5rem; background: rgba(0,0,0,0.25); border-radius: 0 6px 6px 0; font-family: monospace; font-size: 0.85rem; cursor: pointer; }
        .edge-item:hover { background: var(--theme-soft-bg); color: var(--theme-accent); }

        /* Visual Graph Controls & Canvas */
        .graph-toolbar {
            display: flex;
            gap: 1rem;
            align-items: center;
            margin-bottom: 1rem;
            flex-wrap: wrap;
        }

        .btn {
            background: var(--theme-soft-bg);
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
            background: var(--theme-glow);
            color: var(--text-primary);
            border-color: var(--theme-accent);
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
        .search-input:focus { border-color: var(--theme-accent); }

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
            background: rgba(15, 23, 42, 0.90);
            backdrop-filter: blur(8px);
            border: 1px solid var(--glass-border);
            padding: 0.75rem 1rem;
            border-radius: 8px;
            font-size: 0.75rem;
            z-index: 5;
            max-height: 260px;
            overflow-y: auto;
            min-width: 185px;
        }
        .legend-item {
            display: flex;
            align-items: center;
            gap: 0.5rem;
            margin-bottom: 0.3rem;
        }
        .legend-item.clickable {
            cursor: pointer;
            padding: 0.15rem 0.3rem;
            border-radius: 4px;
            transition: background 0.15s ease;
        }
        .legend-item.clickable:hover {
            background: rgba(255, 255, 255, 0.08);
        }
        .legend-item.active {
            background: rgba(255, 255, 255, 0.12);
            font-weight: 600;
        }
        .legend-divider {
            border-top: 1px solid rgba(148, 163, 184, 0.2);
            margin: 0.45rem 0;
        }
        .legend-color { width: 10px; height: 10px; border-radius: 50%; flex-shrink: 0; }
        .legend-count { margin-left: auto; color: var(--text-secondary); font-variant-numeric: tabular-nums; }

        .graph-tooltip {
            position: absolute;
            pointer-events: none;
            background: rgba(15, 23, 42, 0.96);
            border: 1px solid var(--theme-accent);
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
        <div class="nav-item active" data-view="overview" onclick="switchView('overview')">📊 Overview Dashboard</div>
        <div class="nav-item" data-view="arch-intel" onclick="switchView('arch-intel')">🏗️ Architecture Analysis</div>
        <div class="nav-item" data-view="architecture" onclick="switchView('architecture')">🌐 Connection Graphics</div>
        <div class="nav-item" data-view="files" onclick="switchView('files')">📁 File Explorer</div>
        <div class="nav-item" data-view="issues" onclick="switchView('issues')">⚠️ Issues & Risk</div>
        <div id="sidebar-actions">
            <button class="btn sidebar-btn" onclick="downloadHTMLReport()">⬇️ Download HTML</button>
            <button class="btn sidebar-btn" onclick="downloadJSONReport()">⬇️ Download JSON</button>
        </div>
        <div id="active-theme-indicator">Theme: Multi-Language</div>
    </div>

    <div id="main-content">
        <div id="app">Initializing interactive engine...</div>
        
        <div id="overview" class="view-section active">
            <h2 class="gradient-text">Repository Architecture Overview</h2>
            <div id="partial-banner" style="display:none; margin-bottom:1.25rem; padding:0.85rem 1.1rem; border-radius:10px; border:1px solid rgba(245,158,11,0.55); background:rgba(245,158,11,0.12); color:#fbbf24; font-size:0.9rem;"></div>
            <div class="dashboard-grid" id="dashboard-stats"></div>

            <div class="glass-panel" id="language-breakdown-panel" style="margin-bottom: 1.5rem;">
                <h3 style="margin-top: 0; color: var(--theme-accent)">Languages Breakdown</h3>
                <div id="language-breakdown"></div>
                <div id="language-stats-table" style="margin-top: 1rem; overflow-x: auto;"></div>
            </div>
            
            <div class="glass-panel">
                <h3 style="margin-top: 0; color: var(--theme-accent)">Quick Start File-to-File Explorer</h3>
                <p style="color: var(--text-secondary); margin-bottom: 0;">Click on "Connection Graphics" tab, a language chip above, or any file in "File Explorer" to visually explore incoming and outgoing file dependencies.</p>
            </div>
        </div>

        <div id="arch-intel" class="view-section">
            <h2 class="gradient-text">Advanced Architecture Analysis</h2>
            <div id="arch-empty-notice" class="glass-panel" style="display:none; color:var(--text-secondary);">No advanced architecture report data is embedded in this report.</div>
            <div id="arch-intel-content">
                <div class="dashboard-grid" id="arch-health-cards"></div>
                <div class="glass-panel" style="margin-bottom:1.5rem;">
                    <h3 style="margin-top:0; color:var(--theme-accent);">Architecture Health Breakdown</h3>
                    <div id="arch-health-categories"></div>
                </div>
                <div class="glass-panel" style="margin-bottom:1.5rem;">
                    <h3 style="margin-top:0; color:var(--theme-accent);">Prioritized Recommendations</h3>
                    <div id="arch-recommendations"></div>
                </div>
                <div class="glass-panel" style="margin-bottom:1.5rem;">
                    <h3 style="margin-top:0; color:var(--theme-accent);">Circular Dependencies &amp; Representative Chains</h3>
                    <div id="arch-cycles"></div>
                    <div id="arch-chains" style="margin-top:1rem;"></div>
                </div>
                <div class="glass-panel" style="margin-bottom:1.5rem; overflow-x:auto;">
                    <h3 style="margin-top:0; color:var(--theme-accent);">Module Coupling &amp; Cohesion</h3>
                    <div id="arch-coupling-cohesion"></div>
                </div>
                <div class="glass-panel" style="margin-bottom:1.5rem;">
                    <h3 style="margin-top:0; color:var(--theme-accent);">Detected Architectural Layers</h3>
                    <div id="arch-layers"></div>
                </div>
                <div class="glass-panel" style="margin-bottom:1.5rem;">
                    <h3 style="margin-top:0; color:#fb7185;">Architectural Violations</h3>
                    <div id="arch-violations"></div>
                </div>
                <div class="glass-panel" style="margin-bottom:1.5rem; overflow-x:auto;">
                    <h3 style="margin-top:0; color:#fbbf24;">Complexity &amp; Coupling Risk Hotspots</h3>
                    <div id="arch-hotspots"></div>
                </div>
                <div class="glass-panel" style="margin-bottom:1.5rem; overflow-x:auto;">
                    <h3 style="margin-top:0; color:var(--text-secondary);">Isolated &amp; Entry-Point Components</h3>
                    <div id="arch-isolated"></div>
                </div>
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
                    <div class="graph-legend" id="graph-legend">
                        <div style="font-weight:600; margin-bottom:0.4rem; color:var(--theme-accent)">Graph Legend</div>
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
                    <thead><tr><th>File Path</th><th>Language</th><th>Package / Directory</th><th>LOC</th><th>Complexity</th><th>Functions</th><th>Visual Link</th></tr></thead>
                    <tbody></tbody>
                </table>
            </div>
        </div>

        <div id="file-detail" class="view-section">
            <button onclick="switchView('files')" class="btn" style="width:fit-content; margin-bottom:1rem;">← Back to Files</button>
            <h2 class="gradient-text" id="detail-title">File Details</h2>
            <div class="glass-panel">
                <div class="dashboard-grid" id="detail-stats"></div>
                
                <h3 style="color:var(--theme-accent); margin-top:1rem;">Declared Functions & Methods</h3>
                <div id="detail-functions" style="margin-bottom:1.5rem;"></div>

                <div id="detail-structures" style="margin-bottom:1.5rem;"></div>

                <div class="detail-grid">
                    <div>
                        <h3 style="color:var(--neon-cyan)">Outbound Connected Files (Imports)</h3>
                        <div id="detail-imports"></div>
                    </div>
                    <div>
                        <h3 style="color:var(--theme-accent-secondary)">Inbound Connected Files (Used By)</h3>
                        <div id="detail-dependents"></div>
                    </div>
                </div>
            </div>
        </div>
        
        <div id="issues" class="view-section">
            <h2 class="gradient-text">Detected Architectural Issues & Diagnostics</h2>
            <div class="glass-panel" id="issues-list" style="margin-bottom: 1.5rem;"></div>
            <div class="glass-panel" id="diagnostics-panel" style="margin-bottom: 1.5rem; display:none;">
                <h3 style="margin-top:0; color:#fbbf24;">Parsing & Analysis Diagnostics</h3>
                <div id="diagnostics-list"></div>
            </div>
            <div class="glass-panel" id="skipped-panel" style="display:none;">
                <h3 style="margin-top:0; color:var(--text-secondary);">Skipped & Unsupported Files</h3>
                <div id="skipped-list" style="overflow-x:auto;"></div>
            </div>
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
        let didDrag = false;
        let downPos = { x: 0, y: 0 };
        let startPan = { x: 0, y: 0 };
        let hoveredNode = null;
        let selectedNode = null;
        let physicsRunning = true;
        let animFrameId = null;
        let searchQuery = "";
        let selectedLang = "";
        let defaultThemeLang = "";

        const LANG_THEMES = {
            'go':         { color: '#38bdf8', accent: '#06b6d4', label: 'Go' },
            'javascript': { color: '#facc15', accent: '#f59e0b', label: 'JavaScript' },
            'typescript': { color: '#3b82f6', accent: '#60a5fa', label: 'TypeScript' },
            'python':     { color: '#10b981', accent: '#34d399', label: 'Python' },
            'java':       { color: '#f97316', accent: '#fb923c', label: 'Java' },
            'c':          { color: '#a855f7', accent: '#c084fc', label: 'C' },
            'cpp':        { color: '#ec4899', accent: '#f472b6', label: 'C++' },
            'c++':        { color: '#ec4899', accent: '#f472b6', label: 'C++' },
            'csharp':     { color: '#8b5cf6', accent: '#a78bfa', label: 'C#' },
            'c#':         { color: '#8b5cf6', accent: '#a78bfa', label: 'C#' },
            'rust':       { color: '#f43f5e', accent: '#fb7185', label: 'Rust' },
            'php':        { color: '#818cf8', accent: '#a5b4fc', label: 'PHP' },
            'ruby':       { color: '#e11d48', accent: '#fb7185', label: 'Ruby' },
            'kotlin':     { color: '#c084fc', accent: '#a855f7', label: 'Kotlin' },
            'swift':      { color: '#fb923c', accent: '#f97316', label: 'Swift' },
            'sql':        { color: '#14b8a6', accent: '#2dd4bf', label: 'SQL' },
            'shell':      { color: '#84cc16', accent: '#a3e635', label: 'Shell' },
            'bash':       { color: '#84cc16', accent: '#a3e635', label: 'Shell' },
            'sh':         { color: '#84cc16', accent: '#a3e635', label: 'Shell' },
            'html':       { color: '#e44d26', accent: '#f97316', label: 'HTML' },
            'css':        { color: '#38a1f3', accent: '#60a5fa', label: 'CSS' },
            'dockerfile': { color: '#2496ed', accent: '#38bdf8', label: 'Dockerfile' },
            'makefile':   { color: '#eab308', accent: '#facc15', label: 'Makefile' },
            'groovy':     { color: '#4298b8', accent: '#38bdf8', label: 'Groovy' },
            'unknown':    { color: '#94a3b8', accent: '#64748b', label: 'Unknown' }
        };

        const FALLBACK_COLORS = ['#2dd4bf', '#fbbf24', '#fb7185', '#a78bfa', '#34d399', '#60a5fa', '#f472b6', '#a3e635'];

        function escapeHtml(str) {
            return String(str == null ? '' : str)
                .replace(/&/g, '&amp;')
                .replace(/</g, '&lt;')
                .replace(/>/g, '&gt;')
                .replace(/"/g, '&quot;')
                .replace(/'/g, '&#39;');
        }

        function hexToRgba(hex, alpha) {
            const clean = String(hex || '').replace('#', '');
            if (clean.length !== 6) return 'rgba(148, 163, 184, ' + alpha + ')';
            const r = parseInt(clean.substring(0, 2), 16);
            const g = parseInt(clean.substring(2, 4), 16);
            const b = parseInt(clean.substring(4, 6), 16);
            return 'rgba(' + r + ', ' + g + ', ' + b + ', ' + alpha + ')';
        }

        function getLangTheme(lang) {
            const key = String(lang || 'unknown').trim().toLowerCase();
            if (LANG_THEMES[key]) {
                return LANG_THEMES[key];
            }
            let hash = 0;
            for (let i = 0; i < key.length; i++) {
                hash = (hash * 31 + key.charCodeAt(i)) | 0;
            }
            const color = FALLBACK_COLORS[Math.abs(hash) % FALLBACK_COLORS.length];
            return { color: color, accent: color, label: lang || 'Unknown' };
        }

        function getNodeColor(node) {
            return getLangTheme(node.language).color;
        }

        function computeLanguageStats() {
            const files = (globalData && globalData.files) ? globalData.files : [];
            const statsMap = new Map();
            let totalLines = 0;

            files.forEach(f => {
                const lang = (f.language && String(f.language).trim()) ? String(f.language).trim() : 'Unknown';
                const lines = f.lines || 0;
                totalLines += lines;
                const entry = statsMap.get(lang) || { name: lang, files: 0, lines: 0 };
                entry.files += 1;
                entry.lines += lines;
                statsMap.set(lang, entry);
            });

            const list = Array.from(statsMap.values()).sort((a, b) => {
                if (b.lines !== a.lines) return b.lines - a.lines;
                if (b.files !== a.files) return b.files - a.files;
                return a.name.localeCompare(b.name);
            });

            const totalFiles = files.length || 1;
            list.forEach(item => {
                item.pct = totalLines > 0 ? (item.lines * 100 / totalLines) : (item.files * 100 / totalFiles);
                item.theme = getLangTheme(item.name);
            });

            return list;
        }

        function applyLanguageTheme(langName) {
            const root = document.documentElement;
            const indicator = document.getElementById('active-theme-indicator');
            if (!langName) {
                root.style.setProperty('--theme-accent', '#38bdf8');
                root.style.setProperty('--theme-accent-secondary', '#a855f7');
                root.style.setProperty('--glass-border', 'rgba(139, 92, 246, 0.25)');
                root.style.setProperty('--theme-soft-bg', 'rgba(139, 92, 246, 0.14)');
                root.style.setProperty('--theme-glow', 'rgba(56, 189, 248, 0.28)');
                if (indicator) {
                    indicator.innerHTML = 'Theme: <strong style="color:var(--text-primary)">Multi-Language</strong>';
                }
                return;
            }
            const t = getLangTheme(langName);
            root.style.setProperty('--theme-accent', t.color);
            root.style.setProperty('--theme-accent-secondary', t.accent);
            root.style.setProperty('--glass-border', hexToRgba(t.color, 0.30));
            root.style.setProperty('--theme-soft-bg', hexToRgba(t.color, 0.15));
            root.style.setProperty('--theme-glow', hexToRgba(t.color, 0.32));
            if (indicator) {
                indicator.innerHTML = '<span class="theme-dot" style="background:' + t.color + '"></span>Theme: <strong style="color:' + t.color + '">' + escapeHtml(langName) + '</strong>';
            }
        }

        function langBadgeHtml(langName) {
            const label = langName || 'Unknown';
            const t = getLangTheme(label);
            return '<span class="badge" style="background:' + hexToRgba(t.color, 0.15) + ';color:' + t.color + ';border-color:' + hexToRgba(t.color, 0.42) + ';">' +
                '<span class="lang-dot" style="width:7px;height:7px;background:' + t.color + ';"></span>' +
                escapeHtml(label) +
            '</span>';
        }

        function initApp(data) {
            globalData = data;
            document.getElementById('app').style.display = 'none';

            const langStats = computeLanguageStats();
            if (langStats.length === 1) {
                defaultThemeLang = langStats[0].name;
            } else if (langStats.length > 1 && langStats[0].pct >= 65) {
                defaultThemeLang = langStats[0].name;
            } else {
                defaultThemeLang = '';
            }
            applyLanguageTheme(defaultThemeLang);

            renderOverview(langStats);
            renderArchitectureIntel();
            renderFiles();
            renderEdgesTable();
            renderIssues();
            renderDiagnosticsAndSkipped();
            initLangFilter(langStats);
            renderGraphLegend(langStats);
            initVisualGraph();
        }

        function switchView(viewId) {
            document.querySelectorAll('.view-section').forEach(el => el.classList.remove('active'));
            document.querySelectorAll('.nav-item').forEach(el => el.classList.remove('active'));
            
            const targetSection = document.getElementById(viewId);
            if (targetSection) targetSection.classList.add('active');
            
            const navItems = document.querySelectorAll('.nav-item');
            for (let item of navItems) {
                const dv = item.getAttribute('data-view');
                if (dv === viewId || (viewId === 'file-detail' && dv === 'files')) {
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

        function renderArchitectureIntel() {
            const arch = globalData && globalData.architecture;
            const emptyEl = document.getElementById('arch-empty-notice');
            const contentEl = document.getElementById('arch-intel-content');
            if (!arch) {
                if (emptyEl) emptyEl.style.display = 'block';
                if (contentEl) contentEl.style.display = 'none';
                return;
            }
            if (emptyEl) emptyEl.style.display = 'none';
            if (contentEl) contentEl.style.display = 'block';

            const ah = arch.architecture_health || {};
            const gs = arch.graphSummary || {};
            const cov = arch.coverage || {};
            const score = typeof ah.score === 'number' ? ah.score : 0;
            const scoreColor = score >= 80 ? '#10b981' : (score >= 55 ? '#f59e0b' : '#f43f5e');
            const covPct = typeof cov.overallCoverage === 'number' ? Math.round(cov.overallCoverage * 100) : 0;

            document.getElementById('arch-health-cards').innerHTML =
                '<div class="glass-panel stat-card" style="border-color:' + hexToRgba(scoreColor, 0.5) + ';">' +
                    '<h3>Architecture Health</h3>' +
                    '<p class="value" style="color:' + scoreColor + ';">' + score + '<span style="font-size:1.1rem; color:var(--text-secondary);"> / 100</span></p>' +
                    '<div class="health-bar-track"><div class="health-bar-fill" style="width:' + score + '%; background:' + scoreColor + ';"></div></div>' +
                    '<div class="stat-subtext">' + escapeHtml(ah.rating || 'N/A') + ' • Confidence: ' + escapeHtml(ah.confidence || 'Low') + '</div>' +
                '</div>' +
                '<div class="glass-panel stat-card"><h3>Data Coverage</h3><p class="value">' + covPct + '%</p><div class="stat-subtext">' + (cov.analyzedFiles || 0) + '/' + (cov.supportedFiles || 0) + ' supported files</div></div>' +
                '<div class="glass-panel stat-card"><h3>Dependency Counts</h3><p class="value">' + (gs.internalDependencies || 0) + '</p><div class="stat-subtext">Ext: ' + (gs.externalDependencies || 0) + ' • Std: ' + (gs.stdlibDependencies || 0) + ' • Unres: ' + (gs.unresolvedDependencies || 0) + '</div></div>' +
                '<div class="glass-panel stat-card"><h3>Cycles &amp; Violations</h3><p class="value" style="color:' + (((arch.cycles || []).length + (arch.violations || []).length) > 0 ? '#f43f5e' : '#10b981') + ';">' + (arch.cycles || []).length + ' / ' + (arch.violations || []).length + '</p><div class="stat-subtext">Cycles / Boundary Violations</div></div>';

            const breakdown = ah.breakdown || [];
            document.getElementById('arch-health-categories').innerHTML = breakdown.length ?
                breakdown.map(b => {
                    const col = b.score >= 80 ? '#10b981' : (b.score >= 55 ? '#f59e0b' : '#f43f5e');
                    const ev = (b.evidence || []).map(e => '<div style="font-size:0.8rem; color:var(--text-secondary);">• ' + escapeHtml(e) + '</div>').join('');
                    return '<div style="margin-bottom:0.9rem;">' +
                        '<div style="display:flex; justify-content:space-between; font-size:0.9rem;"><strong>' + escapeHtml(b.category.replace(/_/g, ' ')) + '</strong><span style="color:' + col + '; font-weight:600;">' + b.score + '/100 (weight ' + Math.round((b.weight || 0) * 100) + '%)</span></div>' +
                        '<div class="health-bar-track"><div class="health-bar-fill" style="width:' + b.score + '%; background:' + col + ';"></div></div>' +
                        ev + '</div>';
                }).join('') : '<p style="color:var(--text-secondary); margin:0;">No category breakdown available.</p>';

            const recs = arch.recommendations || [];
            document.getElementById('arch-recommendations').innerHTML = recs.length ?
                recs.map(r => '<div style="border-left:3px solid var(--theme-accent); padding:0.5rem 0.9rem; margin-bottom:0.75rem; background:rgba(15,23,42,0.45); border-radius:0 8px 8px 0;">' +
                    '<div style="font-weight:600;">#' + r.priority + ' ' + escapeHtml(r.title) + ' <span class="badge">' + escapeHtml(r.severity) + '</span></div>' +
                    '<div style="font-size:0.85rem; color:var(--text-secondary); margin:0.25rem 0;">' + escapeHtml(r.rationale) + '</div>' +
                    '<div style="font-size:0.85rem;"><strong>Action:</strong> ' + escapeHtml(r.action) + '</div></div>').join('') :
                '<p style="color:#10b981; margin:0;">✅ No urgent architectural remediations recommended.</p>';

            const cycles = arch.cycles || [];
            document.getElementById('arch-cycles').innerHTML = cycles.length ?
                cycles.map(c => '<div style="margin-bottom:0.75rem; padding:0.65rem 0.9rem; border-radius:8px; border:1px solid rgba(244,63,94,0.35); background:rgba(244,63,94,0.08);">' +
                    '<strong>[' + escapeHtml(c.scope) + '] ' + escapeHtml(c.severity.toUpperCase()) + '</strong> — ' + c.nodeCount + ' nodes, ' + c.internalEdgeCount + ' internal edges<br/>' +
                    '<code style="font-size:0.8rem;">' + escapeHtml((c.representativePath || []).join(' → ')) + '</code>' +
                    '<div style="font-size:0.8rem; color:var(--text-secondary); margin-top:0.25rem;">' + escapeHtml(c.remediation) + '</div></div>').join('') :
                '<p style="color:#10b981; margin:0;">✅ No circular dependencies detected.</p>';

            const chains = arch.dependencyChains || [];
            document.getElementById('arch-chains').innerHTML = chains.length ?
                '<h4 style="margin:0.8rem 0 0.4rem 0; color:var(--text-secondary);">Representative Dependency Chains</h4>' +
                chains.slice(0, 8).map(ch => '<div style="font-family:monospace; font-size:0.8rem; margin-bottom:0.35rem; color:var(--neon-cyan);">' + escapeHtml((ch.nodes || []).join(' → ')) + '</div>').join('') : '';

            const coup = arch.coupling || [];
            const cohMap = {};
            (arch.cohesion || []).forEach(c => { cohMap[c.module] = c; });
            document.getElementById('arch-coupling-cohesion').innerHTML = coup.length ?
                '<table><thead><tr><th>Module</th><th>Ca</th><th>Ce</th><th>Instability</th><th>Conc.</th><th>Cohesion</th><th>Conf.</th><th>Flags</th></tr></thead><tbody>' +
                coup.map(c => {
                    const ch = cohMap[c.module] || {};
                    const inst = (c.instability === null || c.instability === undefined) ? 'n/a' : c.instability.toFixed(2);
                    const cohVal = typeof ch.cohesionIndicator === 'number' ? ch.cohesionIndicator.toFixed(2) : 'n/a';
                    return '<tr><td style="font-family:monospace;">' + escapeHtml(c.module) + '</td><td>' + c.afferentCoupling + '</td><td>' + c.efferentCoupling + '</td><td>' + inst + '</td><td>' + Math.round((c.concentration || 0) * 100) + '%</td><td>' + cohVal + '</td><td>' + escapeHtml(ch.confidence || 'Low') + '</td><td>' + escapeHtml((c.flags || []).join(', ') || '—') + '</td></tr>';
                }).join('') + '</tbody></table>' : '<p style="color:var(--text-secondary); margin:0;">No module metrics available.</p>';

            const lsum = arch.layerSummary || [];
            document.getElementById('arch-layers').innerHTML = lsum.length ?
                lsum.map(l => '<div style="margin-bottom:0.5rem;"><span class="badge">' + escapeHtml(l.layer) + ' (' + l.count + ')</span> <span style="font-family:monospace; font-size:0.8rem; color:var(--text-secondary);">' + escapeHtml((l.modules || []).join(', ')) + '</span></div>').join('') :
                '<p style="color:var(--text-secondary); margin:0;">No layers inferred.</p>';

            const viols = arch.violations || [];
            document.getElementById('arch-violations').innerHTML = viols.length ?
                viols.map(v => '<div style="margin-bottom:0.7rem; padding:0.65rem 0.9rem; border-radius:8px; border:1px solid rgba(244,63,94,0.35); background:rgba(15,23,42,0.5);">' +
                    '<strong>' + escapeHtml(v.ruleName) + '</strong> <span class="badge">' + escapeHtml(v.severity) + '</span> <span class="badge">' + escapeHtml(v.ruleId) + '</span><br/>' +
                    '<div style="font-size:0.82rem; color:var(--text-secondary); margin-top:0.25rem;">' + escapeHtml(v.explanation) + '</div>' +
                    '<div style="font-size:0.8rem;"><strong>Actual:</strong> <code>' + escapeHtml(v.actualRelation) + '</code> • <strong>Fix:</strong> ' + escapeHtml(v.remediation) + '</div></div>').join('') :
                '<p style="color:#10b981; margin:0;">✅ No architectural violations detected.</p>';

            const hotspots = (arch.hotspots || []).slice(0, 15);
            document.getElementById('arch-hotspots').innerHTML = hotspots.length ?
                '<table><thead><tr><th>File</th><th>Risk</th><th>Category</th><th>Cyclo.</th><th>LOC</th><th>Fan-In/Out</th><th>Cycle</th><th>Next Action</th></tr></thead><tbody>' +
                hotspots.map(h => '<tr><td style="font-family:monospace;">' + escapeHtml(h.path) + '</td><td><strong>' + h.riskScore.toFixed(1) + '</strong></td><td>' + escapeHtml(h.riskCategory) + '</td><td>' + (h.metrics ? h.metrics.cyclomaticComplexity : 0) + '</td><td>' + (h.metrics ? h.metrics.lines : 0) + '</td><td>' + (h.metrics ? h.metrics.fanIn : 0) + '/' + (h.metrics ? h.metrics.fanOut : 0) + '</td><td>' + (h.metrics && h.metrics.inCycle ? 'Yes' : 'No') + '</td><td style="font-size:0.8rem;">' + escapeHtml(h.nextAction) + '</td></tr>').join('') +
                '</tbody></table>' : '<p style="color:var(--text-secondary); margin:0;">No hotspots identified.</p>';

            const iso = arch.isolatedComponents || [];
            document.getElementById('arch-isolated').innerHTML = iso.length ?
                '<table><thead><tr><th>Module</th><th>Label</th><th>Fan-In/Out</th><th>Reachable</th><th>Confidence</th><th>Explanation</th></tr></thead><tbody>' +
                iso.map(i => '<tr><td style="font-family:monospace;">' + escapeHtml(i.module) + '</td><td><span class="badge">' + escapeHtml(i.label) + '</span></td><td>' + i.fanIn + '/' + i.fanOut + '</td><td>' + (i.reachable ? 'Yes' : 'No') + '</td><td>' + escapeHtml(i.confidence) + '</td><td style="font-size:0.8rem;">' + escapeHtml(i.explanation) + '</td></tr>').join('') +
                '</tbody></table>' : '<p style="color:var(--text-secondary); margin:0;">No isolated or entry-point modules flagged.</p>';
        }

        function renderOverview(langStats) {
            const stats = document.getElementById('dashboard-stats');
            const banner = document.getElementById('partial-banner');
            const meta = globalData.metadata || {};
            const health = globalData.health || {};
            const rawScore = (typeof health.overall === 'number' && !Number.isNaN(health.overall)) ? health.overall : 0;
            const score = Math.max(0, Math.min(100, Math.round(rawScore)));
            const scoreColor = score >= 80 ? '#10b981' : (score >= 50 ? '#f59e0b' : '#f43f5e');
            const scoreLabel = score >= 80 ? 'Healthy' : (score >= 50 ? 'Needs Attention' : 'Critical');
            const confidence = (typeof health.confidence === 'number' && !Number.isNaN(health.confidence)) ? health.confidence : null;
            const diags = globalData.diagnostics || [];
            const skippedCount = typeof globalData.skippedFiles === 'number' ? globalData.skippedFiles : (globalData.skipped ? globalData.skipped.length : 0);
            const supportedCount = typeof globalData.supportedFiles === 'number' ? globalData.supportedFiles : (globalData.files ? globalData.files.length : 0);
            const unsupportedCount = typeof globalData.unsupportedFiles === 'number' ? globalData.unsupportedFiles : 0;
            const analyzedCount = globalData.files ? globalData.files.length : 0;

            if (banner) {
                if (globalData.partial || diags.length > 0) {
                    banner.style.display = 'block';
                    banner.innerHTML = '⚠️ <strong>Partial analysis:</strong> ' + diags.length + ' diagnostic' + (diags.length === 1 ? '' : 's') + ' recorded. Valid files were analyzed successfully. Open <strong>Issues &amp; Risk</strong> for details.';
                } else {
                    banner.style.display = 'none';
                }
            }
            
            stats.innerHTML = 
                '<div class="glass-panel stat-card" style="border-color:' + hexToRgba(scoreColor, 0.45) + ';">' +
                    '<h3>Health Score</h3>' +
                    '<p class="value" style="color:' + scoreColor + '; -webkit-text-fill-color:' + scoreColor + ';">' + score + '<span style="font-size:1.1rem; color:var(--text-secondary); -webkit-text-fill-color:var(--text-secondary); font-weight:500;">/100</span></p>' +
                    '<div class="health-bar-track"><div class="health-bar-fill" style="width:' + score + '%; background:' + scoreColor + ';"></div></div>' +
                    '<div style="margin-top:0.45rem; font-size:0.78rem; color:' + scoreColor + '; font-weight:600;">' + scoreLabel + (confidence !== null ? ' <span style="color:var(--text-secondary); font-weight:400;">• ' + confidence + '% confidence</span>' : '') + '</div>' +
                '</div>' +
                '<div class="glass-panel stat-card">' +
                    '<h3>Repository Target</h3>' +
                    '<p class="value" style="font-size:1.4rem; word-break:break-all;">' + escapeHtml(meta.name || 'Local') + '</p>' +
                    '<div style="margin-top:0.4rem; font-size:0.78rem; color:var(--text-secondary);">Status: <strong style="color:' + (globalData.partial ? '#fbbf24' : '#10b981') + ';">' + (globalData.partial ? 'Partial' : 'Complete') + '</strong></div>' +
                '</div>' +
                '<div class="glass-panel stat-card">' +
                    '<h3>Files Analyzed</h3>' +
                    '<p class="value">' + analyzedCount + '</p>' +
                    '<div style="margin-top:0.4rem; font-size:0.78rem; color:var(--text-secondary);">Supported: ' + supportedCount + ' • Unsupported: ' + unsupportedCount + ' • Skipped: ' + skippedCount + '</div>' +
                '</div>' +
                '<div class="glass-panel stat-card">' +
                    '<h3>File Connections</h3>' +
                    '<p class="value">' + (globalData.graph && globalData.graph.edges ? globalData.graph.edges.length : 0) + '</p>' +
                    '<div style="margin-top:0.4rem; font-size:0.78rem; color:var(--text-secondary);">Diagnostics: ' + diags.length + '</div>' +
                '</div>';

            const breakdownEl = document.getElementById('language-breakdown');
            const statsTableEl = document.getElementById('language-stats-table');
            if (!langStats || langStats.length === 0) {
                breakdownEl.innerHTML = '<p style="color:var(--text-secondary); margin:0;">No analyzed language files found.</p>';
                if (statsTableEl) statsTableEl.innerHTML = '';
                return;
            }

            const barHtml = '<div class="lang-bar">' + langStats.map(item =>
                '<div class="lang-bar-seg" data-lang="' + escapeHtml(item.name) + '" title="' + escapeHtml(item.name) + ': ' + item.pct.toFixed(1) + '% (' + item.files + ' files)" style="width:' + Math.max(item.pct, 1) + '%; background:' + item.theme.color + ';"></div>'
            ).join('') + '</div>';

            const chipsHtml = '<div class="lang-chips">' + langStats.map(item =>
                '<div class="lang-chip" data-lang="' + escapeHtml(item.name) + '" style="border-color:' + hexToRgba(item.theme.color, 0.45) + ';">' +
                    '<span class="lang-dot" style="background:' + item.theme.color + ';"></span>' +
                    '<strong style="color:' + item.theme.color + ';">' + escapeHtml(item.name) + '</strong>' +
                    '<span style="color:var(--text-secondary);">' + item.pct.toFixed(1) + '% • ' + item.files + ' file' + (item.files === 1 ? '' : 's') + ' • ' + item.lines + ' LOC</span>' +
                '</div>'
            ).join('') + '</div>';

            breakdownEl.innerHTML = barHtml + chipsHtml;
            breakdownEl.querySelectorAll('[data-lang]').forEach(el => {
                el.addEventListener('click', () => {
                    const lang = el.getAttribute('data-lang');
                    const select = document.getElementById('graph-lang-filter');
                    select.value = lang;
                    onFilterLang(lang);
                    switchView('architecture');
                    toggleArchView('graph');
                });
            });

            if (statsTableEl && globalData.languages) {
                const rows = langStats.map(item => {
                    const metaLang = globalData.languages[item.name] || {};
                    const typesCount = (metaLang.interfaces || 0) + (metaLang.enums || 0) + (metaLang.typeAliases || 0);
                    const structClassCount = (metaLang.classes || 0) + (metaLang.structs || 0);
                    return '<tr>' +
                        '<td>' + langBadgeHtml(item.name) + '</td>' +
                        '<td>' + item.files + '</td>' +
                        '<td>' + item.lines + '</td>' +
                        '<td>' + ((metaLang.functions || 0) + (metaLang.methods || 0)) + '</td>' +
                        '<td>' + structClassCount + '</td>' +
                        '<td>' + typesCount + '</td>' +
                        '<td>' + (metaLang.imports || 0) + '</td>' +
                        '<td>' + (metaLang.complexity || 0) + '</td>' +
                    '</tr>';
                }).join('');
                statsTableEl.innerHTML = '<table><thead><tr><th>Language</th><th>Files</th><th>LOC</th><th>Funcs/Methods</th><th>Classes/Structs</th><th>Types/Ifaces/Enums</th><th>Imports</th><th>Complexity</th></tr></thead><tbody>' + rows + '</tbody></table>';
            }
        }

        function renderFiles() {
            const tbody = document.querySelector('#files-table tbody');
            const files = globalData.files || [];
            
            tbody.innerHTML = files.map((f, idx) => {
                const lang = f.language || 'Unknown';
                return '<tr>' +
                    '<td><span class="file-link" data-file-idx="' + idx + '">' + escapeHtml(f.path) + '</span></td>' +
                    '<td>' + langBadgeHtml(lang) + '</td>' +
                    '<td><span class="badge">' + escapeHtml(f.package || 'root') + '</span></td>' +
                    '<td>' + (f.lines || 0) + '</td>' +
                    '<td>' + (f.complexity || 0) + '</td>' +
                    '<td>' + (f.functions ? f.functions.length : 0) + '</td>' +
                    '<td><button class="btn" style="padding:0.25rem 0.6rem; font-size:0.75rem;" data-focus-idx="' + idx + '">Inspect Graph</button></td>' +
                '</tr>';
            }).join('');

            tbody.querySelectorAll('[data-file-idx]').forEach(el => {
                el.addEventListener('click', () => {
                    const f = files[Number(el.getAttribute('data-file-idx'))];
                    if (f) openFileDetail(f.path);
                });
            });
            tbody.querySelectorAll('[data-focus-idx]').forEach(el => {
                el.addEventListener('click', () => {
                    const f = files[Number(el.getAttribute('data-focus-idx'))];
                    if (f) focusNodeInGraph(f.path);
                });
            });
        }

        function renderEdgesTable() {
            const tbody = document.querySelector('#edges-table tbody');
            const rawEdges = globalData.graph && globalData.graph.edges ? globalData.graph.edges : [];
            
            tbody.innerHTML = rawEdges.map(e => 
                '<tr>' +
                    '<td style="color:var(--neon-cyan); font-family:monospace;">' + escapeHtml(e.from) + '</td>' +
                    '<td><span class="badge">' + escapeHtml(e.type) + '</span></td>' +
                    '<td style="color:var(--theme-accent-secondary); font-family:monospace;">' + escapeHtml(e.to) + '</td>' +
                    '<td>' + (e.weight || 1) + '</td>' +
                '</tr>'
            ).join('');
        }

        function openFileDetail(path) {
            const file = (globalData.files || []).find(f => f.path === path);
            if (!file) return;

            const lang = file.language || 'Unknown';
            const langTheme = getLangTheme(lang);

            document.getElementById('detail-title').innerText = file.path;
            
            document.getElementById('detail-stats').innerHTML = 
                '<div class="glass-panel stat-card"><h3>Package</h3><p class="value" style="font-size:1.3rem">' + escapeHtml(file.package || 'N/A') + '</p></div>' +
                '<div class="glass-panel stat-card" style="border-color:' + hexToRgba(langTheme.color, 0.45) + ';"><h3>Language</h3><p class="value" style="font-size:1.3rem; color:' + langTheme.color + ';">' + escapeHtml(lang) + '</p></div>' +
                '<div class="glass-panel stat-card"><h3>LOC</h3><p class="value" style="font-size:1.3rem">' + (file.lines || 0) + '</p></div>' +
                '<div class="glass-panel stat-card"><h3>Complexity</h3><p class="value" style="font-size:1.3rem">' + (file.complexity || 0) + '</p></div>';

            const funcs = file.functions || [];
            document.getElementById('detail-functions').innerHTML = funcs.length ? 
                '<div style="display:grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 0.75rem;">' +
                funcs.map(fn => 
                    '<div style="background:rgba(0,0,0,0.3); border:1px solid var(--glass-border); padding:0.6rem 0.8rem; border-radius:6px;">' +
                        '<div style="font-weight:600; color:' + langTheme.color + '; font-family:monospace;">' + escapeHtml(fn.name) + '()</div>' +
                        '<div style="font-size:0.75rem; color:var(--text-secondary)">Complexity: ' + (fn.complexity || 1) + ' | Lines: ' + (fn.lines || 0) + '</div>' +
                    '</div>'
                ).join('') + '</div>' :
                '<p style="color:var(--text-secondary)">No functions extracted.</p>';

            const structsEl = document.getElementById('detail-structures');
            if (structsEl) {
                const groups = [
                    { label: 'Classes', items: file.classes || [] },
                    { label: 'Structs', items: file.structs || [] },
                    { label: 'Interfaces', items: file.interfaces || [] },
                    { label: 'Enums', items: file.enums || [] },
                    { label: 'Type Aliases', items: file.typeAliases || [] },
                ].filter(g => g.items.length > 0);
                structsEl.innerHTML = groups.map(g =>
                    '<h3 style="color:var(--theme-accent); margin-top:1rem;">' + g.label + '</h3>' +
                    '<div style="display:flex; flex-wrap:wrap; gap:0.5rem;">' +
                    g.items.map(s => '<span class="badge">' + escapeHtml(s.name) + '</span>').join('') +
                    '</div>'
                ).join('');
            }

            const rawEdges = globalData.graph && globalData.graph.edges ? globalData.graph.edges : [];
            const imports = rawEdges.filter(e => e.from === path);
            const dependents = rawEdges.filter(e => e.to === path);

            const importsEl = document.getElementById('detail-imports');
            importsEl.innerHTML = imports.length ? 
                imports.map((e, i) => '<div class="edge-item" data-imp-idx="' + i + '">➔ ' + escapeHtml(e.to) + '</div>').join('') : 
                '<p style="color:var(--text-secondary)">No outbound internal dependencies.</p>';
            importsEl.querySelectorAll('[data-imp-idx]').forEach(el => {
                el.addEventListener('click', () => openFileDetail(imports[Number(el.getAttribute('data-imp-idx'))].to));
            });

            const depsEl = document.getElementById('detail-dependents');
            depsEl.innerHTML = dependents.length ? 
                dependents.map((e, i) => '<div class="edge-item" data-dep-idx="' + i + '">⬅ ' + escapeHtml(e.from) + '</div>').join('') : 
                '<p style="color:var(--text-secondary)">No internal files import this.</p>';
            depsEl.querySelectorAll('[data-dep-idx]').forEach(el => {
                el.addEventListener('click', () => openFileDetail(dependents[Number(el.getAttribute('data-dep-idx'))].from));
            });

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
                    '<h3 style="margin:0 0 0.5rem 0; font-size:1rem;">' + escapeHtml(i.rule) + ' <span class="badge" style="background:rgba(244,63,94,0.15);color:var(--danger);border-color:var(--danger)">' + escapeHtml(i.severity) + '</span></h3>' +
                    '<p style="margin:0 0 0.4rem 0; color:var(--text-secondary); font-size:0.85rem;">Target: <span style="color:var(--text-primary); font-family:monospace;">' + escapeHtml(i.file) + '</span></p>' +
                    '<p style="margin:0; font-size:0.9rem;">' + escapeHtml(i.description) + '</p>' +
                '</div>'
            ).join('');
        }

        function renderDiagnosticsAndSkipped() {
            const diagPanel = document.getElementById('diagnostics-panel');
            const diagList = document.getElementById('diagnostics-list');
            const diags = globalData.diagnostics || [];
            if (diagPanel && diagList) {
                if (diags.length === 0) {
                    diagPanel.style.display = 'none';
                } else {
                    diagPanel.style.display = 'block';
                    diagList.innerHTML = diags.map(d => {
                        const loc = d.line ? (':' + d.line + (d.column ? (':' + d.column) : '')) : '';
                        const status = d.status || d.stage || 'error';
                        const badgeColor = status === 'partial' ? '#fbbf24' : '#f43f5e';
                        return '<div style="border-left: 4px solid ' + badgeColor + '; padding: 0.75rem 1rem; margin-bottom: 0.65rem; background:rgba(0,0,0,0.2); border-radius:0 6px 6px 0;">' +
                            '<div style="font-size:0.85rem; margin-bottom:0.25rem;">' +
                                langBadgeHtml(d.language || 'Unknown') + ' ' +
                                '<span class="badge" style="color:' + badgeColor + '; border-color:' + hexToRgba(badgeColor, 0.45) + ';">' + escapeHtml(d.category || d.stage || 'diagnostic') + ' • ' + escapeHtml(status) + '</span> ' +
                                '<span style="font-family:monospace; color:var(--text-primary);">' + escapeHtml(d.path + loc) + '</span>' +
                            '</div>' +
                            '<div style="font-size:0.82rem; color:var(--text-secondary);">' + escapeHtml(d.message) + '</div>' +
                        '</div>';
                    }).join('');
                }
            }

            const skippedPanel = document.getElementById('skipped-panel');
            const skippedList = document.getElementById('skipped-list');
            const skipped = globalData.skipped || [];
            if (skippedPanel && skippedList) {
                if (skipped.length === 0) {
                    skippedPanel.style.display = 'none';
                } else {
                    skippedPanel.style.display = 'block';
                    const rows = skipped.map(s =>
                        '<tr>' +
                            '<td style="font-family:monospace;">' + escapeHtml(s.path) + '</td>' +
                            '<td>' + langBadgeHtml(s.language || 'Unknown') + '</td>' +
                            '<td><span class="badge">' + escapeHtml(s.category || 'skipped') + '</span></td>' +
                            '<td style="color:var(--text-secondary);">' + escapeHtml(s.reason) + '</td>' +
                        '</tr>'
                    ).join('');
                    skippedList.innerHTML = '<table><thead><tr><th>File Path</th><th>Detected Language</th><th>Category</th><th>Reason</th></tr></thead><tbody>' + rows + '</tbody></table>';
                }
            }
        }

        function initLangFilter(langStats) {
            const select = document.getElementById('graph-lang-filter');
            langStats.forEach(item => {
                const opt = document.createElement('option');
                opt.value = item.name;
                opt.innerText = item.name + ' (' + item.files + ')';
                select.appendChild(opt);
            });
        }

        function renderGraphLegend(langStats) {
            const legend = document.getElementById('graph-legend');
            if (!legend) return;

            let html = '<div style="font-weight:600; margin-bottom:0.45rem; color:var(--theme-accent)">Graph Legend</div>';
            if (langStats.length === 0) {
                html += '<div class="legend-item"><span class="legend-color" style="background:#94a3b8"></span> No Files</div>';
            } else {
                langStats.forEach(item => {
                    const isActive = selectedLang && selectedLang === item.name;
                    html += '<div class="legend-item clickable' + (isActive ? ' active' : '') + '" data-legend-lang="' + escapeHtml(item.name) + '">' +
                        '<div class="legend-color" style="background:' + item.theme.color + '"></div>' +
                        '<span>' + escapeHtml(item.name) + ' File</span>' +
                        '<span class="legend-count">' + item.files + '</span>' +
                    '</div>';
                });
            }

            html += '<div class="legend-divider"></div>' +
                '<div class="legend-item"><div class="legend-color" style="background:#06b6d4"></div> Outbound Dependency</div>' +
                '<div class="legend-item"><div class="legend-color" style="background:#a855f7"></div> Inbound Dependent</div>' +
                '<div style="margin-top:0.4rem; color:var(--text-secondary); font-size:0.7rem">Click language to filter • Drag • Zoom</div>';

            legend.innerHTML = html;
            legend.querySelectorAll('[data-legend-lang]').forEach(el => {
                el.addEventListener('click', () => {
                    const lang = el.getAttribute('data-legend-lang');
                    const nextLang = (selectedLang === lang) ? '' : lang;
                    const select = document.getElementById('graph-lang-filter');
                    select.value = nextLang;
                    onFilterLang(nextLang);
                });
            });
        }

        // VISUAL GRAPH ENGINE IMPLEMENTATION
        function initVisualGraph() {
            canvas = document.getElementById('graph-canvas');
            ctx = canvas.getContext('2d');
            resizeCanvas();
            window.addEventListener('resize', resizeCanvas);

            const allFileList = globalData.files || [];
            const rawEdges = globalData.graph && globalData.graph.edges ? globalData.graph.edges : [];
            const MAX_RENDER_NODES = 250;
            let fileList = allFileList;
            if (allFileList.length > MAX_RENDER_NODES) {
                const deg = new Map();
                rawEdges.forEach(e => {
                    deg.set(e.from, (deg.get(e.from) || 0) + 1);
                    deg.set(e.to, (deg.get(e.to) || 0) + 1);
                });
                fileList = allFileList.slice().sort((a, b) => (deg.get(b.path) || 0) - (deg.get(a.path) || 0)).slice(0, MAX_RENDER_NODES);
                const legend = document.getElementById('graph-legend');
                if (legend && !document.getElementById('graph-trunc-notice')) {
                    const notice = document.createElement('div');
                    notice.id = 'graph-trunc-notice';
                    notice.style.cssText = 'margin-top:0.5rem; font-size:0.7rem; color:#fbbf24;';
                    notice.textContent = 'Showing top ' + MAX_RENDER_NODES + ' of ' + allFileList.length + ' nodes by connectivity (full graph in JSON).';
                    legend.appendChild(notice);
                }
            }

            // Build Nodes
            const total = fileList.length;
            const radius = Math.min(canvas.width, canvas.height) * 0.35;
            
            nodes = fileList.map((f, i) => {
                const angle = (i / (total || 1)) * 2 * Math.PI;
                const node = {
                    id: f.path,
                    label: f.path.split('/').pop(),
                    fullPath: f.path,
                    language: f.language || 'Unknown',
                    package: f.package || 'root',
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
                const isDim = (focusNode && !isOut && !isIn) || (selectedLang && e.source.language !== selectedLang && e.target.language !== selectedLang);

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
                    ctx.strokeStyle = isDim ? 'rgba(148, 163, 184, 0.06)' : 'rgba(148, 163, 184, 0.24)';
                    ctx.lineWidth = 1;
                }
                ctx.stroke();

                // Arrow head
                const angle = Math.atan2(e.target.y - e.source.y, e.target.x - e.source.x);
                const targetR = e.target.r + 4;
                const arrowX = e.target.x - targetR * Math.cos(angle);
                const arrowY = e.target.y - targetR * Math.sin(angle);

                ctx.beginPath();
                ctx.fillStyle = isOut ? '#06b6d4' : (isIn ? '#a855f7' : (isDim ? 'rgba(148, 163, 184, 0.1)' : 'rgba(148, 163, 184, 0.42)'));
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
                const nodeColor = getNodeColor(n);

                ctx.save();
                ctx.globalAlpha = isDim ? 0.18 : 1.0;

                // Node Glow Ring (uses the node's own language color when focused)
                if (isFocused || isMatchSearch) {
                    ctx.beginPath();
                    ctx.arc(n.x, n.y, n.r + 8, 0, 2 * Math.PI);
                    ctx.fillStyle = isFocused ? hexToRgba(nodeColor, 0.35) : 'rgba(245, 158, 11, 0.35)';
                    ctx.fill();
                }

                // Subtle language halo ring for quick visual distinction
                ctx.beginPath();
                ctx.arc(n.x, n.y, n.r + 3, 0, 2 * Math.PI);
                ctx.strokeStyle = hexToRgba(nodeColor, 0.45);
                ctx.lineWidth = 1.5;
                ctx.stroke();

                // Node Body
                ctx.beginPath();
                ctx.arc(n.x, n.y, n.r, 0, 2 * Math.PI);
                ctx.fillStyle = nodeColor;
                ctx.fill();
                ctx.lineWidth = isFocused ? 3 : 1.5;
                ctx.strokeStyle = isFocused ? '#ffffff' : '#0f172a';
                ctx.stroke();

                // Node Label
                ctx.font = isFocused ? 'bold 12px sans-serif' : '11px sans-serif';
                ctx.fillStyle = isDim ? 'rgba(248, 250, 252, 0.3)' : '#f8fafc';
                ctx.textAlign = 'center';
                ctx.fillText(n.label, n.x, n.y + n.r + 15);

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
            didDrag = false;
            downPos = { x: mouseX, y: mouseY };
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

            if ((isDraggingNode || isPanning) && Math.hypot(mouseX - downPos.x, mouseY - downPos.y) > 4) {
                didDrag = true;
            }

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
                    const color = getNodeColor(n);
                    tooltip.style.display = 'block';
                    tooltip.style.borderColor = color;
                    tooltip.style.left = (mouseX + 15) + 'px';
                    tooltip.style.top = (mouseY + 15) + 'px';
                    tooltip.innerHTML = 
                        '<strong style="color:' + color + '">' + escapeHtml(n.fullPath) + '</strong><br/>' +
                        '<span style="display:inline-flex;align-items:center;gap:5px;">' +
                            '<span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:' + color + ';"></span>' +
                            escapeHtml(n.language) + ' | Package: ' + escapeHtml(n.package) +
                        '</span><br/>' +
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
            if (didDrag) return;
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
            applyLanguageTheme(val || defaultThemeLang);
            renderGraphLegend(computeLanguageStats());
        }

        function triggerDownload(filename, content, mimeType) {
            const blob = new Blob([content], { type: mimeType });
            const url = URL.createObjectURL(blob);
            const a = document.createElement('a');
            a.href = url;
            a.download = filename;
            document.body.appendChild(a);
            a.click();
            document.body.removeChild(a);
            setTimeout(() => URL.revokeObjectURL(url), 1000);
        }

        function downloadJSONReport() {
            if (!globalData) return;
            triggerDownload('analysis.json', JSON.stringify(globalData, null, 2), 'application/json');
        }

        function downloadHTMLReport() {
            if (!globalData) return;
            const docClone = document.documentElement.cloneNode(true);
            const scripts = docClone.querySelectorAll('script');
            if (scripts.length > 0) {
                const lastScript = scripts[scripts.length - 1];
                const safeJson = JSON.stringify(globalData, null, 2).replace(/<\//g, '<\\/');
                lastScript.textContent = lastScript.textContent.replace(/const analysisData = [\s\S]*?initApp\(analysisData\);/, () => 'const analysisData = ' + safeJson + ';\ninitApp(analysisData);');
            }
            const html = '<!DOCTYPE html>\n' + docClone.outerHTML;
            triggerDownload('codescope-report.html', html, 'text/html;charset=utf-8');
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