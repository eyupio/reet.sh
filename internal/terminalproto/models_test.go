package terminalproto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func validModels(n int) []ModelEntry {
	out := make([]ModelEntry, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, ModelEntry{ID: fmt.Sprintf("provider/model-%03d", i), Provider: "provider"})
	}
	return out
}

func TestModelsFeatureToken(t *testing.T) {
	for _, value := range []string{"", "models-v10", "models-v1x", "prefix-models-v1", "Models-v1"} {
		if SupportsModels(value) {
			t.Fatal("unadvertised extension enabled", value)
		}
	}
	if !SupportsModels("browse-v1, models-v1") || !SupportsModels(" models-v1 ") || ModelsFeature != "models-v1" {
		t.Fatal("feature not recognized")
	}
}

func TestModelsRequestRoundTrip(t *testing.T) {
	m := testMessage(Models{Tool: "opencode", Refresh: true})
	encoded, err := Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.Body.(*Models)
	if !ok || got.Tool != "opencode" || !got.Refresh {
		t.Fatalf("body %#v", decoded.Body)
	}
	again, err := Encode(decoded)
	if err != nil || !bytes.Equal(encoded, again) {
		t.Fatal("round trip changed", err)
	}
	for _, tool := range []string{"", "pi", "cursor", "unknown"} {
		if (Models{Tool: tool}).valid() {
			t.Fatal("invalid tool accepted", tool)
		}
	}
}

func TestModelsResultRoundTripAndLimits(t *testing.T) {
	r := ModelsResult{Tool: "opencode", Models: []ModelEntry{{ID: "anthropic/claude-sonnet-4-5", Provider: "anthropic"}, {ID: "orphan", Provider: ""}}, Version: "1.19.5"}
	m := testMessage(r)
	encoded, err := Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.Body.(*ModelsResult)
	if !ok || got.Tool != "opencode" || len(got.Models) != 2 || got.Version != "1.19.5" {
		t.Fatalf("body %#v", decoded.Body)
	}
	cases := map[string]ModelsResult{
		"unknown reason":         {Tool: "opencode", Reason: "nonsense"},
		"reason with models":     {Tool: "opencode", Reason: ModelsUnsupported, Models: []ModelEntry{{ID: "a/b", Provider: "a"}}},
		"reason with version":    {Tool: "opencode", Reason: ModelsTimedOut, Version: "1"},
		"duplicate id":           {Tool: "opencode", Models: []ModelEntry{{ID: "a/b", Provider: "a"}, {ID: "a/b", Provider: "a"}}},
		"invalid id":             {Tool: "opencode", Models: []ModelEntry{{ID: "-bad", Provider: ""}}},
		"provider mismatch":      {Tool: "opencode", Models: []ModelEntry{{ID: "a/b", Provider: "b"}}},
		"provider without slash": {Tool: "opencode", Models: []ModelEntry{{ID: "orphan", Provider: "orphan"}}},
		"version too long":       {Tool: "opencode", Version: strings.Repeat("v", 65)},
		"too many models":        {Tool: "opencode", Models: validModels(501)},
		"empty tool":             {Tool: "", Models: []ModelEntry{{ID: "a/b", Provider: "a"}}},
	}
	for name, result := range cases {
		t.Run(name, func(t *testing.T) {
			if err := (Message{Version: Version, RequestID: testID, Generation: 1, Body: result}).Validate(); err == nil {
				t.Fatal("invalid result accepted")
			}
			if name == "too many models" {
				return
			}
			if _, err := Encode(testMessage(result)); err == nil {
				t.Fatal("invalid result encoded")
			}
		})
	}
	accepted := []ModelsResult{
		{Tool: "opencode", Models: []ModelEntry{}},
		{Tool: "opencode", Models: []ModelEntry{{ID: "a/b", Provider: "a"}}, More: true},
		{Tool: "opencode", Reason: ModelsUnsupported},
		{Tool: "opencode", Reason: ModelsOff},
	}
	for _, result := range accepted {
		if _, err := Encode(testMessage(result)); err != nil {
			t.Fatalf("valid result refused: %+v %v", result, err)
		}
	}
}

func TestModelsResultRejectsAnOversizeAcceptedList(t *testing.T) {
	entries := make([]ModelEntry, 0, MaxModels)
	for i := 0; i < MaxModels; i++ {
		id := fmt.Sprintf("provider-%03d/%s", i, strings.Repeat("x", 80))
		entries = append(entries, ModelEntry{ID: id, Provider: fmt.Sprintf("provider-%03d", i)})
	}
	result := ModelsResult{Tool: "opencode", Models: entries}
	if (Message{Version: Version, RequestID: testID, Generation: 1, Body: result}).Validate() == nil {
		t.Fatal("an encoded result over MaxModelsReplyBytes was accepted")
	}
}

func TestModelsCapabilities(t *testing.T) {
	base := Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "u", TerminalEnabled: true, HealthEnabled: true, Readiness: Ready, TerminalControl: true}
	base.Models = true
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	base.ModelsOff = true
	if err := base.Validate(); err == nil {
		t.Fatal("models and modelsOff together accepted")
	}
	base.Models, base.ModelsOff = false, true
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	base.TerminalControl, base.ModelsOff = false, true
	if err := base.Validate(); err == nil {
		t.Fatal("modelsOff without terminal control accepted")
	}
	legacy, _ := json.Marshal(Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "u", TerminalEnabled: true, HealthEnabled: true, Readiness: Ready})
	if bytes.Contains(legacy, []byte(`"models"`)) || bytes.Contains(legacy, []byte(`"modelsOff"`)) || bytes.Contains(legacy, []byte(`"modelsRefresh"`)) {
		t.Fatal("models fields in legacy JSON", string(legacy))
	}
	refresh := Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "u", TerminalEnabled: true, HealthEnabled: true, Readiness: Ready, TerminalControl: true, Models: true, ModelsRefresh: true}
	if err := refresh.Validate(); err != nil {
		t.Fatal(err)
	}
	refresh.Models = false
	if err := refresh.Validate(); err == nil {
		t.Fatal("modelsRefresh without models accepted")
	}
}

func TestModelsDetailCapability(t *testing.T) {
	base := Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "u", TerminalEnabled: true, HealthEnabled: true, Readiness: Ready, TerminalControl: true, Models: true}
	if legacy, _ := json.Marshal(base); bytes.Contains(legacy, []byte(`"modelsDetail"`)) {
		t.Fatal("modelsDetail sent unasked", string(legacy))
	}
	detail := base
	detail.ModelsDetail = true
	if err := detail.Validate(); err != nil {
		t.Fatal(err)
	}
	if detail.ValidateFor(ModelsFeature+","+ModelsRefreshFeature) == nil {
		t.Fatal("modelsDetail accepted where it was not negotiated")
	}
	for _, tool := range LaunchTools() {
		if base.ListsModels(tool) != (tool == "opencode") || !detail.ListsModels(tool) {
			t.Fatal("who can be asked for", tool)
		}
	}
	detail.Models = false
	if detail.Validate() == nil || detail.ListsModels("opencode") {
		t.Fatal("modelsDetail without models accepted")
	}
	if SupportsModelsDetail("models-v1,models-refresh-v1") || !SupportsModelsDetail("models-v1, models-detail-v1") {
		t.Fatal("models-detail-v1 token was not read")
	}
}

func TestModelsDetailValidationAndRoundTrip(t *testing.T) {
	one := func(e ModelEntry) ModelsResult {
		e.ID = "m"
		return ModelsResult{Tool: "cline", Models: []ModelEntry{e}}
	}
	many := func(n int) (out []string) {
		for i := range n {
			out = append(out, fmt.Sprintf("w%d", i))
		}
		return out
	}
	for name, e := range map[string]ModelEntry{
		"long name":        {Name: strings.Repeat("n", 129)},
		"control in name":  {Name: "a\x1bb"},
		"too many efforts": {Efforts: many(9)},
		"repeated effort":  {Efforts: []string{"low", "low"}},
		"bad effort":       {Efforts: []string{"-low"}},
		"empty effort":     {Efforts: []string{""}},
		"too many sources": {Sources: many(9)},
		"repeated source":  {Sources: []string{"cline", "cline"}},
		"bad source":       {Sources: []string{"a b"}},
	} {
		if _, err := Encode(testMessage(one(e))); err == nil {
			t.Error("accepted:", name)
		}
	}
	// "Does not say" and "takes none" are different answers and both survive the wire.
	for _, efforts := range [][]string{nil, {}, {"minimal", "ultra"}} {
		encoded, err := Encode(testMessage(one(ModelEntry{Name: "Model M", Efforts: efforts, Sources: []string{"cline-pass"}})))
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := Decode(encoded)
		if err != nil {
			t.Fatal(err)
		}
		if got := decoded.Body.(*ModelsResult).Models[0]; got.Name != "Model M" || !reflect.DeepEqual(got.Efforts, efforts) || len(got.Sources) != 1 {
			t.Fatalf("round trip: %+v", got)
		}
	}
}

func TestModelsTrimDropsDetailBeforeModels(t *testing.T) {
	list := func(n, id, name int, efforts ...string) ModelsResult {
		r := ModelsResult{Tool: "opencode"}
		for i := range n {
			r.Models = append(r.Models, ModelEntry{ID: fmt.Sprintf("%03d%s", i, strings.Repeat("x", id)), Name: strings.Repeat("n", name), Efforts: efforts})
		}
		return r
	}
	for name, tc := range map[string]struct {
		in                   ModelsResult
		names, efforts, more bool
	}{
		"fits":              {list(12, 10, 10, "low"), true, true, false},
		"names go":          {list(MaxModels, 20, 120, "low"), false, true, false},
		"then efforts":      {list(MaxModels, 50, 10, "low", "medium", "high", "xhigh"), false, false, false},
		"then the last few": {list(MaxModels, 90, 10, "low"), false, false, true},
	} {
		before, _ := json.Marshal(tc.in)
		got := tc.in.Trim()
		if err := testMessage(got).Validate(); err != nil {
			t.Error(name, "does not fit", err)
			continue
		}
		if (got.Models[0].Name != "") != tc.names || (got.Models[0].Efforts != nil) != tc.efforts || got.More != tc.more || (len(got.Models) < len(tc.in.Models)) != tc.more {
			t.Errorf("%s: %d of %d, more %v, first %+v", name, len(got.Models), len(tc.in.Models), got.More, got.Models[0])
		}
		if after, _ := json.Marshal(tc.in); !bytes.Equal(before, after) {
			t.Error(name, "changed the given list")
		}
	}
}

// What an older controller is sent has the fields, the size and the reasons of
// models-v1 and nothing else.
func TestStripModelsDetailIsWhatAnOlderPeerAccepts(t *testing.T) {
	in := ModelsResult{Tool: "opencode", Version: "1.2.3"}
	for i := range MaxModels {
		in.Models = append(in.Models, ModelEntry{ID: fmt.Sprintf("provider/model-%03d", i), Provider: "provider", Name: "A model", Efforts: []string{}, Sources: []string{"s"}})
	}
	before, _ := json.Marshal(in)
	got := StripModelsDetail(in)
	encoded, err := json.Marshal(got)
	if err != nil || len(encoded) > 12<<10 || !got.More || len(got.Models) == 0 || got.Version != in.Version {
		t.Fatal(len(encoded), got.More, len(got.Models), err)
	}
	for _, field := range []string{"name", "efforts", "sources"} {
		if bytes.Contains(encoded, []byte(`"`+field+`"`)) {
			t.Fatal("sent", field)
		}
	}
	if after, _ := json.Marshal(in); !bytes.Equal(before, after) {
		t.Fatal("the given list was changed")
	}
	if r := StripModelsDetail(ModelsResult{Tool: "codex", Reason: ModelsSignedOut}); r.Reason != ModelsExited {
		t.Fatal(r)
	}
	if r := StripModelsDetail(ModelsResult{Tool: "codex", Reason: ModelsTimedOut}); r.Reason != ModelsTimedOut {
		t.Fatal(r)
	}
}

func TestModelsRefreshFeatureToken(t *testing.T) {
	if SupportsModelsRefresh(ModelsFeature) || !SupportsModelsRefresh("models-v1, models-refresh-v1") {
		t.Fatal("models-refresh-v1 token was not read")
	}
}

func TestModelsStrictnessAndBinding(t *testing.T) {
	encoded, err := Encode(testMessage(Models{Tool: "opencode"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(bytes.Replace(encoded, []byte(`"tool"`), []byte(`"extra":1,"tool"`), 1)); err == nil {
		t.Fatal("unknown request field accepted")
	}
	bound := testMessage(Models{Tool: "opencode"})
	bound.SessionID = testID
	if bound.Validate() == nil {
		t.Fatal("models request with a session id accepted")
	}
	result, err := Encode(testMessage(ModelsResult{Tool: "opencode", Reason: ModelsUnsupported}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(bytes.Replace(result, []byte(`"reason":"unsupported"`), []byte(`"reason":"other"`), 1)); err == nil {
		t.Fatal("unknown reason decoded")
	}
}
