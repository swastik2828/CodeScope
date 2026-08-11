package report

import (
	"html/template"
	"os"
	"path/filepath"

	"github.com/swastik2828/CodeScope/internal/model"
)

const htmlTemplate = `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>CodeScope Report - {{.RepositoryName}}</title>
    <style>
        :root {
            --bg-color: #0f172a;
            --text-main: #f8fafc;
            --text-muted: #94a3b8;
            --neon-blue: #00f2fe;
            --neon-purple: #7b2cbf;
            --glass-bg: rgba(255, 255, 255, 0.05);
            --glass-border: rgba(255, 255, 255, 0.1);
        }
        body {
            background-color: var(--bg-color);
            color: var(--text-main);
            font-family: 'Segoe UI', system-ui, sans-serif;
            margin: 0;
            padding: 40px;
        }
        .header {
            text-align: center;
            margin-bottom: 50px;
        }
        .gradient-text {
            background: linear-gradient(90deg, var(--neon-blue) 0%, #4facfe 50%, var(--neon-purple) 100%);
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
            font-size: 3em;
            margin: 0;
        }
        .container {
            max-width: 1200px;
            margin: 0 auto;
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
            gap: 20px;
        }
        .glass-panel {
            background: var(--glass-bg);
            backdrop-filter: blur(12px);
            -webkit-backdrop-filter: blur(12px);
            border: 1px solid var(--glass-border);
            border-radius: 16px;
            padding: 30px;
            box-shadow: 0 8px 32px 0 rgba(0, 0, 0, 0.37);
            transition: transform 0.2s, box-shadow 0.2s;
        }
        .glass-panel:hover {
            transform: translateY(-5px);
            box-shadow: 0 0 20px rgba(123, 44, 191, 0.4);
        }
        h2 {
            margin-top: 0;
            border-bottom: 1px solid var(--glass-border);
            padding-bottom: 10px;
            color: var(--neon-blue);
        }
        .metric {
            font-size: 2.5em;
            font-weight: bold;
            margin: 10px 0;
        }
        .health-bar-container {
            background: rgba(0,0,0,0.5);
            border-radius: 8px;
            height: 20px;
            width: 100%;
            margin-top: 15px;
            overflow: hidden;
        }
        .health-bar {
            height: 100%;
            background: linear-gradient(90deg, var(--neon-blue), var(--neon-purple));
            width: {{.Metrics.HealthScore}}%;
        }
        .warning {
            color: #ef4444;
            font-weight: bold;
        }
    </style>
</head>
<body>
    <div class="header">
        <h1 class="gradient-text">CodeScope Report</h1>
        <p style="color: var(--text-muted)">Repository: {{.RepositoryName}}</p>
    </div>

    <div class="container">
        <div class="glass-panel">
            <h2>Overview</h2>
            <div>Total Files: <span class="metric" style="font-size: 1.5em">{{.Metrics.TotalFiles}}</span></div>
            <div>Lines of Code: <span class="metric" style="font-size: 1.5em">{{.Metrics.TotalLines}}</span></div>
            <div>Total Functions: <span class="metric" style="font-size: 1.5em">{{.Metrics.TotalFunctions}}</span></div>
        </div>

        <div class="glass-panel">
            <h2>Health Score</h2>
            <div class="metric">{{.Metrics.HealthScore}}/100</div>
            <div class="health-bar-container">
                <div class="health-bar"></div>
            </div>
            <p style="font-size: 0.8em; color: var(--text-muted); margin-top: 15px;">
                Health score is an indicative metric based on CodeScope’s analysis rules.[cite: 1]
            </p>
        </div>

        <div class="glass-panel">
            <h2>Issues & Cycles</h2>
            {{if .Cycles}}
                <ul>
                {{range .Cycles}}
                    <li class="warning">Cycle: {{.}}</li>
                {{end}}
                </ul>
            {{else}}
                <p style="color: #10b981;">✓ No circular dependencies detected.</p>
            {{end}}
        </div>
    </div>
</body>
</html>
`

func GenerateHTML(result *model.AnalysisResult, outputDir string) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}

	outputPath := filepath.Join(outputDir, "index.html")
	file, err := os.Create(outputPath)
	if err != nil {
		return nil
	}

	defer file.Close()

	tmpl, err := template.New("report").Parse(htmlTemplate)
	if err != nil {
		return err
	}

	return tmpl.Execute(file, result)
}