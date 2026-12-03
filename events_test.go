package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func jobPayload(outcome string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"job_id":           "j1",
		"display_name":     "benchy.gcode",
		"outcome":          outcome,
		"progress":         100.0,
		"time_printing_s":  5400,
		"time_printing_known": true,
		"filament_used_mm": 38000,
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
