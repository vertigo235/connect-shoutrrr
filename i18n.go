package main

// The words the messages are built from. English only: a module is a small
// thing and one language is what the deployment reads.
const (
	langEN = "en"
)

// normLang accepts only en; anything else is English.
func normLang(s string) string {
	return langEN
}

// msgs holds the text for each key. Placeholders follow fmt's %s, %.0f, %.1f.
var msgs = map[string]string{
	"printer":         "Printer",
	"job_started":     "print started",
	"job_finished":    "print finished",
	"job_failed":      "print failed",
	"job_cancelled":   "print cancelled",
	"job_ended":       "print ended",
	"started_at":      "Started %s",
	"ended_at":        "Ended %s",
	"progress":        "Progress %.0f %%",
	"duration":        "Duration %s",
	"filament":        "Filament %s",
	"result_unknown":  "Result unknown, the device reports %s",
	"online":          "connected",
	"offline":         "disconnected",
	"issues":          "notice",
	"on_device":       "On the device: ",
	"new_printer":     "New printer waiting for approval",
	"code":            "Code",
	"model":           "Model",
	"serial":          "Serial number",
	"firmware":        "Firmware",
	"transfer":        "transfer %s",
	"transfer_failed": "failed",
	"transfer_cancel": "cancelled",
	"transfer_interr": "interrupted",
	"transferred":     "%.1f of %.1f MB transferred",
}

// tr returns the text for the key.
func tr(lang, key string) string {
	if m := msgs[key]; m != "" {
		return m
	}
	return key
}
