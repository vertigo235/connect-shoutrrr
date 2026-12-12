package main

import "testing"

func TestValidateTargetsAllowsFixedAndLocalServices(t *testing.T) {
	for _, raw := range []string{
		"pushover://shoutrrr:token@user/",
		"telegram://token@chat",
		"logger://",
	} {
		if err := validateTargets(&settings{}, []string{raw}); err != nil {
			t.Errorf("validateTargets(%q): %v", raw, err)
		}
	}
}

func TestValidateTargetsRequiresMatchingVisibleHost(t *testing.T) {
	cfg := &settings{GotifyHost: "192.168.1.16"}
	if err := validateTargets(cfg, []string{"gotify://token@192.168.1.16:443/path"}); err != nil {
		t.Fatalf("matching host rejected: %v", err)
	}
	if err := validateTargets(cfg, []string{"gotify://token@192.168.1.17:443/path"}); err == nil {
		t.Fatal("mismatching host accepted")
	}
	if err := validateTargets(&settings{}, []string{"gotify://token@192.168.1.16:443/path"}); err == nil {
		t.Fatal("undeclared custom host accepted")
	}
}

func TestValidateTargetsAllowsIPv6AndMQTTPorts(t *testing.T) {
	cfg := &settings{MQTTHost: "fd00::16"}
	if err := validateTargets(cfg, []string{"mqtt://user:pass@[fd00::16]:1883/alerts"}); err != nil {
		t.Fatalf("IPv6 MQTT target rejected: %v", err)
	}
	if err := validateTargets(cfg, []string{"mqtts://user:pass@[fd00::16]:8883/alerts"}); err != nil {
		t.Fatalf("IPv6 MQTT TLS target rejected: %v", err)
	}
}

func TestValidateTargetsRejectsUnsafeDestinations(t *testing.T) {
	cases := []struct {
		name string
		cfg  settings
		raw  string
	}{
		{name: "unknown scheme", raw: "http://example.com/hook"},
		{name: "custom port", cfg: settings{GotifyHost: "host"}, raw: "gotify://token@host:1234/path"},
		{name: "wildcard host", cfg: settings{GotifyHost: "*.example.com"}, raw: "gotify://token@host/path"},
		{name: "custom telegram endpoint", raw: "telegram://token@chat?apiurl=https://printer.local/bot"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateTargets(&tc.cfg, []string{tc.raw}); err == nil {
				t.Fatal("unsafe target accepted")
			}
		})
	}
}

func TestValidateTargetsValidatesTeamsAndSMTPEndpoints(t *testing.T) {
	teams := &settings{TeamsHost: "teams.example.com"}
	if err := validateTargets(teams, []string{"teams://?host=https%3A%2F%2Fteams.example.com%2Fwebhook%2Fid"}); err != nil {
		t.Fatalf("Teams target rejected: %v", err)
	}
	if err := validateTargets(&settings{}, []string{"teams://?host=https%3A%2F%2Fteams.example.com%2Fwebhook%2Fid"}); err == nil {
		t.Fatal("undeclared Teams host accepted")
	}
	if err := validateTargets(&settings{SMTPHost: "mail.example.com"}, []string{"smtp://user:pass@mail.example.com?tokenurl=https%3A%2F%2Foauth2.googleapis.com%2Ftoken"}); err != nil {
		t.Fatalf("default SMTP token endpoint rejected: %v", err)
	}
	cfg := &settings{SMTPHost: "mail.example.com", SMTPTokenHost: "oauth.example.com"}
	if err := validateTargets(cfg, []string{"smtp://user:pass@mail.example.com?tokenurl=https%3A%2F%2Foauth.example.com%2Ftoken"}); err != nil {
		t.Fatalf("custom SMTP token endpoint rejected: %v", err)
	}
}

func TestValidateTargetsAllowsDefaultEndpointVariants(t *testing.T) {
	for _, raw := range []string{
		"ntfy://ntfy.sh/topic",
		"googlechat://chat.googleapis.com/path?key=k&token=t",
		"lark://open.feishu.cn/token",
		"opsgenie://api.eu.opsgenie.com/key",
		"pagerduty://events.eu.pagerduty.com/key",
	} {
		if err := validateTargets(&settings{}, []string{raw}); err != nil {
			t.Errorf("default/declared endpoint %q rejected: %v", raw, err)
		}
	}
}
