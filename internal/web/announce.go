// Copyright (c) 2026 Aristarh Ucolov.
//
// The panel's messages to the players (internal/server/announce.go): the
// variables an admin can put into them, who is in the world, and the messages
// of the mission's messages.xml where the panel has to show them itself.
package web

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/i18n"
	"dayzmanager/internal/server"
	dztypes "dayzmanager/internal/types"
)

// messageVars are the variables of a message, in the order the panel lists
// them. {player} is the one it goes to: only in a message to one player.
var messageVars = []string{"player", "server", "map", "online", "max", "restart", "restartIn", "wipe", "wipeIn", "time"}

var reMessageVar = regexp.MustCompile(`\{(` + strings.Join(messageVars, "|") + `)\}`)

// fillMessage puts the values of the variables into a message; false: one of
// them has no value now, and the message makes no sense without it.
func (h *handlers) fillMessage(msg, player string) (string, bool) {
	text, missing := h.fillVars(msg, player)
	return text, len(missing) == 0
}

// fillVars also names the variables without a value.
func (h *handlers) fillVars(msg, player string) (text string, missing []string) {
	text = reMessageVar.ReplaceAllStringFunc(msg, func(v string) string {
		name := v[1 : len(v)-1]
		val := h.messageVar(name, player)
		if val == "" && !contains(missing, name) {
			missing = append(missing, name)
		}
		return val
	})
	return text, missing
}

func (h *handlers) messageVar(name, player string) string {
	now := time.Now()
	lang := h.app.Cfg().Language
	switch name {
	case "player":
		return player
	case "server":
		return h.serverCfgValue("hostname")
	case "map":
		if m, err := h.missionTemplate(); err == nil {
			return h.missionWorldName(m)
		}
	case "online":
		if n := h.playerCount(); n >= 0 {
			return strconv.Itoa(n)
		}
	case "max":
		if v := h.serverCfgValue("maxPlayers"); v != "" {
			return v
		}
		return "60"
	case "restart", "restartIn":
		p := h.app.Server.NextRestart()
		if p == nil || p.WaitingEmpty {
			return ""
		}
		if name == "restart" {
			return sayTime(lang, p.At, now)
		}
		return sayIn(lang, p.At, now)
	case "wipe", "wipeIn":
		w, ok := h.app.Server.NextWipe()
		if !ok {
			return ""
		}
		if name == "wipe" {
			return sayDate(lang, w.At)
		}
		return sayIn(lang, w.At, now)
	case "time":
		return now.Format("15:04")
	}
	return ""
}

func (h *handlers) playerCount() int {
	if f := h.app.Server.PlayerCount; f != nil {
		return f()
	}
	return -1
}

// serverCfgValue is one plain value of the server's config file.
func (h *handlers) serverCfgValue(key string) string { return h.serverCfgValues(key)[0] }

// serverCfgValues reads several settings of serverDZ.cfg at once.
func (h *handlers) serverCfgValues(keys ...string) []string {
	out := make([]string, len(keys))
	sc, err := config.LoadServerCfg(filepath.Join(h.app.ServerDir, h.app.Cfg().ServerCfg))
	if err != nil {
		return out
	}
	for i, key := range keys {
		v, _ := sc.Get(key)
		out[i] = strings.Trim(strings.TrimSpace(v), `";`)
	}
	return out
}

func sayText(lang, key string, pairs ...string) string {
	s := i18n.Text(lang, key)
	if s == "" {
		s = i18n.Text("en", key)
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

// sayIn is how long until a moment, as a player reads it: "45 min", "5 h 10
// min", and from two days on the days of the calendar — from Wednesday to
// Friday it is "2 days".
func sayIn(lang string, at, now time.Time) string {
	min := int((at.Sub(now) + 30*time.Second) / time.Minute)
	if min < 1 {
		min = 1
	}
	switch {
	case min < 60:
		return sayText(lang, "say.min", "{m}", strconv.Itoa(min))
	case min >= 48*60:
		return sayText(lang, "say.days", "{d}", strconv.Itoa(dayNumber(at)-dayNumber(now)))
	case min%60 == 0:
		return sayText(lang, "say.hours", "{h}", strconv.Itoa(min/60))
	}
	return sayText(lang, "say.hm", "{h}", strconv.Itoa(min/60), "{m}", strconv.Itoa(min%60))
}

// dayNumber counts the days of the calendar here.
func dayNumber(t time.Time) int {
	y, m, d := t.Local().Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// sayTime is a moment by the clock, with its date when it is not within a day.
func sayTime(lang string, at, now time.Time) string {
	if at.Sub(now) < 20*time.Hour {
		return at.Local().Format("15:04")
	}
	return sayDate(lang, at)
}

// sayDate is "7 Jan 18:00" the way the language writes it.
func sayDate(lang string, at time.Time) string {
	at = at.Local()
	mon := strconv.Itoa(int(at.Month()))
	months := strings.Split(sayText(lang, "say.months"), ",")
	name := mon
	if len(months) == 12 {
		name = strings.TrimSpace(months[at.Month()-1])
	}
	return sayText(lang, "say.date", "{d}", strconv.Itoa(at.Day()), "{mon}", name, "{n}", mon, "{t}", at.Format("15:04"))
}

// messagesVars: GET the variables with their values of now ("" — none).
func (h *handlers) messagesVars(w http.ResponseWriter, r *http.Request) {
	type item struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	out := make([]item, 0, len(messageVars))
	for _, n := range messageVars {
		out = append(out, item{n, h.messageVar(n, "")})
	}
	writeJSON(w, map[string]interface{}{"vars": out})
}

// playersInGame lists who is in the world, for the messages after joining.
func (h *handlers) playersInGame() ([]server.OnlinePlayer, error) {
	if !h.app.RCon.Configured() {
		return nil, errors.New("RCon is not configured")
	}
	list, err := h.app.RCon.PlayersCached(8 * time.Second)
	if err != nil {
		return nil, err
	}
	out := make([]server.OnlinePlayer, 0, len(list))
	for _, p := range list {
		if p.Lobby {
			continue
		}
		key := p.GUID
		if len(key) < 32 {
			key = "name:" + p.Name
		}
		out = append(out, server.OnlinePlayer{No: p.ID, Key: key, Name: p.Name})
	}
	return out, nil
}

// missionMsgs is messages.xml as it was last read for the players.
type missionMsgs struct {
	mu   sync.Mutex
	path string
	size int64
	mod  time.Time
	list []dztypes.ServerMessage
}

// missionMessages are the messages of the mission's messages.xml, with the
// server's name filled in, when the panel shows them; nil when DayZ does.
func (h *handlers) missionMessages() []dztypes.ServerMessage {
	cfg := h.app.Cfg()
	if !cfg.MessagesByPanel() {
		return nil
	}
	none := []dztypes.ServerMessage{}
	path, err := h.messagesPath()
	if err != nil {
		return none
	}
	st, err := os.Stat(path)
	if err != nil {
		return none
	}
	c := &h.missionMsg
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path != path || c.size != st.Size() || !c.mod.Equal(st.ModTime()) {
		doc, err := dztypes.LoadMessages(path)
		if err != nil {
			h.app.Log.Printf("messages.xml: %v — no message of it is shown", err)
			doc = &dztypes.MessagesDoc{}
		}
		c.path, c.size, c.mod, c.list = path, st.Size(), st.ModTime(), doc.Messages
	}
	name := ""
	out := make([]dztypes.ServerMessage, 0, len(c.list))
	for _, m := range c.list {
		if strings.Contains(strings.ToLower(m.Text), "#name") {
			if name == "" {
				if name = h.serverCfgValue("hostname"); name == "" {
					name = "DayZ"
				}
			}
			m.Text = dztypes.WithServerName(m.Text, name)
		}
		out = append(out, m)
	}
	return out
}
