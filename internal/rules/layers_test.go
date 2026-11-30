package rules

import (
	"errors"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
)

// A Go package with files in two layers cannot sit in either: the order is refused, saying which module and files.
func TestALayerOrderThatSplitsAModuleIsAConfigError(t *testing.T) {
	cfg := config.Default()
	cfg.Rules.Layers.Order = []config.Layer{{Name: "api", Paths: []string{"app/handler.go"}}, {Name: "domain", Paths: []string{"app/**"}}}
	m := &model.Model{Modules: []model.Module{{ID: "app", Files: []string{"app/handler.go", "app/order.go", "app/README.txt"}}}}
	err := CheckLayers(m, cfg)
	var configError *config.ConfigError
	if !errors.As(err, &configError) {
		t.Fatalf("got %v, want a config error", err)
	}
	for _, part := range []string{"module app", `"api" (app/handler.go)`, `"domain" (app/order.go)`} {
		if !strings.Contains(configError.Message, part) {
			t.Errorf("%q does not say %s", configError.Message, part)
		}
	}
	cfg.Rules.Layers.Order[0].Paths = []string{"cmd/**"}
	if err := CheckLayers(m, cfg); err != nil {
		t.Errorf("one module in one layer: %v", err)
	}
}
