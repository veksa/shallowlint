package frontend

import (
	"reflect"
	"testing"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
)

func TestGeneratedFilesAreLeftOutOfAFrontendsOutput(t *testing.T) {
	output := &Output{
		Modules: []model.Module{
			{ID: "App", Files: []string{"App/Store.swift", "App/Wire.pb.swift"}},
			{ID: "Proto", Files: []string{"Proto/__proto-generator/Frame.swift", "Proto/__proto-generator/FrameTests.swift"}},
		},
		Items: []model.Item{
			{Key: "App/Store.swift:10", File: "App/Store.swift"},
			{Key: "App/Wire.pb.swift:10", File: "App/Wire.pb.swift"},
			{Key: "Proto/__proto-generator/Frame.swift:5", File: "Proto/__proto-generator/Frame.swift"},
		},
		References: []model.Reference{
			{Target: "App/Wire.pb.swift:10", File: "App/Store.swift", Module: "App"},
			{Target: "App/Store.swift:10", File: "App/Wire.pb.swift", Module: "App"},
			{Target: "App/Store.swift:10", File: "App/Store.swift", Module: "App"},
			{Target: "App/Store.swift:10", File: "App/Wire.pb.swift", Module: "App", Line: 7},
			{Target: "Proto/__proto-generator/Frame.swift:5", File: "App/Wire.pb.swift", Module: "App"},
			{Target: "App/Store.swift:10", File: "Proto/__proto-generator/Frame.swift", Module: "Proto"},
			{Target: "App/Store.swift:30", File: "Proto/__proto-generator/FrameTests.swift", Module: "Proto"},
		},
		Imports: []model.ImportEdge{
			{From: "App", To: "Proto", File: "App/Store.swift"},
			{From: "App", To: "package:Foundation", File: "App/Store.swift"},
		},
	}
	reason := func(file string) string {
		switch file {
		case "App/Wire.pb.swift", "Proto/__proto-generator/Frame.swift", "Proto/__proto-generator/FrameTests.swift":
			return "generated path"
		}
		return ""
	}
	dropGenerated(output, reason, []string{"Proto/__proto-generator/FrameTests.swift"})
	if len(output.Modules) != 1 || !reflect.DeepEqual(output.Modules[0].Files, []string{"App/Store.swift"}) {
		t.Errorf("modules %+v", output.Modules)
	}
	if len(output.Items) != 1 || output.Items[0].File != "App/Store.swift" {
		t.Errorf("items %+v", output.Items)
	}
	if len(output.References) != 1 || output.References[0].File != "App/Store.swift" || output.References[0].Target != "App/Store.swift:10" {
		t.Errorf("references %+v", output.References)
	}
	if len(output.Imports) != 1 || output.Imports[0].To != "package:Foundation" {
		t.Errorf("imports %+v", output.Imports)
	}
	want := model.Ordered{{Key: "App/Wire.pb.swift", Value: "generated path"}, {Key: "Proto/__proto-generator/Frame.swift", Value: "generated path"},
		{Key: "Proto/__proto-generator/FrameTests.swift", Value: "generated path"}}
	if !reflect.DeepEqual(output.Generated, want) {
		t.Errorf("generated %+v", output.Generated)
	}
	// Once for a module that keeps a file, once for the code of no module.
	uses := []model.LeftOutUse{{Module: "App", Target: "App/Store.swift:10"}, {Target: "App/Store.swift:10"}}
	if !reflect.DeepEqual(output.LeftOutUses, uses) {
		t.Errorf("uses %+v", output.LeftOutUses)
	}
}

func TestTheDefaultGeneratedListCoversEveryLanguage(t *testing.T) {
	for file, want := range map[string]bool{
		"src/api.generated.ts": true, "Sources/App/Strings.generated.swift": true, "src/__generated__/schema.ts": true,
		"proto/__proto-generator/frame.ts": true, "App/Wire.pb.swift": true, "api/wire.pb.go": true,
		"py/api_pb2.py": true, "py/api_pb2_grpc.py": true, "src/generated/Model.kt": true,
		"src/generator.ts": false, "src/Generated.swift": false, "app/pb.go": false, "src/store.ts": false,
	} {
		if got := discover.GeneratedByPath(file) != ""; got != want {
			t.Errorf("%s generated: %v, want %v", file, got, want)
		}
	}
}

func TestAModuleWithNoFilesOfItsOwnStays(t *testing.T) {
	output := &Output{Modules: []model.Module{{ID: "app"}, {ID: "app/core", Files: []string{"app/core/A.kt"}}}}
	dropGenerated(output, func(string) string { return "" }, nil)
	if len(output.Modules) != 2 {
		t.Errorf("modules %+v", output.Modules)
	}
}
