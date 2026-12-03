package seed

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kiwayu/nudicodex/internal/worms"
)

// LineagesFile is the classification cache, relative to the repository root.
const LineagesFile = "data/worms/classification.json"

// Load builds the seed plan from the data files under root, the repository
// root. A missing classification cache is not an error: the plan then has no
// ranks above species, and nudictl lineages can fill the cache from it.
func Load(root string) ([]Region, Plan, worms.Lineages, error) {
	var curated []Curated
	if err := readJSON(filepath.Join(root, "data/legacy/species.json"), &curated); err != nil {
		return nil, Plan{}, worms.Lineages{}, err
	}
	var regions []Region
	if err := readJSON(filepath.Join(root, "data/legacy/regions.json"), &regions); err != nil {
		return nil, Plan{}, worms.Lineages{}, err
	}
	cache, err := worms.LoadCache(filepath.Join(root, "data/worms/matches.json"))
	if err != nil {
		return nil, Plan{}, worms.Lineages{}, err
	}
	lineages, err := worms.LoadLineages(filepath.Join(root, LineagesFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, Plan{}, worms.Lineages{}, err
	}
	return regions, Build(curated, cache, lineages), lineages, nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
