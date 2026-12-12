package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func jobPayload(outcome string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"job_id":              "j1",
		"display_name":        "benchy.gcode",
		"outcome":             outcome,
		"progress":            100.0,
		"time_printing_s":     5400,
		"time_printing_known": true,
		"filament_used_mm":    38000,
		"filament_used_known": true,
	})
	return b
}

func TestFinishedJobMessage(t *testing.T) {
	n, ok := buildJob("com.prusa.connect.device.job.settled", jobPayload("finished"), "Bedroom")
	if !ok {
		t.Fatal("finished job produced no message")
	}
	if n.kind != "success" {
		t.Fatalf("kind = %q, want success", n.kind)
	}
	for _, want := range []string{"Bedroom", "print finished", "benchy.gcode", "Duration", "Filament"} {
		if !strings.Contains(n.title+n.body, want) {
			t.Fatalf("message missing %q:\ntitle=%s\nbody=%s", want, n.title, n.body)
		}
	}
}

func TestNewPrinterMessageOmitsRegistrationCode(t *testing.T) {
	n, ok := specByKey("new_printer").build(json.RawMessage(`{"code":"secret-code","model":"MK4","serial":"SN1","firmware":"5.0"}`), "", &settings{}, &app{})
	if !ok {
		t.Fatal("new printer payload produced no message")
	}
	if strings.Contains(n.title+n.body, "secret-code") || strings.Contains(n.title+n.body, "Code") {
		t.Fatalf("registration code disclosed: %+v", n)
	}
	for _, want := range []string{"MK4", "SN1", "5.0"} {
		if !strings.Contains(n.body, want) {
			t.Fatalf("new printer message missing %q: %q", want, n.body)
		}
	}
}

func TestFailedJobIsFailure(t *testing.T) {
	n, ok := buildJob("com.prusa.connect.device.job.settled", jobPayload("failed"), "Bedroom")
	if !ok {
		t.Fatal("failed job produced no message")
	}
	if n.kind != "failure" {
		t.Fatalf("kind = %q, want failure", n.kind)
	}
}

func TestCancelledJobIsWarning(t *testing.T) {
	n, ok := buildJob("com.prusa.connect.device.job.settled", jobPayload("cancelled"), "Bedroom")
	if !ok {
		t.Fatal("cancelled job produced no message")
	}
	if n.kind != "warning" {
		t.Fatalf("kind = %q, want warning", n.kind)
	}
}

func TestUnknownOutcomeIsInfo(t *testing.T) {
	n, ok := buildJob("com.prusa.connect.device.job.settled", jobPayload("unknown"), "Bedroom")
	if !ok {
		t.Fatal("unknown outcome job produced no message")
	}
	if n.kind != "info" {
		t.Fatalf("kind = %q, want info", n.kind)
	}
}

func TestJobOutcomesFilter(t *testing.T) {
	cfg := &settings{Outcomes: []string{"finished", "failed"}}
	n, ok := specByKey("job_settled").build(jobPayload("cancelled"), "Bedroom", cfg, &app{issueSig: map[string]string{}})
	if ok {
		t.Fatalf("cancelled job should be filtered out; got %+v", n)
	}
}

func TestDeviceNameFallback(t *testing.T) {
	names := map[string]string{"id-1": "Bedroom"}
	if got := deviceName(names, "id-1", "en"); got != "Bedroom" {
		t.Fatalf("got %q, want Bedroom", got)
	}
	if got := deviceName(names, "id-2", "en"); got != "Printer" {
		t.Fatalf("got %q, want Printer", got)
	}
}

func TestBuildJobRejectsGarbage(t *testing.T) {
	if _, ok := buildJob("com.prusa.connect.device.job.settled", json.RawMessage(`{"nope":`), "Bedroom"); ok {
		t.Fatal("garbage payload produced a message")
	}
}

func TestUrlsSplit(t *testing.T) {
	s := &settings{URLs: "telegram://bot@chat\n\n  gotify://app@host  \nlogger://\n"}
	got := s.urls()
	want := []string{"telegram://bot@chat", "gotify://app@host", "logger://"}
	if len(got) != len(want) {
		t.Fatalf("urls() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("urls()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := (&settings{}).urls(); got != nil {
		t.Fatalf("empty URLs gave %v, want nil", got)
	}
}

func TestFlexListAcceptsStringAndJSON(t *testing.T) {
	var l flexList
	if err := json.Unmarshal([]byte(`["a","b"]`), &l); err != nil {
		t.Fatalf("json list: %v", err)
	}
	if len(l) != 2 || l[0] != "a" || l[1] != "b" {
		t.Fatalf("got %v", l)
	}
	if err := json.Unmarshal([]byte(`"[\"x\",\"y\"]"`), &l); err != nil {
		t.Fatalf("string list: %v", err)
	}
	if len(l) != 2 || l[0] != "x" || l[1] != "y" {
		t.Fatalf("got %v", l)
	}
	var empty flexList
	if err := json.Unmarshal([]byte(`""`), &empty); err != nil {
		t.Fatalf("empty: %v", err)
	}
	if empty != nil {
		t.Fatalf("empty string gave %v, want nil", empty)
	}
}

func TestFlexBoolAcceptsTaggedValue(t *testing.T) {
	var b flexBool
	if err := json.Unmarshal([]byte(`true`), &b); err != nil || !bool(b) {
		t.Fatalf("bool: %v", b)
	}
	if err := json.Unmarshal([]byte(`"false"`), &b); err != nil || bool(b) {
		t.Fatalf("string: %v", b)
	}
}

func TestBuildIssuesDeduplicatesBySignature(t *testing.T) {
	ap := &app{issueSig: map[string]string{}}
	payload := json.RawMessage(`{"issues":[{"reason":"awaiting_operator","severity":"error","detail":"Filament runout"}]}`)
	n1, ok1 := buildIssues(payload, "Printer", &settings{}, ap)
	if !ok1 {
		t.Fatal("first issues frame produced no message")
	}
	n2, ok2 := buildIssues(payload, "Printer", &settings{}, ap)
	if ok2 {
		t.Fatalf("identical issues frame re-reported: %+v", n2)
	}
	// Changed detail is new information even with the same reason.
	payload2 := json.RawMessage(`{"issues":[{"reason":"awaiting_operator","severity":"error","detail":"Filament low"}]}`)
	_, ok2 = buildIssues(payload2, "Printer", &settings{}, ap)
	if !ok2 {
		t.Fatal("changed issue detail did not raise a message")
	}
	if n1.kind != "failure" {
		t.Fatalf("error severity gave kind %q, want failure", n1.kind)
	}
}

func TestBuildIssuesDialogTextChangesSignature(t *testing.T) {
	ap := &app{issueSig: map[string]string{}}
	payload := json.RawMessage(`{"issues":[],"dialog":{"title":"Filament runout","text":"Check the filament"}}`)
	n1, ok1 := buildIssues(payload, "Printer", &settings{}, ap)
	if !ok1 {
		t.Fatal("first dialog frame produced no message")
	}
	payload2 := json.RawMessage(`{"issues":[],"dialog":{"title":"Filament runout","text":"Check the extruder"}}`)
	_, ok2 := buildIssues(payload2, "Printer", &settings{}, ap)
	if !ok2 {
		t.Fatal("changed dialog text did not raise a message")
	}
	_ = n1
}

func TestTestMessageBody(t *testing.T) {
	body := testMessageBody("  my test  ", time.Date(2026, 7, 30, 1, 2, 3, 0, time.UTC))
	if !strings.Contains(body, "my test") {
		t.Fatalf("test body must carry the operator text, got %q", body)
	}
	if strings.Contains(body, "  my test") {
		t.Fatalf("test body must trim spaces, got %q", body)
	}
	if !strings.Contains(body, "Sent at ") {
		t.Fatalf("test body must carry the local time, got %q", body)
	}
	if strings.Contains(body, "  ") {
		t.Fatalf("test body must not carry collapsed double spaces, got %q", body)
	}
}
