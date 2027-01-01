package terminalproto

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const marker = "reet-marker-7f3a9c21d4"

func projectVarsMessage(body Body) Message {
	return Message{Version: Version, RequestID: "vars-request-000001", Generation: 1, Body: body}
}

func TestProjectVarsValidation(t *testing.T) {
	const id = "project-000000001"
	routes := []string{"api.example.com"}
	for name, c := range map[string]struct {
		body ProjectVars
		want bool
	}{
		"set with routes":      {ProjectVars{Project: id, Name: "TOKEN", Value: marker, Routes: routes}, true},
		"set real":             {ProjectVars{Project: id, Name: "TOKEN", Value: "a=b \"c\" $d", Real: true}, true},
		"longest value":        {ProjectVars{Project: id, Name: "TOKEN", Value: strings.Repeat("<", 8192), Real: true}, true},
		"remove one":           {ProjectVars{Project: id, Name: "TOKEN", Remove: true}, true},
		"remove all":           {ProjectVars{Project: id, Remove: true}, true},
		"no value":             {ProjectVars{Project: id, Name: "TOKEN", Real: true}, false},
		"no name":              {ProjectVars{Project: id, Value: marker, Real: true}, false},
		"bad name":             {ProjectVars{Project: id, Name: "token", Value: marker, Real: true}, false},
		"long name":            {ProjectVars{Project: id, Name: strings.Repeat("A", 65), Value: marker, Real: true}, false},
		"long value":           {ProjectVars{Project: id, Name: "TOKEN", Value: strings.Repeat("a", 8193), Real: true}, false},
		"two lines":            {ProjectVars{Project: id, Name: "TOKEN", Value: marker + "\nx", Real: true}, false},
		"control character":    {ProjectVars{Project: id, Name: "TOKEN", Value: marker + "\x00", Real: true}, false},
		"not text":             {ProjectVars{Project: id, Name: "TOKEN", Value: "\xff", Real: true}, false},
		"routes and real":      {ProjectVars{Project: id, Name: "TOKEN", Value: marker, Routes: routes, Real: true}, false},
		"neither":              {ProjectVars{Project: id, Name: "TOKEN", Value: marker}, false},
		"five routes":          {ProjectVars{Project: id, Name: "TOKEN", Value: marker, Routes: []string{"a.io", "b.io", "c.io", "d.io", "e.io"}}, false},
		"empty route":          {ProjectVars{Project: id, Name: "TOKEN", Value: marker, Routes: []string{""}}, false},
		"route with a newline": {ProjectVars{Project: id, Name: "TOKEN", Value: marker, Routes: []string{"a.io\nb.io"}}, false},
		"remove with a value":  {ProjectVars{Project: id, Name: "TOKEN", Value: marker, Remove: true}, false},
		"remove with routes":   {ProjectVars{Project: id, Name: "TOKEN", Routes: routes, Remove: true}, false},
		"remove with real":     {ProjectVars{Project: id, Name: "TOKEN", Real: true, Remove: true}, false},
		"remove with bad name": {ProjectVars{Project: id, Name: "token", Remove: true}, false},
		"bad id":               {ProjectVars{Project: "../x", Name: "TOKEN", Value: marker, Real: true}, false},
		"remove with no id":    {ProjectVars{Remove: true}, false},
	} {
		data, err := Encode(projectVarsMessage(c.body))
		if (err == nil) != c.want {
			t.Errorf("%s: encode %v", name, err)
			continue
		}
		if err != nil {
			if strings.Contains(err.Error(), marker) {
				t.Errorf("%s: the error quotes the value", name)
			}
			continue
		}
		m, err := Decode(data)
		if err != nil || m.Body.(*ProjectVars).Value != c.body.Value {
			t.Errorf("%s: decode %v", name, err)
		}
	}
}

// A decoder's own error can quote what it was reading.
func TestProjectVarsDecodeErrorsQuoteNoValue(t *testing.T) {
	data, err := Encode(projectVarsMessage(ProjectVars{Project: "project-000000001", Name: "TOKEN", Value: marker, Real: true}))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		bytes.Replace(data, []byte(`"`+marker+`"`), []byte(marker), 1),
		bytes.Replace(data, []byte(`"real":true`), []byte(`"real":"`+marker+`"`), 1),
		bytes.Replace(data, []byte(`"real":true`), []byte(`"`+marker+`":true`), 1),
		bytes.Replace(data, []byte(`"real":true`), []byte(`"real":false`), 1),
	} {
		if _, err := Decode(bad); err == nil || strings.Contains(err.Error(), marker) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestProjectVarsPrintNoValue(t *testing.T) {
	v := ProjectVars{Project: "project-000000001", Name: "TOKEN", Value: marker, Real: true}
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("x", "value", v, "pointer", &v)
	slog.New(slog.NewTextHandler(&logged, nil)).Info("x", "value", v, "pointer", &v)
	for _, printed := range []any{v, &v, projectVarsMessage(v), projectVarsMessage(&v), []ProjectVars{v}} {
		fmt.Fprintf(&logged, "%v %+v %#v %s %q", printed, printed, printed, printed, printed)
	}
	if strings.Contains(logged.String(), marker) {
		t.Fatal(logged.String())
	}
}

func TestProjectVarsResultAndCapability(t *testing.T) {
	for result, want := range map[ProjectVarsResult]bool{
		{}:                     true,
		{Reason: VMMakeDenied}: true,
		{Reason: VMMakeFailed, Detail: "TOKEN could not be saved."}: true,
		{Detail: "x"}: false,
	} {
		if result.valid() != want {
			t.Errorf("%+v: valid %v", result, !want)
		}
	}
	caps := Capabilities{ProjectVars: true, ProtocolVersion: 1, OSUser: "me", OS: "linux", Readiness: DisabledLocally}
	if caps.ValidateFor("") == nil {
		t.Fatal("accepted without the feature")
	}
	if err := caps.ValidateFor(ProjectVarsFeature); err != nil {
		t.Fatal(err)
	}
	caps.ProjectVarsStart = true
	if caps.ValidateFor(ProjectVarsFeature) == nil {
		t.Fatal("starts accepted without their feature")
	}
	if err := caps.ValidateFor(ProjectVarsFeature + "," + ProjectVarsStartFeature); err != nil {
		t.Fatal(err)
	}
	caps.ProjectVarsVM = true
	if caps.ValidateFor(ProjectVarsFeature+","+ProjectVarsStartFeature) == nil {
		t.Fatal("VMs accepted without their feature")
	}
	if err := caps.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Only a VM that runs was booted.
func TestAMachineSaysItBootedOnlyAVMThatRuns(t *testing.T) {
	for result, want := range map[VMMakeResult]bool{
		{Booted: true}:                                    true,
		{Booted: true, Reason: VMMakeTimedOut}:            false,
		{Booted: true, Reason: VMMakeFailed, Detail: "x"}: false,
	} {
		if result.valid() != want {
			t.Errorf("%+v: valid %v", result, !want)
		}
	}
}

// A start names its project and which variables it is to get, or neither.
func TestAStartNamesItsProjectAndItsVariables(t *testing.T) {
	const id = "project-000000001"
	var most []string
	for i := range MaxProjectVars + 1 {
		most = append(most, fmt.Sprintf("TOKEN_%d", i))
	}
	for _, c := range []struct {
		project, names string
		want           bool
	}{
		{"", "", true},
		{id, "TOKEN", true},
		{id, "DATABASE_URL,TOKEN", true},
		{id, strings.Join(most[1:], ","), true},
		{id, strings.Join(most, ","), false},
		{id, "", false},
		{"", "TOKEN", false},
		{"x", "TOKEN", false},
		{"../x", "TOKEN", false},
		{id, "TOKEN,OTHER,TOKEN", false},
		{id, "TOKEN,", false},
		{id, ",TOKEN", false},
		{id, "TOKEN, OTHER", false},
		{id, "token", false},
		{id, "TOKEN=value", false},
		{id, "TOKEN\n", false},
		{id, "A" + strings.Repeat("B", 64), false},
	} {
		for _, body := range []Body{Create{Title: "t", Cols: 80, Rows: 24, Vars: c.project, VarNames: c.names}, VMMake{Name: "vm-a", Project: c.project, VarNames: c.names}, VMMake{Name: "vm-a", Again: true, Project: c.project, VarNames: c.names},
			SessionMode{To: SessionModeChat, Tool: "opencode", Dir: "/tmp", ACPSessionID: "ses_abc12345", Vars: c.project, VarNames: c.names},
			ChatReattach{Tool: "opencode", Dir: "/tmp", ACPSessionID: "ses_abc12345", Vars: c.project, VarNames: c.names}} {
			if body.valid() != c.want {
				t.Errorf("%+v: valid %v", body, !c.want)
			}
		}
	}
}

// Only a machine that agreed to starts with variables says that a reconnected chat was running all along.
func TestAKeptChatIsSaidOnlyWhereStartsCarryVariables(t *testing.T) {
	kept := SessionChanged{State: Running, Kept: true}
	if !kept.valid() || (SessionChanged{State: Exited, Kept: true}).valid() {
		t.Error("kept is for a running session alone")
	}
	if kept.ForFeatures(ProjectVarsFeature).Kept || !kept.ForFeatures(ProjectVarsStartFeature).Kept {
		t.Error("kept follows the wrong feature")
	}
}
