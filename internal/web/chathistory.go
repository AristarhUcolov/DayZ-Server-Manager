// Copyright (c) 2026 Aristarh Ucolov.
//
// Chat history: the chat archive (chatlog.go) searched across every day at
// once — by player, channel, words and dates — with the most active players
// of the result and a CSV export. Servers (and mods) that write chat into the
// admin log (.ADM) get those lines into the archive too, once per file
// version and never twice: a line the RCon stream already delivered (same
// name and words within a few seconds) is not added again.
package web

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dayzmanager/internal/admlog"
	"dayzmanager/internal/rcon"
	"dayzmanager/internal/util"
)

func (h *handlers) registerChatHistory(mux *http.ServeMux) {
	mux.HandleFunc("/api/chat/search", methods(h.chatSearch, http.MethodGet))
	mux.HandleFunc("/api/chat/search/export", methods(h.chatSearchExport, http.MethodGet))
}

// chatQuery is one search of the history.
type chatQuery struct {
	q, player, channel string
	from, to           string // YYYY-MM-DD, inclusive; "" = open
	limit              int
}

func chatQueryOf(r *http.Request) chatQuery {
	v := r.URL.Query()
	cq := chatQuery{
		q:       strings.ToLower(strings.TrimSpace(v.Get("q"))),
		player:  strings.ToLower(strings.TrimSpace(v.Get("player"))),
		channel: strings.ToLower(strings.TrimSpace(v.Get("channel"))),
		limit:   1000,
	}
	if d := v.Get("from"); reChatDay.MatchString(d) {
		cq.from = d
	}
	if d := v.Get("to"); reChatDay.MatchString(d) {
		cq.to = d
	}
	if n, err := strconv.Atoi(v.Get("limit")); err == nil && n > 0 && n <= 20000 {
		cq.limit = n
	}
	return cq
}

func (cq chatQuery) match(m rcon.ChatMsg) bool {
	if cq.channel != "" && strings.ToLower(m.Channel) != cq.channel {
		return false
	}
	if cq.player != "" && !strings.Contains(strings.ToLower(m.Name), cq.player) && !strings.Contains(strings.ToLower(m.To), cq.player) {
		return false
	}
	return cq.q == "" || strings.Contains(strings.ToLower(m.Text), cq.q)
}

type chatTop struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// search walks the days of the range, newest first: up to limit matches
// (newest first), how many there are in all, the players who wrote most of
// them and the channels seen.
func (a *chatArchive) search(cq chatQuery) (msgs []rcon.ChatMsg, total int, top []chatTop, channels []string) {
	msgs, total, top, channels, _ = a.searchAll(cq)
	return
}

// searchAll is search, plus how many players wrote the matches.
func (a *chatArchive) searchAll(cq chatQuery) (msgs []rcon.ChatMsg, total int, top []chatTop, channels []string, players int) {
	counts := map[string]int{}
	chans := map[string]bool{}
	msgs = []rcon.ChatMsg{}
	for _, day := range a.dayFiles() { // newest first
		if (cq.to != "" && day > cq.to) || (cq.from != "" && day < cq.from) {
			continue
		}
		dm, err := a.readDay(day)
		if err != nil {
			continue
		}
		for i := len(dm) - 1; i >= 0; i-- {
			m := dm[i]
			if m.Channel != "" {
				chans[m.Channel] = true
			}
			if !cq.match(m) {
				continue
			}
			total++
			if m.Source == rcon.ChatFromPlayer && m.Name != "" {
				counts[m.Name]++
			}
			if len(msgs) < cq.limit {
				msgs = append(msgs, m)
			}
		}
	}
	players = len(counts)
	for n, c := range counts {
		top = append(top, chatTop{n, c})
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].Count != top[j].Count {
			return top[i].Count > top[j].Count
		}
		return strings.ToLower(top[i].Name) < strings.ToLower(top[j].Name)
	})
	if len(top) > 8 {
		top = top[:8]
	}
	for c := range chans {
		channels = append(channels, c)
	}
	sort.Strings(channels)
	return msgs, total, top, channels, players
}

func (h *handlers) chatSearch(w http.ResponseWriter, r *http.Request) {
	importing := h.chatImportADMAsync()
	cq := chatQueryOf(r)
	msgs, total, top, channels, players := h.chat.searchAll(cq)
	writeJSON(w, map[string]interface{}{
		"messages":  msgs,
		"total":     total,
		"players":   players,
		"truncated": total > len(msgs),
		"top":       top,
		"channels":  channels,
		"importing": importing,
		"keepDays":  h.app.Cfg().ChatKeepDays,
		"days":      len(h.chat.dayFiles()),
	})
}

// chatSearchExport downloads the search result as CSV (oldest first, every
// match), for a ban appeal or the admins' own records.
func (h *handlers) chatSearchExport(w http.ResponseWriter, r *http.Request) {
	cq := chatQueryOf(r)
	cq.limit = 200000
	msgs, _, _, _ := h.chat.search(cq)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="chat-history.csv"`)
	_, _ = w.Write([]byte("\xef\xbb\xbf")) // BOM: Excel shows Cyrillic/CJK names right
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"date", "time", "channel", "name", "to", "source", "text"})
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		at := time.UnixMilli(m.At)
		_ = cw.Write([]string{at.Format("2006-01-02"), at.Format("15:04:05"), m.Channel, csvText(m.Name), csvText(m.To), m.Source, csvText(m.Text)})
	}
	cw.Flush()
}

// csvText keeps what players typed from being read as a formula when the file
// is opened in Excel or LibreOffice (a name or line starting =, +, -, @, a tab
// or CR runs as one): such a cell gets a leading apostrophe, which the
// spreadsheet shows as plain text.
func csvText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ------------------------------------------------------------ from the ADM

var (
	chatImporting atomic.Bool
	chatImportMu  sync.Mutex // the per-server import state below
	chatImportAt  = map[string]time.Time{}
)

// chatImportADMAsync starts bringing the admin logs' chat lines into the
// archive (at most every two minutes) and reports whether that is running.
func (h *handlers) chatImportADMAsync() bool {
	key := h.app.ManagerDir
	chatImportMu.Lock()
	recent := time.Since(chatImportAt[key]) < 2*time.Minute
	if !recent {
		chatImportAt[key] = time.Now()
	}
	chatImportMu.Unlock()
	if !recent && chatImporting.CompareAndSwap(false, true) {
		go util.SafeGo(h.app.Log, "chat from admin logs", func() {
			defer chatImporting.Store(false)
			if n := h.chatImportADM(); n > 0 {
				h.app.Log.Printf("chat history: %d line(s) from the admin logs", n)
			}
		})
	}
	return chatImporting.Load()
}

// chatImportADM copies the chat lines of the admin logs into the archive and
// returns how many it added. A file is read again only when it grew.
func (h *handlers) chatImportADM() int {
	profiles := h.app.Cfg().ProfilesDir
	if !filepath.IsAbs(profiles) {
		profiles = filepath.Join(h.app.ServerDir, profiles)
	}
	entries, err := os.ReadDir(profiles)
	if err != nil {
		return 0
	}
	statePath := filepath.Join(h.chat.dir, ".adm-imported.json")
	done := map[string]int64{}
	if data, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(data, &done)
	}
	keep := h.app.Cfg().ChatKeepDays
	if keep <= 0 {
		keep = 365
	}
	oldest := time.Now().AddDate(0, 0, -keep)
	added := 0
	changed := false
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".adm") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().Before(oldest) || done[e.Name()] == info.Size() {
			continue
		}
		path := filepath.Join(profiles, e.Name())
		msgs := readADMChat(path)
		added += h.chat.addMissing(msgs, oldest)
		done[e.Name()] = info.Size()
		changed = true
	}
	if changed {
		if data, err := json.Marshal(done); err == nil {
			_ = os.MkdirAll(h.chat.dir, 0o755)
			_ = writeFileAtomic(statePath, data)
		}
	}
	return added
}

// readADMChat reads the chat lines of one admin log with their full time
// (the file's header date plus each line's clock, past midnight too).
func readADMChat(path string) []rcon.ChatMsg {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []rcon.ChatMsg
	var day time.Time
	var last time.Duration
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if d, ok := admlog.HeaderDate(line); ok {
			day, last = d, 0
			continue
		}
		if day.IsZero() || !strings.Contains(line, "Chat(") {
			continue
		}
		ev, ok := admlog.ParseLine(line)
		if !ok || ev.Type != "chat" || ev.Player == "" {
			continue
		}
		tod, ok := admlog.TimeOfDay(ev.Time)
		if !ok {
			continue
		}
		if tod < last {
			day = day.AddDate(0, 0, 1) // the clock went past midnight
		}
		last = tod
		channel, text := "Global", ev.Message
		if i := strings.Index(ev.Message, ": "); i > 0 {
			channel, text = ev.Message[:i], ev.Message[i+2:]
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		out = append(out, rcon.ChatMsg{At: day.Add(tod).UnixMilli(), Channel: normalChannel(channel), Name: ev.Player, Text: text})
	}
	return out
}

// normalChannel writes an ADM channel ("GLOBAL") the way the RCon stream
// does ("Global").
func normalChannel(c string) string {
	c = strings.TrimSpace(c)
	if c == "" {
		return "Global"
	}
	return strings.ToUpper(c[:1]) + strings.ToLower(c[1:])
}

// addMissing appends the messages a day does not have yet (same name and
// words within five seconds count as the same line) through the writer,
// and returns how many it queued.
func (a *chatArchive) addMissing(msgs []rcon.ChatMsg, oldest time.Time) int {
	byDay := map[string][]rcon.ChatMsg{}
	for _, m := range msgs {
		if m.At < oldest.UnixMilli() || m.At > time.Now().Add(time.Minute).UnixMilli() {
			continue
		}
		byDay[dayOf(m.At)] = append(byDay[dayOf(m.At)], m)
	}
	n := 0
	for day, list := range byDay {
		have, _ := a.readDay(day)
		seen := map[string][]int64{}
		for _, m := range have {
			k := m.Name + "\x1f" + m.Text
			seen[k] = append(seen[k], m.At)
		}
		for _, m := range list {
			k := m.Name + "\x1f" + m.Text
			dup := false
			for _, at := range seen[k] {
				if d := at - m.At; d > -5000 && d < 5000 {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			seen[k] = append(seen[k], m.At)
			select { // the writer goroutine owns the day files
			case a.ch <- m:
				n++
			case <-time.After(5 * time.Second):
				return n // no writer (shutting down): the next import adds the rest
			}
		}
	}
	return n
}
