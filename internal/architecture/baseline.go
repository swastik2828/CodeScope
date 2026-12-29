package architecture

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// BuildBaseline extracts a compact, deterministic Baseline snapshot from a Report.
func BuildBaseline(r *Report) *Baseline {
	b := &Baseline{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   r.GeneratedAt,
		Project:       r.Project,
		HealthScore:   r.ArchitectureHealth.Score,
		Rating:        r.ArchitectureHealth.Rating,
		Cycles:        make(map[string][]string, len(r.Cycles)),
		Violations:    make(map[string]string, len(r.Violations)),
		Coupling:      make(map[string]CouplingSnapshot, len(r.Coupling)),
	}

	for _, c := range r.Cycles {
		b.CycleIDs = append(b.CycleIDs, c.ID)
		b.Cycles[c.ID] = append([]string(nil), c.AffectedNodes...)
	}
	sort.Strings(b.CycleIDs)

	for _, v := range r.Violations {
		b.ViolationIDs = append(b.ViolationIDs, v.ID)
		b.Violations[v.ID] = v.RuleName + ": " + v.ActualRelation
	}
	sort.Strings(b.ViolationIDs)

	for _, cm := range r.Coupling {
		b.Coupling[cm.Module] = CouplingSnapshot{
			Ca:          cm.AfferentCoupling,
			Ce:          cm.EfferentCoupling,
			Instability: cm.Instability,
		}
	}
	return b
}

// SaveBaseline writes a baseline snapshot deterministically as indented JSON.
func SaveBaseline(path string, b *Baseline) error {
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0640)
}

// LoadBaseline loads a Baseline JSON file. It also accepts a full architecture Report JSON
// or a CodeScope AnalysisReport JSON containing an embedded "architecture" object.
func LoadBaseline(path string) (*Baseline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Detect full AnalysisReport wrapper first.
	var wrapper struct {
		Architecture *Report `json:"architecture"`
	}
	if err := json.Unmarshal(data, &wrapper); err == nil && wrapper.Architecture != nil && wrapper.Architecture.SchemaVersion != "" {
		return BuildBaseline(wrapper.Architecture), nil
	}

	// Detect full architecture.Report.
	var full Report
	if err := json.Unmarshal(data, &full); err == nil && (len(full.Coupling) > 0 || full.GraphSummary.TotalFileNodes > 0) {
		return BuildBaseline(&full), nil
	}

	// Standard Baseline snapshot.
	var b Baseline
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("parse baseline %s: %w", path, err)
	}
	if b.SchemaVersion == "" {
		return nil, fmt.Errorf("file %s does not appear to be a valid CodeScope architecture baseline or report", path)
	}
	return &b, nil
}

// Compare computes deterministic regressions and improvements between baseline and current.
func Compare(baseline, current *Baseline) *ComparisonResult {
	res := &ComparisonResult{
		BaselineProject: baseline.Project,
		CurrentProject:  current.Project,
		BaselineHealth:  baseline.HealthScore,
		CurrentHealth:   current.HealthScore,
		HealthDelta:     current.HealthScore - baseline.HealthScore,
	}

	baseCycles := toSet(baseline.CycleIDs)
	currCycles := toSet(current.CycleIDs)
	for id := range currCycles {
		if !baseCycles[id] {
			res.NewCycles = append(res.NewCycles, id)
		}
	}
	for id := range baseCycles {
		if !currCycles[id] {
			res.ResolvedCycles = append(res.ResolvedCycles, id)
		}
	}
	sort.Strings(res.NewCycles)
	sort.Strings(res.ResolvedCycles)

	baseViols := toSet(baseline.ViolationIDs)
	currViols := toSet(current.ViolationIDs)
	for id := range currViols {
		if !baseViols[id] {
			res.NewViolations = append(res.NewViolations, id)
		}
	}
	for id := range baseViols {
		if !currViols[id] {
			res.ResolvedViolations = append(res.ResolvedViolations, id)
		}
	}
	sort.Strings(res.NewViolations)
	sort.Strings(res.ResolvedViolations)

	allMods := make(map[string]bool)
	for m := range baseline.Coupling {
		allMods[m] = true
	}
	for m := range current.Coupling {
		allMods[m] = true
	}
	mods := make([]string, 0, len(allMods))
	for m := range allMods {
		mods = append(mods, m)
	}
	sort.Strings(mods)

	for _, m := range mods {
		b := baseline.Coupling[m]
		c := current.Coupling[m]
		delta := (c.Ca + c.Ce) - (b.Ca + b.Ce)
		if b.Ca != c.Ca || b.Ce != c.Ce {
			res.CouplingChanges = append(res.CouplingChanges, CouplingDelta{
				Module:   m,
				CaBefore: b.Ca,
				CaAfter:  c.Ca,
				CeBefore: b.Ce,
				CeAfter:  c.Ce,
				Delta:    delta,
			})
		}
	}

	sort.Slice(res.CouplingChanges, func(i, j int) bool {
		if abs(res.CouplingChanges[i].Delta) != abs(res.CouplingChanges[j].Delta) {
			return abs(res.CouplingChanges[i].Delta) > abs(res.CouplingChanges[j].Delta)
		}
		return res.CouplingChanges[i].Module < res.CouplingChanges[j].Module
	})

	res.Regressed = len(res.NewCycles) > 0 || len(res.NewViolations) > 0 || res.HealthDelta < 0

	var parts []string
	parts = append(parts, fmt.Sprintf("Health: %d -> %d (%+d)", res.BaselineHealth, res.CurrentHealth, res.HealthDelta))
	parts = append(parts, fmt.Sprintf("Cycles: +%d / -%d", len(res.NewCycles), len(res.ResolvedCycles)))
	parts = append(parts, fmt.Sprintf("Violations: +%d / -%d", len(res.NewViolations), len(res.ResolvedViolations)))
	parts = append(parts, fmt.Sprintf("Coupling changes: %d module(s)", len(res.CouplingChanges)))
	res.Summary = strings.Join(parts, " | ")
	return res
}

func toSet(items []string) map[string]bool {
	s := make(map[string]bool, len(items))
	for _, it := range items {
		s[it] = true
	}
	return s
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
