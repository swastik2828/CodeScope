package report

import (
	"encoding/json"
	"fmt"

	"github.com/swastik2828/CodeScope/internal/model"
)

// MigrateLegacyJSON detects Phase 1 JSON (schema v1.0) and upgrades it 
// to the Phase 2 schema contract where possible to prevent crashes.
func MigrateLegacyJSON(legacyData []byte) (*model.AnalysisReport, error) {
	// Unmarshal into a generic map to check version without failing
	var raw map[string]interface{}
	if err := json.Unmarshal(legacyData, &raw); err != nil {
		return nil, err
	}

	version, ok := raw["schemaVersion"].(string)
	if !ok || version == "1.0" {
		fmt.Println("CodeScope Viewer: This report was generated using an older schema. Migrating to v2.0...")
		
		// Map old v1.0 fields to v2.0 fields
		migrated := &model.AnalysisReport{
			SchemaVersion: model.CurrentSchemaVersion,
			// Map legacy data to new structures...
		}
		return migrated, nil
	}

	// If it's already v2.0 or higher, unmarshal normally
	var report model.AnalysisReport
	if err := json.Unmarshal(legacyData, &report); err != nil {
		return nil, err
	}

	return &report, nil
}