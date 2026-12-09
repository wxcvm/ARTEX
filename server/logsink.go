package server

import (
	"context"
	"io"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/config"
	"github.com/Autumn-27/artex/db"
)

// LogLine is one captured backend log entry exposed by the /api/logs endpoints.
type LogLine struct {
	Seq   int64  `json:"seq"`
	DBID  int64  `json:"db_id,omitempty"` // server_logs.id; 0 for pre-persistence entries
	TS    string `json:"ts"`
	Level string `json:"level"` // info | warn | error
	Tag   string `json:"tag"`   // the leading [tag] (pg / planner / activity / …), if any
	Text  string `json:"text"`
}

// dbWriteReq carries a log line to the async DB writer.
type dbWriteReq struct {
	seq int64
	ll  LogLine
}

// logSinkT tees the standard logger into an in-memory ring buffer and fans new
// lines out to SSE subscribers, so the UI can show a live backend log stream.
// It still passes everything through to stderr (the terminal keeps working).
type logSinkT struct {
	mu   sync.Mutex
	ring []LogLine
	cap  int
	seq  int64
	subs map[chan LogLine]struct{}
	out  io.Writer // passthrough (stderr)

	dbOnce sync.Once
	dbCh   chan dbWriteReq // buffered async channel; nil until SetDB is called
}

var logSink = &logSinkT{cap: 3000, subs: map[chan LogLine]struct{}{}, out: os.Stderr}

// ClearRing 清空内存环。
//
// 为什么需要它：日志页的「清空」原来只做了 setLines([]) —— 前端数组清空，
// 但切走再回来会重新拉 DB 历史，旧的又冒出来。真正要清的是这三处：
//  1. DB 的 server_logs（历史分页）
//  2. 这个内存环（/api/logs 返回的就是它）
//  3. 前端当前列表
//
// 2 由这里负责；1 由 db.ClearServerLogs 负责；3 由前端负责。
//
// seq 不重置：SSE 订阅方拿 seq 做游标，倒回去会让它们收到重复行。
func (s *logSinkT) ClearRing() {
	s.mu.Lock()
	s.ring = nil
	s.mu.Unlock()
}

// StartLogCapture redirects the standard log package through the in-memory sink
// (still writing to stderr). Call once at startup, as early as possible.
func StartLogCapture() { log.SetOutput(logSink) }

// SetDB wires a postgres DB into the sink once (idempotent). It:
//  1. Restores the last 100 log rows from DB into the ring so the /logs page
//     shows history immediately after restart.
//  2. Starts an async goroutine that persists every subsequent log line to DB.
func (s *logSinkT) SetDB(ctx context.Context, pg *db.DB) {
	if pg == nil {
		return
	}
	s.dbOnce.Do(func() {
		ch := make(chan dbWriteReq, 2000)
		s.mu.Lock()
		s.dbCh = ch
		s.mu.Unlock()

		// Prepend persisted history without changing startup message IDs.
		if logs, err := pg.RecentLogs(100); err == nil && len(logs) > 0 {
			restored := make([]LogLine, 0, len(logs))
			for _, l := range logs {
				restored = append(restored, LogLine{
					DBID:  l.ID,
					TS:    l.CreatedAt.Format(time.RFC3339),
					Level: l.Level,
					Tag:   l.Tag,
					Text:  maskURLCredentials(l.Text), // rows written before the sink masked them
				})
			}
			s.prependRestored(restored)
		}

		// Async writer: picks from channel and inserts into server_logs.
		// Uses os.Stderr directly to report errors and avoids recursive log calls.
		go func() {
			for {
				select {
				case req, ok := <-ch:
					if !ok {
						return
					}
					id, err := pg.InsertLog(req.ll.Level, req.ll.Tag, req.ll.Text)
					if err != nil {
						_, _ = os.Stderr.Write([]byte("[logsink] db write: " + config.RedactLogText(err.Error()) + "\n"))
						continue
					}
					// Stamp DBID back into the ring entry so history pagination works.
					s.mu.Lock()
					for i := range s.ring {
						if s.ring[i].Seq == req.seq {
							s.ring[i].DBID = id
							break
						}
					}
					s.mu.Unlock()
				case <-ctx.Done():
					return
				}
			}
		}()
	})
}

// prependRestored puts prior-process logs before current-process logs without
// changing any already published sequence or queued DB write cursor.
func (s *logSinkT) prependRestored(lines []LogLine) {
	if len(lines) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range lines {
		lines[i].Seq = int64(i - len(lines))
	}
	s.ring = append(lines, s.ring...)
	if len(s.ring) > s.cap {
		s.ring = s.ring[len(s.ring)-s.cap:]
	}
}

// urlCredentials matches scheme://user:password@ up to the last @ of the
// authority.
var urlCredentials = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@?#]*):[^/\s?#]*@`)

// maskURLCredentials replaces the password of every scheme://user:password@ in
// text. It is a second line of defence for the log sink, which /api/logs
// serves: a log call should not format a secret in the first place.
func maskURLCredentials(text string) string {
	if !strings.Contains(text, "://") {
		return text
	}
	return urlCredentials.ReplaceAllString(text, "${1}:xxxxx@")
}

// redactLogLine masks bearer tokens, api keys and query passwords like
// config.RedactLogText, but keeps the sink's own user:xxxxx@ form for URL
// userinfo. Redacting the whole line first would turn that userinfo into ***@
// and lose the user name the log page shows.
func redactLogLine(text string) string {
	var urls []string
	protected := urlCredentials.ReplaceAllStringFunc(text, func(m string) string {
		urls = append(urls, maskURLCredentials(m))
		return "\x00url" + strconv.Itoa(len(urls)-1) + "\x00"
	})
	protected = config.RedactLogText(protected)
	for i, masked := range urls {
		protected = strings.ReplaceAll(protected, "\x00url"+strconv.Itoa(i)+"\x00", masked)
	}
	return protected
}

// Write implements io.Writer for the log package: one call per log.Printf line.
func (s *logSinkT) Write(p []byte) (int, error) {
	// Redact secrets first (Bearer tokens, api keys, query passwords) and then
	// normalize the URL userinfo to the sink's own xxxxx form, so the log page
	// never shows either a token or a raw password.
	text := redactLogLine(string(p))
	_, _ = io.WriteString(s.out, text) // keep the terminal output
	line := strings.TrimRight(text, "\n")
	if strings.TrimSpace(line) != "" {
		s.add(parseLog(line))
	}
	return len(p), nil
}

func (s *logSinkT) add(l LogLine) {
	s.mu.Lock()
	s.seq++
	l.Seq = s.seq
	s.ring = append(s.ring, l)
	if len(s.ring) > s.cap {
		s.ring = s.ring[len(s.ring)-s.cap:]
	}
	ch := s.dbCh
	// Enqueue the DB write inside the same critical section that assigns the seq,
	// so the async writer observes exactly the ring/subscriber order.
	if ch != nil {
		select {
		case ch <- dbWriteReq{seq: l.Seq, ll: l}:
		default:
		}
	}
	// Fan-out stays under the lock. subscribe's cancel removes the channel and
	// then closes it; a send on a closed channel panics even inside select, so
	// the send and the close must not interleave. The send does not block: a
	// full buffer disconnects that subscriber after its ordered prefix; the SSE
	// handler reconnects with its seq cursor and replays the gap from the ring or
	// the database instead of skipping a line.
	var overflow []chan LogLine
	for sub := range s.subs {
		select {
		case sub <- l:
		default:
			overflow = append(overflow, sub)
		}
	}
	for _, sub := range overflow {
		delete(s.subs, sub)
		close(sub)
	}
	s.mu.Unlock()
}

// recent returns ring lines with Seq > since (capped to limit), and the latest seq.
func (s *logSinkT) recent(since int64, limit int) (lines []LogLine, cursor int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cursor = s.seq
	if limit <= 0 || limit > s.cap {
		limit = s.cap
	}
	for _, l := range s.ring {
		if l.Seq > since || (since == 0 && l.Seq < 0) {
			lines = append(lines, l)
		}
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return lines, cursor
}

func (s *logSinkT) subscribe() (<-chan LogLine, func()) {
	ch := make(chan LogLine, 256)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			s.mu.Lock()
			if _, ok := s.subs[ch]; ok {
				delete(s.subs, ch)
				close(ch)
			}
			s.mu.Unlock()
		})
	}
}

// parseLog pulls a level + [tag] out of a standard-logger line; the timestamp is
// the capture time (RFC3339). Lines written by the slog text handler carry the level
// word right after the LstdFlags timestamp ("WARN [traffic] ..."): that word is the
// level, and the tag after it is the tag. Lines without a level word keep the
// keyword guess and the leading-tag rule.
func parseLog(line string) LogLine {
	msg := line
	// strip the "2006/01/02 15:04:05" LstdFlags prefix if present
	if len(msg) >= 20 && msg[4] == '/' && msg[7] == '/' && msg[10] == ' ' {
		msg = strings.TrimSpace(msg[19:])
	}
	if word, rest, ok := strings.Cut(msg, " "); ok {
		if level := slogLevel(word); level != "" {
			tag, text := splitTag(rest)
			return LogLine{TS: time.Now().Format(time.RFC3339), Level: level, Tag: tag, Text: text}
		}
	}
	tag, _ := splitTag(msg)
	return LogLine{TS: time.Now().Format(time.RFC3339), Level: levelOf(msg), Tag: tag, Text: msg}
}

// slogLevel maps the slog level word to the sink's level, "" when word is not one.
func slogLevel(word string) string {
	switch word {
	case "DEBUG", "INFO":
		return "info"
	case "WARN":
		return "warn"
	case "ERROR":
		return "error"
	}
	return ""
}

// splitTag returns the leading [tag] of msg and the text after it.
func splitTag(msg string) (tag, text string) {
	if strings.HasPrefix(msg, "[") {
		if i := strings.IndexByte(msg, ']'); i > 1 {
			return msg[1:i], strings.TrimSpace(msg[i+1:])
		}
	}
	return "", msg
}

func levelOf(msg string) string {
	low := strings.ToLower(msg)
	for _, k := range []string{"fatal", "panic", "error", "err:", "failed", "dropped", "refused", "✕", "unreachable"} {
		if strings.Contains(low, k) {
			return "error"
		}
	}
	for _, k := range []string{"warn", "disabled", "disable", "skip", "stopped", "⚠", "retry"} {
		if strings.Contains(low, k) {
			return "warn"
		}
	}
	return "info"
}
