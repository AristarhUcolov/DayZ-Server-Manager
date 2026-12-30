// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/i18n"
	"dayzmanager/internal/server"
)

// The list of events shows the emoji its message starts with; a message
// without one put a whole word there.
func TestDiscordEventIcons(t *testing.T) {
	for _, e := range DiscordCatalog {
		icon, _ := DiscordStyle(e.Key)
		if icon == "" || strings.ContainsFunc(icon, func(r rune) bool { return r < 0x2000 }) {
			t.Errorf("%s: icon %q", e.Key, icon)
		}
		for _, l := range i18n.Supported() {
			if title := i18n.Text(l, "discord."+e.Key); !strings.HasPrefix(title, icon+" ") {
				t.Errorf("%s in %s: %q does not start with %s", e.Key, l, title, icon)
			}
		}
	}
}

// A restart that waits for an empty server has no time; the status message said
// "restart: an hour ago".
func TestWaitingRestartHasNoTime(t *testing.T) {
	plan := &server.RestartPlan{At: time.Unix(1798394400, 0)}
	if s := restartWhen("en", plan); s != "<t:1798394400:R>" {
		t.Fatalf("a planned one: %q", s)
	}
	plan.WaitingEmpty = true
	for _, l := range i18n.Supported() {
		if s := restartWhen(l, plan); s != i18n.Text(l, "restart.waitingEmpty") || strings.Contains(s, "<t:") {
			t.Errorf("%s: %q", l, s)
		}
	}
}

// Each event goes to its own channel when that channel has a webhook, else
// down the fallbacks (kills and chat → players → main); the admin can send an
// event elsewhere.
func TestDiscordRouting(t *testing.T) {
	cfg := &config.Manager{DiscordWebhookURL: "M"}
	hook := func(key string) string {
		ev, ok := discordEvent(key)
		if !ok {
			t.Fatalf("no event %s", key)
		}
		return discordHook(cfg, eventChannel(cfg, ev))
	}
	for _, k := range []string{"kill", "chat", "crashed", "online", "ban"} {
		if h := hook(k); h != "M" {
			t.Fatalf("%s without channels: %q", k, h)
		}
	}
	cfg.DiscordPlayersWebhookURL = "P"
	if hook("kill") != "P" || hook("chat") != "P" || hook("join") != "P" || hook("online") != "M" {
		t.Fatal("players channel")
	}
	cfg.DiscordChannels = map[string]string{"kills": "K", "alerts": "A", "public": "U", "admin": "D"}
	if hook("kill") != "K" || hook("chat") != "P" || hook("crashed") != "A" || hook("restart") != "U" || hook("ban") != "D" {
		t.Fatal("own channels")
	}
	cfg.DiscordRoutes = map[string]string{"kill": "main", "chat": "nonsense"}
	if hook("kill") != "M" || hook("chat") != "P" {
		t.Fatal("routes")
	}
	if discordHook(cfg, "public") != "U" {
		t.Fatal("status message channel")
	}
}
