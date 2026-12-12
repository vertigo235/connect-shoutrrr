package main

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// targetPolicy describes the network destination a Shoutrrr service can use.
// Fixed hosts are declared directly in module.yaml; a host option declares a
// self-hosted or otherwise custom endpoint.
type targetPolicy struct {
	defaultHost      string
	defaultPort      int
	disableTLSPort   int
	fixedHosts       []string
	ports            []int
	hostOption       string
	hostInURL        bool
	allowDefault     bool
	allowCustom      bool
	queryEndpointKey string
}

var targetPolicies = map[string]targetPolicy{
	"bark": {
		defaultPort: 443, ports: []int{80, 443, 8080, 8443}, hostOption: "bark_host", hostInURL: true, allowCustom: true,
	},
	"discord": {fixedHosts: []string{"discord.com"}, ports: []int{443}},
	"generic": {
		defaultPort: 443, ports: []int{80, 443, 8080, 8443}, hostOption: "generic_host", hostInURL: true, allowCustom: true,
	},
	"gotify": {
		defaultPort: 443, ports: []int{80, 443, 8080, 8443}, hostOption: "gotify_host", hostInURL: true, allowCustom: true,
	},
	"googlechat": {
		defaultHost: "chat.googleapis.com", defaultPort: 443,
		fixedHosts: []string{"chat.googleapis.com"}, ports: []int{443},
		hostOption: "googlechat_host", hostInURL: true, allowDefault: true, allowCustom: true,
	},
	"hangouts": {
		defaultHost: "chat.googleapis.com", defaultPort: 443,
		fixedHosts: []string{"chat.googleapis.com"}, ports: []int{443},
		hostOption: "googlechat_host", hostInURL: true, allowDefault: true, allowCustom: true,
	},
	"homeassistant": {
		defaultPort: 443, disableTLSPort: 8123, ports: []int{80, 443, 8123, 8443}, hostOption: "homeassistant_host", hostInURL: true, allowCustom: true,
	},
	"ifttt": {fixedHosts: []string{"maker.ifttt.com"}, ports: []int{443}},
	"join":  {fixedHosts: []string{"joinjoaomgcd.appspot.com"}, ports: []int{443}},
	"lark": {
		defaultHost: "open.larksuite.com", defaultPort: 443,
		fixedHosts: []string{"open.larksuite.com", "open.feishu.cn"}, ports: []int{443},
		hostOption: "lark_host", hostInURL: true, allowDefault: true, allowCustom: true,
	},
	"matrix": {
		defaultPort: 443, ports: []int{80, 443, 8448}, hostOption: "matrix_host", hostInURL: true, allowCustom: true,
	},
	"mattermost": {
		defaultPort: 443, ports: []int{80, 443, 8065, 8080}, hostOption: "mattermost_host", hostInURL: true, allowCustom: true,
	},
	"mqtt": {
		defaultPort: 1883, ports: []int{1883, 8883}, hostOption: "mqtt_host", hostInURL: true, allowCustom: true,
	},
	"mqtts": {
		defaultPort: 8883, ports: []int{1883, 8883}, hostOption: "mqtt_host", hostInURL: true, allowCustom: true,
	},
	"ntfy": {
		defaultHost: "ntfy.sh", defaultPort: 443,
		fixedHosts: []string{"ntfy.sh"}, ports: []int{80, 443, 8080, 8443},
		hostOption: "ntfy_host", hostInURL: true, allowDefault: true, allowCustom: true,
	},
	"notifiarr": {fixedHosts: []string{"notifiarr.com"}, ports: []int{443}},
	"opsgenie": {
		defaultHost: "api.opsgenie.com", defaultPort: 443,
		fixedHosts: []string{"api.opsgenie.com", "api.eu.opsgenie.com", "api.atlassian.com"}, ports: []int{443, 8443},
		hostOption: "opsgenie_host", hostInURL: true, allowDefault: true, allowCustom: true,
	},
	"pagerduty": {
		defaultHost: "events.pagerduty.com", defaultPort: 443,
		fixedHosts: []string{"events.pagerduty.com", "events.eu.pagerduty.com"}, ports: []int{443, 8443},
		hostOption: "pagerduty_host", hostInURL: true, allowDefault: true, allowCustom: true,
	},
	"pushbullet": {fixedHosts: []string{"api.pushbullet.com"}, ports: []int{443}},
	"pushover":   {fixedHosts: []string{"api.pushover.net"}, ports: []int{443}},
	"rocketchat": {
		defaultPort: 443, ports: []int{80, 443, 3000, 3001, 5000, 5055, 8443}, hostOption: "rocketchat_host", hostInURL: true, allowCustom: true,
	},
	"signal": {
		defaultPort: 8080, disableTLSPort: 8080, ports: []int{80, 443, 8080, 8443, 9922}, hostOption: "signal_host", hostInURL: true, allowCustom: true,
	},
	"signalgrid": {fixedHosts: []string{"api.signalgrid.co"}, ports: []int{443}},
	"slack":      {fixedHosts: []string{"hooks.slack.com", "slack.com"}, ports: []int{443}},
	"smtp": {
		defaultPort: 25, ports: []int{25, 465, 587, 2525}, hostOption: "smtp_host", hostInURL: true, allowCustom: true,
	},
	"teams": {
		defaultPort: 443, ports: []int{443}, hostOption: "teams_host", allowCustom: true,
	},
	"telegram": {
		fixedHosts: []string{"api.telegram.org"}, ports: []int{80, 443, 8080, 8081, 8443},
		hostOption: "telegram_api_host", queryEndpointKey: "apiurl", allowCustom: true,
	},
	"twilio": {fixedHosts: []string{"api.twilio.com"}, ports: []int{443}},
	"wecom":  {fixedHosts: []string{"qyapi.weixin.qq.com"}, ports: []int{443}},
	"xmpp": {
		defaultPort: 5222, ports: []int{443, 5222, 5223, 5269}, hostOption: "xmpp_host", hostInURL: true, allowCustom: true,
	},
	"xmpps": {
		defaultPort: 5223, ports: []int{443, 5222, 5223, 5269}, hostOption: "xmpp_host", hostInURL: true, allowCustom: true,
	},
	"zulip": {
		defaultPort: 443, ports: []int{80, 443}, hostOption: "zulip_host", hostInURL: true, allowCustom: true,
	},
	// logger is a local Shoutrrr service and creates no egress connection.
	"logger": {},
}

func (s *settings) targetHost(option string) string {
	switch option {
	case "bark_host":
		return s.BarkHost
	case "generic_host":
		return s.GenericHost
	case "gotify_host":
		return s.GotifyHost
	case "googlechat_host":
		return s.GoogleChatHost
	case "homeassistant_host":
		return s.HomeAssistantHost
	case "lark_host":
		return s.LarkHost
	case "matrix_host":
		return s.MatrixHost
	case "mattermost_host":
		return s.MattermostHost
	case "mqtt_host":
		return s.MQTTHost
	case "ntfy_host":
		return s.NtfyHost
	case "opsgenie_host":
		return s.OpsgenieHost
	case "pagerduty_host":
		return s.PagerDutyHost
	case "rocketchat_host":
		return s.RocketChatHost
	case "signal_host":
		return s.SignalHost
	case "smtp_host":
		return s.SMTPHost
	case "smtp_token_host":
		return s.SMTPTokenHost
	case "teams_host":
		return s.TeamsHost
	case "telegram_api_host":
		return s.TelegramAPIHost
	case "xmpp_host":
		return s.XMPPHost
	case "zulip_host":
		return s.ZulipHost
	default:
		return ""
	}
}

func validateTargets(s *settings, urls []string) error {
	if s == nil {
		s = &settings{}
	}
	for i, raw := range urls {
		if err := validateTarget(s, raw); err != nil {
			return fmt.Errorf("target %d: %w", i+1, err)
		}
	}
	return nil
}

func validateTarget(s *settings, raw string) error {
	if raw == "" || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return fmt.Errorf("URL is empty or contains whitespace")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return fmt.Errorf("URL is malformed")
	}
	p, ok := targetPolicies[strings.ToLower(u.Scheme)]
	if !ok {
		return fmt.Errorf("scheme %q is not supported", strings.ToLower(u.Scheme))
	}
	if p.hostInURL {
		if err := validateURLHost(s, u, p); err != nil {
			return err
		}
	}
	if strings.EqualFold(u.Scheme, "teams") {
		if err := validateTeamsEndpoint(s, u, p); err != nil {
			return err
		}
	}
	if strings.EqualFold(u.Scheme, "smtp") {
		if err := validateSMTPTokenEndpoint(s, u, p); err != nil {
			return err
		}
	}
	if p.queryEndpointKey != "" {
		if err := validateEndpointOverride(s, u, p); err != nil {
			return err
		}
	}
	if !p.hostInURL && u.Port() != "" {
		return fmt.Errorf("port %q is not allowed for %q", u.Port(), strings.ToLower(u.Scheme))
	}
	if len(p.ports) > 0 {
		port, err := targetPort(u, p)
		if err != nil {
			return err
		}
		if !containsInt(p.ports, port) {
			return fmt.Errorf("port %d is not allowed for %q", port, strings.ToLower(u.Scheme))
		}
	}
	return nil
}

func validateURLHost(s *settings, u *url.URL, p targetPolicy) error {
	host := strings.ToLower(u.Hostname())
	if host == "" && u.Host != "" {
		return fmt.Errorf("URL has no hostname")
	}
	if host == "" {
		host = strings.ToLower(p.defaultHost)
	}
	if host == "" {
		return fmt.Errorf("URL has no host")
	}
	if !validHost(host) {
		return fmt.Errorf("host %q is not a hostname or IP address", host)
	}

	configured := strings.TrimSpace(s.targetHost(p.hostOption))
	if configured != "" {
		if err := validateHostOption(configured); err != nil {
			return fmt.Errorf("%s: %w", p.hostOption, err)
		}
		if !sameHost(host, configured) {
			return fmt.Errorf("URL host does not match %s", p.hostOption)
		}
		return nil
	}
	if containsHost(p.fixedHosts, host) || (p.allowDefault && sameHost(host, p.defaultHost)) {
		return nil
	}
	if p.allowCustom && p.hostOption != "" {
		return fmt.Errorf("URL host is custom; set %s to the same host", p.hostOption)
	}
	return fmt.Errorf("URL host %q is not allowed", host)
}

func validateTeamsEndpoint(s *settings, u *url.URL, p targetPolicy) error {
	raw := u.Query().Get("host")
	if raw == "" {
		return fmt.Errorf("host must contain the Teams webhook URL")
	}
	endpoint, err := url.Parse(raw)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" {
		return fmt.Errorf("host must be an https URL with a host")
	}
	return validateConfiguredEndpoint(s, endpoint, p, "host")
}

func validateSMTPTokenEndpoint(s *settings, u *url.URL, p targetPolicy) error {
	raw := u.Query().Get("tokenurl")
	if raw == "" {
		return nil
	}
	endpoint, err := url.Parse(raw)
	if err != nil || endpoint.Hostname() == "" || (endpoint.Scheme != "https" && endpoint.Scheme != "http") {
		return fmt.Errorf("tokenurl must be an http(s) URL with a host")
	}
	if endpoint.Scheme == "http" && !isLocalHost(endpoint.Hostname()) {
		return fmt.Errorf("tokenurl may use http only for localhost")
	}
	return validateConfiguredEndpoint(s, endpoint, targetPolicy{
		hostOption: "smtp_token_host", fixedHosts: []string{"oauth2.googleapis.com"},
		defaultHost: "oauth2.googleapis.com", allowDefault: true, allowCustom: true,
	}, "tokenurl")
}

func validateConfiguredEndpoint(s *settings, endpoint *url.URL, p targetPolicy, label string) error {
	host := endpoint.Hostname()
	configured := strings.TrimSpace(s.targetHost(p.hostOption))
	if configured != "" {
		if err := validateHostOption(configured); err != nil {
			return fmt.Errorf("%s: %w", p.hostOption, err)
		}
		if !sameHost(host, configured) {
			return fmt.Errorf("%s host does not match %s", label, p.hostOption)
		}
	} else if !containsHost(p.fixedHosts, host) && !(p.allowDefault && sameHost(host, p.defaultHost)) {
		if p.allowCustom && p.hostOption != "" {
			return fmt.Errorf("%s host is custom; set %s to the same host", label, p.hostOption)
		}
		return fmt.Errorf("%s host %q is not allowed", label, host)
	}
	port, err := endpointPort(endpoint, p.defaultPort)
	if err != nil {
		return err
	}
	if label == "host" && !containsInt(p.ports, port) {
		return fmt.Errorf("Teams webhook port %d is not allowed", port)
	}
	if label == "tokenurl" && !containsInt([]int{80, 443, 8080, 8443}, port) {
		return fmt.Errorf("tokenurl port %d is not allowed", port)
	}
	return nil
}

func isLocalHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validateEndpointOverride(s *settings, u *url.URL, p targetPolicy) error {
	raw := u.Query().Get(p.queryEndpointKey)
	if raw == "" {
		return nil
	}
	e, err := url.Parse(raw)
	if err != nil || e.Hostname() == "" || (e.Scheme != "" && e.Scheme != "http" && e.Scheme != "https") {
		return fmt.Errorf("%s must be an http(s) URL with a host", p.queryEndpointKey)
	}
	if p.hostOption == "" {
		return fmt.Errorf("custom %s is not allowed", p.queryEndpointKey)
	}
	configured := strings.TrimSpace(s.targetHost(p.hostOption))
	if configured == "" {
		return fmt.Errorf("set %s for a custom %s", p.hostOption, p.queryEndpointKey)
	}
	if err := validateHostOption(configured); err != nil {
		return fmt.Errorf("%s: %w", p.hostOption, err)
	}
	if !sameHost(e.Hostname(), configured) {
		return fmt.Errorf("%s host does not match %s", p.queryEndpointKey, p.hostOption)
	}
	port, err := endpointPort(e, p.defaultPort)
	if err != nil {
		return err
	}
	if !containsInt(p.ports, port) {
		return fmt.Errorf("%s port %d is not allowed", p.queryEndpointKey, port)
	}
	return nil
}

func targetPort(u *url.URL, p targetPolicy) (int, error) {
	if raw := u.Port(); raw != "" {
		return parsePort(raw)
	}
	if raw := u.Query().Get("port"); raw != "" {
		return parsePort(raw)
	}
	port := p.defaultPort
	q := u.Query()
	if strings.EqualFold(q.Get("disabletls"), "yes") || strings.EqualFold(q.Get("disabletls"), "true") || strings.EqualFold(q.Get("scheme"), "http") {
		if p.disableTLSPort > 0 {
			port = p.disableTLSPort
		} else if containsInt(p.ports, 80) {
			port = 80
		}
	}
	if port == 0 && containsInt(p.ports, 443) {
		port = 443
	}
	if port == 0 && len(p.ports) == 1 {
		port = p.ports[0]
	}
	if port == 0 {
		return 0, fmt.Errorf("URL has no port")
	}
	return port, nil
}

func endpointPort(u *url.URL, fallback int) (int, error) {
	if u.Port() != "" {
		return parsePort(u.Port())
	}
	if fallback == 0 {
		fallback = 443
		if strings.EqualFold(u.Scheme, "http") {
			fallback = 80
		}
	}
	return fallback, nil
}

func parsePort(raw string) (int, error) {
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("port %q is invalid", raw)
	}
	return port, nil
}

func validateHostOption(host string) error {
	if host == "" || strings.TrimSpace(host) != host || strings.ContainsAny(host, "/?#@") {
		return fmt.Errorf("must be a bare hostname or IP address")
	}
	if strings.HasPrefix(host, "[") || strings.HasSuffix(host, "]") {
		return fmt.Errorf("must not include IPv6 brackets")
	}
	if !validHost(host) {
		return fmt.Errorf("must be a hostname or IP address")
	}
	return nil
}

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	trimmed := strings.TrimSuffix(host, ".")
	if trimmed == "" || len(trimmed) > 253 || strings.ContainsAny(trimmed, "*:;,") {
		return false
	}
	for _, label := range strings.Split(trimmed, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

func sameHost(a, b string) bool {
	return strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

func containsHost(hosts []string, want string) bool {
	for _, host := range hosts {
		if sameHost(host, want) {
			return true
		}
	}
	return false
}

func containsInt(values []int, want int) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
