package nirsoft

import (
	_ "embed"
	"encoding/json"

	"arca/internal/model"
)

//go:embed catalog.json
var embeddedCatalogJSON []byte

// LoadEmbeddedCatalog decodes the built-in pure-metadata NirSoft catalog.
func LoadEmbeddedCatalog() ([]model.NirSoftTool, error) {
	var tools []model.NirSoftTool
	if err := json.Unmarshal(embeddedCatalogJSON, &tools); err != nil {
		return nil, err
	}
	return tools, nil
}

