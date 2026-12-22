package standalone

import (
	"reflect"
	"testing"

	"vbx-core/bytecode"
)

func TestAnalyzeUsesDirectivesAndCalls(t *testing.T) {
	c := &bytecode.Chunk{
		Names: []string{
			"json.Parse",       // 0
			"db.Open",          // 1
			"file.ReadAllText", // 2
			"math.Abs",         // 3
			"net.Html",         // 4: als Modul "Encode" registriert, Präfix ist maßgeblich
			"MeineFunc",        // 5
		},
		Code: []bytecode.Instr{
			{Op: bytecode.OpCall, A: 0, B: 1},
			{Op: bytecode.OpCall, A: 1, B: 3},
			{Op: bytecode.OpCall, A: 2, B: 1},
			{Op: bytecode.OpCall, A: 3, B: 1},
			{Op: bytecode.OpCall, A: 5, B: 0},
		},
		Funcs: []bytecode.Func{
			{Name: "Innen", Code: []bytecode.Instr{{Op: bytecode.OpCall, A: 4, B: 1}}},
		},
		Modules: []string{"db,string"},
	}

	got := Analyze(c)
	wantRequired := []string{"db", "json", "net", "string"}
	if !reflect.DeepEqual(got.Required, wantRequired) {
		t.Fatalf("Required = %v, erwartet %v", got.Required, wantRequired)
	}
	wantStandard := []string{"file", "math"}
	if !reflect.DeepEqual(got.Standard, wantStandard) {
		t.Fatalf("Standard = %v, erwartet %v", got.Standard, wantStandard)
	}
	if len(got.Unknown) != 0 {
		t.Fatalf("Unknown = %v, erwartet leer", got.Unknown)
	}
}

func TestAnalyzeDetectsUnknownModules(t *testing.T) {
	c := &bytecode.Chunk{Modules: []string{"zip,json"}}
	got := Analyze(c)
	if !reflect.DeepEqual(got.Unknown, []string{"zip"}) {
		t.Fatalf("Unknown = %v, erwartet [zip]", got.Unknown)
	}
	if !reflect.DeepEqual(got.Required, []string{"json"}) {
		t.Fatalf("Required = %v, erwartet [json]", got.Required)
	}
}

func TestAnalyzeIgnoresStandardAndGlobals(t *testing.T) {
	c := &bytecode.Chunk{
		Names:   []string{"Str", "Print", "array.Add"},
		Code:    []bytecode.Instr{{Op: bytecode.OpCall, A: 0}, {Op: bytecode.OpCall, A: 1}, {Op: bytecode.OpCall, A: 2}},
		Modules: []string{"global"},
	}
	got := Analyze(c)
	if len(got.Required) != 0 {
		t.Fatalf("Required = %v, erwartet leer", got.Required)
	}
	if !reflect.DeepEqual(got.Standard, []string{"array"}) {
		t.Fatalf("Standard = %v, erwartet [array]", got.Standard)
	}
}

func TestAnalyzeIgnoresOutOfRangeNameIndex(t *testing.T) {
	c := &bytecode.Chunk{
		Names: []string{"json.Parse"},
		Code:  []bytecode.Instr{{Op: bytecode.OpCall, A: 42}},
	}
	got := Analyze(c)
	if len(got.Required) != 0 {
		t.Fatalf("Required = %v, erwartet leer", got.Required)
	}
}
