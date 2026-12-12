package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/shoutrrr"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// note is a finished message. kind is one of info, success, warning, failure;
// it maps onto shoutrrr's levels (Info, Info, Warning, Error).
type note struct {
	title, body, kind string
}

type jobData struct {
	JobID         string  `json:"job_id"`
	DisplayName   string  `json:"display_name"`
	Path          string  `json:"path"`
	Started       string  `json:"started"`
	Ended         string  `json:"ended"`
	Outcome       string  `json:"outcome"`
	MachineState  string  `json:"machine_state"`
	Progress      float64 `json:"progress"`
	TimePrintingS int64   `json:"time_printing_s"`
	TimeKnown     bool    `json:"time_printing_known"`
	FilamentMM    float64 `json:"filament_used_mm"`
	FilamentKnown bool    `json:"filament_used_known"`
}

func duration(s int64) string {
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 3600:
		return fmt.Sprintf("%d min %02d s", s/60, s%60)
	default:
		return fmt.Sprintf("%d h %02d min", s/3600, (s%3600)/60)
	}
}

func filament(mm float64) string {
	if mm >= 1000 {
		return fmt.Sprintf("%.2f m", mm/1000)
	}
	return fmt.Sprintf("%.0f mm", mm)
}

// clock renders a timestamp in the process's local time (time.Local, in the
// container from the mounted /etc/localtime; a scratch image has no tzdata).
// Invalid: empty.
func clock(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339Nano, rfc3339)
	if err != nil {
		return ""
	}
	return t.Local().Format("15:04")
}

func fileName(d jobData) string {
	if d.DisplayName != "" {
		return d.DisplayName
	}
	return d.Path
}

// level maps the note's kind onto shoutrrr's levels.
func level(n note) types.MessageLevel {
	switch n.kind {
	case "warning":
		return types.Warning
	case "failure":
		return types.Error
	default:
		return types.Info
	}
}

// shoutrrrSender is the one place a message goes. One sender per configure,
// one URL per delivery. The URLs carry the credentials and never leave this
// file: they are used to build the sender and never logged.
type shoutrrrSender struct {
	sender *router.ServiceRouter
}

// newShoutrrrSender builds a sender for the given shoutrrr URLs. A bad URL is
// a hard failure at configure time, not a failure inside a send loop.
func newShoutrrrSender(urls []string, cfg *settings) (*shoutrrrSender, error) {
	if len(urls) == 0 {
		return nil, fmt.Errorf("no URLs configured")
	}
	if err := validateTargets(cfg, urls); err != nil {
		return nil, err
	}
	client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return fmt.Errorf("redirects are not allowed")
	}}
	sender, err := shoutrrr.CreateSenderWithOptions(types.SenderOptions{HTTPClient: client}, urls...)
	if err != nil {
		return nil, fmt.Errorf("cannot read configured URLs: %w", err)
	}
	return &shoutrrrSender{sender: sender}, nil
}

func (s *shoutrrrSender) send(ctx context.Context, n note) error {
	if s == nil || s.sender == nil {
		return fmt.Errorf("no sender configured")
	}
	params := types.Params{}
	params.SetTitle(n.title)
	params.SetLevel(level(n))
	body := n.body
	if body == "" {
		body = n.title
	}
	errs := s.sender.SendContext(ctx, body, &params)
	for i, err := range errs {
		if err != nil {
			return fmt.Errorf("url %d: %w", i+1, err)
		}
	}
	return nil
}

func (s *shoutrrrSender) close() {
	if s == nil || s.sender == nil {
		return
	}
	_ = s.sender.Close()
}
