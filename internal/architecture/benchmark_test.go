package architecture

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/swastik2828/CodeScope/internal/config"
	"github.com/swastik2828/CodeScope/internal/ir"
)

func buildSyntheticRepo(modules, edgesPerMod int) []*ir.File {
	files := make([]*ir.File, 0, modules)
	for i := 0; i < modules; i++ {
		var imports []ir.Import
		for k := 1; k <= edgesPerMod; k++ {
			tgt := (i + k) % modules
			imports = append(imports, ir.Import{
				Source: fmt.Sprintf("../mod_%04d/index.ts", tgt),
			})
		}
		files = append(files, &ir.File{
			Path:       fmt.Sprintf("mod_%04d/index.ts", i),
			Language:   "typescript",
			Lines:      ir.LineMetrics{Total: 100, Code: 80},
			Complexity: 5 + (i % 15),
			Imports:    imports,
		})
	}
	return files
}

func BenchmarkArchitectureEngine100(b *testing.B)  { benchmarkEngine(b, 100, 3) }
func BenchmarkArchitectureEngine500(b *testing.B)  { benchmarkEngine(b, 500, 3) }
func BenchmarkArchitectureEngine1000(b *testing.B) { benchmarkEngine(b, 1000, 3) }

func benchmarkEngine(b *testing.B, modules, edgesPerMod int) {
	files := buildSyntheticRepo(modules, edgesPerMod)
	cfg := config.DefaultConfig().Architecture
	eng := NewEngine()
	in := AnalyzeInput{
		Project: "bench", Files: files,
		DiscoveredFiles: len(files), SupportedFiles: len(files),
		Config: cfg,
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := eng.Analyze(context.Background(), in); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReportSerialization500(b *testing.B) {
	files := buildSyntheticRepo(500, 3)
	rep, err := NewEngine().Analyze(context.Background(), AnalyzeInput{
		Project: "bench", Files: files,
		DiscoveredFiles: len(files), SupportedFiles: len(files),
		Config: config.DefaultConfig().Architecture,
	})
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := json.Marshal(rep); err != nil {
			b.Fatal(err)
		}
	}
}
