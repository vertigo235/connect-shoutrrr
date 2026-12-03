package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// spec describes one event the `events` setting can turn on.
type spec struct {
	key    string // name in the setting
	typ    string // event type on the bus
	device bool   // the printer's name is asked from the server
	raw    bool   // raw payload to the log, until the fields are measured
	job    bool   // job event: report one message per job and outcome
	build  func(data json.RawMessage, dev string, cfg *settings, a *app) (note, bool)
}

var specs = []spec{
	{key: "job_started", typ: "com.prusa.connect.device.job.started", device: true, job: true,
		build: func(d json.RawMessage, dev string, cfg *settings, a *app) (note, bool) {
			return buildJob("com.prusa.connect.device.job.started", d, dev)
		}},
	{key: "job_settled", typ: "com.prusa.connect.device.job.settled", device: true, job: true,
		build: func(d json.RawMessage, dev string, cfg *settings, a *app) (note, bool) {
			var j jobData
			if json.Unmarshal(d, &j) != nil {
				return note{}, false
			}
			o := j.Outcome
			if o != "finished" && o != "failed" && o != "cancelled" {
				o = "unknown"
			}
			if len(cfg.Outcomes) > 0 && !contains(cfg.Outcomes, o) {
				return note{}, false
			}
			return buildJob("com.prusa.connect.device.job.settled", d, dev)
		}},
	{key: "printer_online", typ: "com.prusa.connect.device.arrived", device: true, raw: true,
		build: func(_ json.RawMessage, dev string, _ *settings, _ *app) (note, bool) {
			return note{title: "🟢 " + dev + ": " + tr(langEN, "online"), kind: "info"}, true
		}},
	{key: "printer_offline", typ: "com.prusa.connect.device.departed", device: true, raw: true,
		build: func(d json.RawMessage, dev string, _ *settings, _ *app) (note, bool) {
			var x struct {
				Reason string `json:"reason"`
			}
			_ = json.Unmarshal(d, &x)
			return note{title: "🔴 " + dev + ": " + tr(langEN, "offline"), body: x.Reason, kind: "warning"}, true
		}},
	{key: "printer_issues", typ: "com.prusa.connect.device.issues.changed", device: true, raw: true,
		build: buildIssues},
	{key: "new_printer", typ: "com.prusa.connect.device.registration.announced",
		build: func(d json.RawMessage, _ string, _ *settings, _ *app) (note, bool) {
			var r struct {
				Code, Model, Serial, Firmware string
			}
			var m map[string]any
			if json.Unmarshal(d, &m) != nil {
				return note{}, false
			}
			str := func(k string) string { s, _ := m[k].(string); return s }
			r.Code, r.Model, r.Serial, r.Firmware = str("code"), str("model"), str("serial"), str("firmware")
			var lines []string
			for _, p := range [][2]string{{tr(langEN, "code"), r.Code}, {tr(langEN, "model"), r.Model}, {tr(langEN, "serial"), r.Serial}, {tr(langEN, "firmware"), r.Firmware}} {
				if p[1] != "" {
					lines = append(lines, p[0]+" "+p[1])
				}
			}
			return note{title: "🆕 " + tr(langEN, "new_printer"), body: strings.Join(lines, "\n"), kind: "info"}, true
		}},
	{key: "upload_failed", typ: "com.prusa.connect.device.transfer.settled", device: true,
		build: func(d json.RawMessage, dev string, _ *settings, _ *app) (note, bool) {
			var t struct {
				State      string `json:"state"`
				BytesSent  int64  `json:"bytes_sent"`
				BytesTotal int64  `json:"bytes_total"`
				Reason     string `json:"reason"`
			}
			if json.Unmarshal(d, &t) != nil || t.State == "done" || t.State == "" {
				return note{}, false
			}
			word := map[string]string{"failed": tr(langEN, "transfer_failed"), "cancelled": tr(langEN, "transfer_cancel"), "interrupted": tr(langEN, "transfer_interr")}[t.State]
			if word == "" {
				word = t.State
			}
			var lines []string
			if t.Reason != "" {
				lines = append(lines, t.Reason)
			}
			if t.BytesTotal > 0 {
				lines = append(lines, fmt.Sprintf(tr(langEN, "transferred"), float64(t.BytesSent)/1e6, float64(t.BytesTotal)/1e6))
			}
			return note{title: "📤 " + dev + ": " + fmt.Sprintf(tr(langEN, "transfer"), word), body: strings.Join(lines, "\n"), kind: "warning"}, true
		}},
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func specByKey(k string) *spec {
	for i := range specs {
		if specs[i].key == k {
			return &specs[i]
		}
	}
	return nil
}

func specByType(t string) *spec {
	for i := range specs {
		if specs[i].typ == t {
			return &specs[i]
		}
	}
	return nil
}

// buildJob builds the message for a print event.
func buildJob(eventType string, raw json.RawMessage, dev string) (note, bool) {
	var d jobData
	if err := json.Unmarshal(raw, &d); err != nil {
		return note{}, false
	}
	var lines []string
	add := func(s string) {
		if s != "" {
			lines = append(lines, s)
		}
	}
	add(fileName(d))
	switch eventType {
	case "com.prusa.connect.device.job.started":
		if t := clock(d.Started); t != "" {
			add(fmt.Sprintf(tr(langEN, "started_at"), t))
		}
		return note{title: "🖨️ " + dev + ": " + tr(langEN, "job_started"), body: strings.Join(lines, "\n"), kind: "info"}, true
	case "com.prusa.connect.device.job.settled":
		var title, kind string
		switch d.Outcome {
		case "finished":
			title, kind = "✅ "+dev+": "+tr(langEN, "job_finished"), "success"
		case "failed":
			title, kind = "❌ "+dev+": "+tr(langEN, "job_failed"), "failure"
		case "cancelled":
			title, kind = "⏹️ "+dev+": "+tr(langEN, "job_cancelled"), "warning"
		default:
			title, kind = "❔ "+dev+": "+tr(langEN, "job_ended"), "info"
		}
		if d.Outcome == "failed" || d.Outcome == "cancelled" {
			add(fmt.Sprintf(tr(langEN, "progress"), d.Progress))
		}
		if d.TimeKnown {
			add(fmt.Sprintf(tr(langEN, "duration"), duration(d.TimePrintingS)))
		}
		if d.FilamentKnown && d.FilamentMM > 0 {
			add(fmt.Sprintf(tr(langEN, "filament"), filament(d.FilamentMM)))
		}
		if t := clock(d.Ended); t != "" {
			add(fmt.Sprintf(tr(langEN, "ended_at"), t))
		}
		if d.Outcome != "finished" && d.Outcome != "failed" && d.Outcome != "cancelled" && d.MachineState != "" {
			add(fmt.Sprintf(tr(langEN, "result_unknown"), d.MachineState))
		}
		return note{title: title, body: strings.Join(lines, "\n"), kind: kind}, true
	}
	return note{}, false
}

// buildIssues reports only when the list of problems changed and is not empty:
// the host sends the whole list on each change.
func buildIssues(d json.RawMessage, dev string, _ *settings, a *app) (note, bool) {
	var x struct {
		Issues []struct {
			Reason   string `json:"reason"`
			Severity string `json:"severity"`
			Detail   string `json:"detail"`
		} `json:"issues"`
		Dialog *struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"dialog"`
	}
	if json.Unmarshal(d, &x) != nil {
		return note{}, false
	}
	var sig strings.Builder
	var lines []string
	worst := "info"
	for _, i := range x.Issues {
		sig.WriteString(i.Reason + "|" + i.Severity + "|" + i.Detail + ";")
		l := i.Reason
		if i.Detail != "" {
			l += ": " + i.Detail
		}
		lines = append(lines, l)
		if i.Severity == "error" {
			worst = "failure"
		} else if i.Severity == "warning" && worst != "failure" {
			worst = "warning"
		}
	}
	if x.Dialog != nil && (x.Dialog.Title != "" || x.Dialog.Text != "") {
		sig.WriteString("dialog|" + x.Dialog.Title + "|" + x.Dialog.Text)
		lines = append(lines, tr(langEN, "on_device")+strings.TrimSpace(x.Dialog.Title+" "+x.Dialog.Text))
	}
	if a.issueSig[dev] == sig.String() {
		return note{}, false
	}
	a.issueSig[dev] = sig.String()
	if sig.Len() == 0 {
		return note{}, false
	}
	return note{title: "⚠️ " + dev + ": " + tr(langEN, "issues"), body: strings.Join(lines, "\n"), kind: worst}, true
}
