// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"testing"

	"dayzmanager/internal/config"
)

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
