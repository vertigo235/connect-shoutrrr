package main

import "testing"

func TestValidateTargetsCoversShoutrrrSchemes(t *testing.T) {
	cases := []struct {
		name string
		cfg  settings
		raw  string
	}{
		{"bark", settings{BarkHost: "bark.example.invalid"}, "bark://:SECRETbarkDEVICEKEY@bark.example.invalid"},
		{"discord", settings{}, "discord://SECRETdiscordTOKEN@123456789012345678"},
		{"generic", settings{GenericHost: "hooks.example.invalid"}, "generic://hooks.example.invalid/webhook"},
		{"googlechat", settings{}, "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=k&token=t"},
		{"hangouts", settings{}, "hangouts://chat.googleapis.com/v1/spaces/FOO/messages?key=k&token=t"},
		{"gotify", settings{GotifyHost: "gotify.example.invalid"}, "gotify://gotify.example.invalid/ASECRETgotifyTK"},
		{"homeassistant", settings{HomeAssistantHost: "ha.example.invalid"}, "homeassistant://SECREThassTOKEN@ha.example.invalid"},
		{"ifttt", settings{}, "ifttt://SECRETiftttKEY/?events=event"},
		{"join", settings{}, "join://:SECRETjoinAPIKEY@join/?devices=device"},
		{"lark", settings{}, "lark://open.larksuite.com/SECRETlarkTOKEN"},
		{"logger", settings{}, "logger://"},
		{"matrix", settings{MatrixHost: "matrix.example.invalid"}, "matrix://:SECRETmatrixTOKEN@matrix.example.invalid/?rooms=!ops:example.invalid"},
		{"mattermost", settings{MattermostHost: "mattermost.example.invalid"}, "mattermost://contract@mattermost.example.invalid/SECRETmattermostTOKEN"},
		{"mqtt", settings{MQTTHost: "broker.example.invalid"}, "mqtt://contract:SECRETmqttPASSWORD@broker.example.invalid:1883/contract/topic"},
		{"mqtts", settings{MQTTHost: "broker.example.invalid"}, "mqtts://contract:SECRETmqttsPASSWORD@broker.example.invalid:8883/contract/topic"},
		{"notifiarr", settings{}, "notifiarr://SECRETnotifiarrAPIKEY"},
		{"ntfy", settings{NtfyHost: "ntfy.example.invalid"}, "ntfy://contract:SECRETntfyPASSWORD@ntfy.example.invalid/topic"},
		{"opsgenie", settings{OpsgenieHost: "opsgenie.example.invalid"}, "opsgenie://opsgenie.example.invalid/SECRETopsgenieKEY"},
		{"pagerduty", settings{PagerDutyHost: "events.example.invalid"}, "pagerduty://events.example.invalid/5ec7e75ec7e75ec7e75ec7e75ec7e700"},
		{"pushbullet", settings{}, "pushbullet://SECRETpushbulletTOKENxxxxxxxxxxxxx"},
		{"pushover", settings{}, "pushover://:SECRETpushoverTOKEN@SECRETpushoverUSER/"},
		{"rocketchat", settings{RocketChatHost: "rocketchat.example.invalid"}, "rocketchat://rocketchat.example.invalid/SECRETrocketTOKEN/channel"},
		{"signal", settings{SignalHost: "signal.example.invalid"}, "signal://signal.example.invalid:8080/+15551234567/+15559876543?token=SECRETsignalTOKEN"},
		{"signalgrid", settings{}, "signalgrid://SECRETsignalgridKEY@SECRETsignalgridCHANNEL"},
		{"slack", settings{}, "slack://AAAAAAAAA/BBBBBBBBB/SECRETslackTOKENxxxxxxxx"},
		{"smtp", settings{SMTPHost: "mail.example.invalid"}, "smtp://contract:SECRETsmtpPASSWORD@mail.example.invalid:587/?fromAddress=from@example.invalid&toAddresses=to@example.invalid"},
		{"teams", settings{TeamsHost: "default0123.environment.api.powerplatform.com"}, "teams://?host=https%3A%2F%2Fdefault0123.environment.api.powerplatform.com%3A443%2Fpowerautomate%2Fautomations%2Fdirect%2Fworkflows%2Fabc%2Ftriggers%2Fmanual%2Fpaths%2Finvoke%3Fsig%3Dx"},
		{"telegram", settings{}, "telegram://123456789:SECRETtelegramTOKENxxxxxxxxxxxxxxxx@telegram?chats=contract"},
		{"twilio", settings{}, "twilio://ACaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa:SECRETtwilioTOKEN@+15551234567/+15559876543"},
		{"wecom", settings{}, "wecom://SECRETwecomKEY"},
		{"xmpp", settings{XMPPHost: "xmpp.example.invalid"}, "xmpp://contract:SECRETxmppPASSWORD@xmpp.example.invalid/?to=bob@example.invalid"},
		{"xmpps", settings{XMPPHost: "xmpp.example.invalid"}, "xmpps://contract:SECRETxmppsPASSWORD@xmpp.example.invalid/?to=bob@example.invalid"},
		{"zulip", settings{ZulipHost: "zulip.example.invalid"}, "zulip://bot%40example.invalid:SECRETzulipKEY@zulip.example.invalid/?stream=foo&topic=bar"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateTargets(&tc.cfg, []string{tc.raw}); err != nil {
				t.Fatalf("target rejected: %v", err)
			}
		})
	}
}
