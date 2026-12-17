package rex

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"gorex/internal/applog"
)

// ProgramStatus is what a program last said it is doing through OSC 7501
// (program status, revision 0.4), as a terminal shows it.
type ProgramStatus struct {
	State    string `json:"state"`
	Kind     string `json:"kind,omitempty"`
	Progress *int   `json:"progress,omitempty"`
	App      string `json:"app,omitempty"`
	Title    string `json:"title,omitempty"`
	Msg      string `json:"msg,omitempty"`
}

// ProgramReply answers a program's OSC 7501 query: every state and kind
// this terminal takes.
const ProgramReply = "\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"

// The spec's limits: a whole sequence, a key, an app, an id, its segments
// and levels.
const (
	programSequence = 4096
	programKey      = 16
	programApp      = 32
	programID       = 128
	programSegment  = 32
	programLevels   = 8
	programRecords  = 256
)

// The states OSC 7501 reports that this terminal takes.
var programStates = []string{"idle", "working", "done", "blocked", "error"}

// The kinds a blocked program waits for.
var programKinds = []string{"permission", "question", "auth"}

// ProgramRecords keeps the OSC 7501 records of a terminal, read from its
// output as it comes, and the record a row shows.
type ProgramRecords struct {
	mu    sync.Mutex
	clock uint64
	// aware 表示本会话里有程序通过 OSC 7501 上报过状态。这样的程序在
	// 两次上报之间（例如敲键盘清掉了 done）不该再按输出猜它是否在干活：
	// pi 这类交互界面的重绘从不停止。
	aware   bool
	records []programRecord
	// The reader's state while a sequence is cut across reads.
	state         oscState
	continuations int
	body          []byte
	length        int
	overflow      bool
}

type programRecord struct {
	id     string
	status ProgramStatus
	clock  uint64
}

// oscState is where the reader is in an escape sequence of the output.
type oscState uint8

const (
	oscText oscState = iota
	oscEsc
	oscBody
	oscBodyEsc
)

// Feed reads the terminal's output for OSC 7501 sequences, and returns
// what to write back to the program for each query it asks.
func (r *ProgramRecords) Feed(p []byte) []byte {
	reply, _ := r.feed(p)
	return reply
}

func (r *ProgramRecords) feed(p []byte) (reply []byte, changed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// 普通日志和颜色指令无需逐字节解析。末尾可能是半个字符或转义序列时保留完整处理。
	if r.state == oscText && len(p) > 0 && p[len(p)-1] < utf8.RuneSelf && p[len(p)-1] != 0x1b &&
		bytes.IndexByte(p, 0x9d) < 0 && !bytes.Contains(p, []byte("\x1b]")) {
		r.continuations = 0
		return nil, false
	}
	before := r.clock
	for _, b := range p {
		// 中文等多字节字符中的 0x9d 和 0x9c 不是控制符，字符也可能跨越两次读取。
		if r.continuations > 0 && !utf8.RuneStart(b) {
			r.continuations--
			if r.state == oscBody {
				r.collect(b)
			}
			continue
		}
		r.continuations = 0
		if b >= 0xc2 && b <= 0xf4 {
			switch {
			case b < 0xe0:
				r.continuations = 1
			case b < 0xf0:
				r.continuations = 2
			default:
				r.continuations = 3
			}
		}
		switch r.state {
		case oscText:
			switch b {
			case 0x1b:
				r.state = oscEsc
			case 0x9d:
				r.begin()
			}
		case oscEsc:
			switch b {
			case ']':
				r.begin()
			case 0x1b:
			default:
				r.state = oscText
			}
		case oscBody:
			switch b {
			case 0x07:
				reply = r.finish(1, reply)
			case 0x1b:
				r.state = oscBodyEsc
			case 0x9c:
				reply = r.finish(1, reply)
			default:
				r.collect(b)
			}
		case oscBodyEsc:
			switch b {
			case '\\':
				reply = r.finish(2, reply)
			case ']':
				r.begin()
			case 0x1b:
			default:
				r.state = oscText
			}
		}
	}
	return reply, r.clock != before
}

func (r *ProgramRecords) begin() {
	r.state = oscBody
	r.body = r.body[:0]
	r.length = 2
	r.overflow = false
}

func (r *ProgramRecords) collect(b byte) {
	r.length++
	if r.overflow {
		return
	}
	if len(r.body) >= programSequence {
		r.overflow = true
		return
	}
	r.body = append(r.body, b)
}

func (r *ProgramRecords) finish(terminator int, reply []byte) []byte {
	r.state = oscText
	if r.overflow || r.length+terminator > programSequence {
		if !r.overflow {
			applog.Debugf("osc 7501: dropped a sequence of %d bytes", r.length+terminator)
		} else {
			applog.Debugf("osc 7501: dropped a sequence over %d bytes", programSequence)
		}
		return reply
	}
	body, ok := bytes.CutPrefix(r.body, []byte("7501;"))
	if !ok {
		return reply
	}
	action, err := parseProgram(body, r.length+terminator)
	if err != nil {
		applog.Debugf("osc 7501: dropped: %v", err)
		return reply
	}
	switch action.kind {
	case programQuery:
		reply = append(reply, ProgramReply...)
	case programReport:
		r.report(action.id, action.status)
	case programClear:
		r.clock++
		r.clear(action.id, action.all)
	}
	return reply
}

// Seen drops done and error records, which the user has seen, as when
// they type into the terminal.
func (r *ProgramRecords) Seen() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	before := len(r.records)
	r.records = slices.DeleteFunc(r.records, func(rec programRecord) bool {
		return rec.status.State == "done" || rec.status.State == "error"
	})
	return len(r.records) != before
}

// Aware 报告本会话里是否有程序上报过 OSC 7501 状态。
func (r *ProgramRecords) Aware() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.aware
}

// Disarm 忘掉上报表的记录，回到 shell 提示符（换了一个前台程序）时调用。
func (r *ProgramRecords) Disarm() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = nil
	r.aware = false
}

// Shown returns the record a row shows: blocked, else error, working,
// done or idle, the one reported last in its state; nil with none.
func (r *ProgramRecords) Shown() *ProgramStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.shown()
}

// Len returns how many records are kept.
func (r *ProgramRecords) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.records)
}

func (r *ProgramRecords) shown() *ProgramStatus {
	for _, state := range []string{"blocked", "error", "working", "done", "idle"} {
		best := -1
		for i := range r.records {
			if r.records[i].status.State == state &&
				(best < 0 || r.records[i].clock > r.records[best].clock) {
				best = i
			}
		}
		if best >= 0 {
			st := r.records[best].status
			return &st
		}
	}
	return nil
}

func (r *ProgramRecords) report(id string, st ProgramStatus) {
	r.clock++
	r.aware = true
	for i := range r.records {
		if r.records[i].id == id {
			r.records[i] = programRecord{id: id, status: st, clock: r.clock}
			return
		}
	}
	if len(r.records) == programRecords {
		oldest := 0
		for i := 1; i < len(r.records); i++ {
			if r.records[i].clock < r.records[oldest].clock {
				oldest = i
			}
		}
		r.records = slices.Delete(r.records, oldest, oldest+1)
	}
	r.records = append(r.records, programRecord{id: id, status: st, clock: r.clock})
}

func (r *ProgramRecords) clear(id string, all bool) {
	if all {
		r.records = nil
		r.aware = false
		return
	}
	under := id + "/"
	r.records = slices.DeleteFunc(r.records, func(rec programRecord) bool {
		return rec.id == id || strings.HasPrefix(rec.id, under)
	})
}

type programActionKind uint8

const (
	programQuery programActionKind = iota
	programReport
	programClear
)

type programAction struct {
	kind   programActionKind
	id     string
	all    bool
	status ProgramStatus
}

// parseProgram reads an OSC 7501 body past `7501;`, `length` bytes from
// OSC through ST; none for one the spec drops.
func parseProgram(body []byte, length int) (programAction, error) {
	if length > programSequence {
		return programAction{}, fmt.Errorf("%d bytes, over %d", length, programSequence)
	}
	if string(bytes.TrimSpace(body)) == "?" {
		return programAction{kind: programQuery}, nil
	}
	var (
		state, id, kind, app, title, msg, progress string
		hasID                                      bool
	)
	for _, pair := range bytes.Split(body, []byte(":")) {
		at := bytes.IndexByte(pair, '=')
		if at < 0 {
			continue
		}
		key := bytes.TrimSpace(pair[:at])
		value := bytes.TrimSpace(pair[at+1:])
		if len(key) == 0 || !lowerKey(key) || !valued(value) {
			continue
		}
		if len(key) > programKey {
			return programAction{}, fmt.Errorf("a key over %d bytes", programKey)
		}
		switch string(key) {
		case "state":
			state = string(value)
		case "id":
			parsed, err := programIDOf(string(value))
			if err != nil {
				return programAction{}, err
			}
			id, hasID = parsed, true
		case "kind":
			kind = string(value)
		case "progress":
			progress = string(value)
		case "app":
			if len(value) > programApp {
				return programAction{}, fmt.Errorf("an app over %d bytes", programApp)
			}
			app = string(value)
		case "title":
			decoded, err := programText(value, "title", 256, 192)
			if err != nil {
				return programAction{}, err
			}
			title = decoded
		case "msg":
			decoded, err := programText(value, "msg", 2732, 2048)
			if err != nil {
				return programAction{}, err
			}
			msg = decoded
		}
	}
	if state == "clear" {
		return programAction{kind: programClear, id: id, all: !hasID}, nil
	}
	if state == "" {
		return programAction{}, fmt.Errorf("no state")
	}
	if !slices.Contains(programStates, state) {
		return programAction{}, fmt.Errorf("state %s is not the spec's", state)
	}
	st := ProgramStatus{State: state}
	if state == "blocked" && slices.Contains(programKinds, kind) {
		st.Kind = kind
	}
	if (state == "working" || state == "blocked") && progress != "" && digits(progress) {
		if value, err := strconv.Atoi(progress); err == nil && value <= 100 {
			st.Progress = &value
		}
	}
	if app != "" && namedString(app) {
		st.App = app
	}
	st.Title, st.Msg = title, msg
	return programAction{kind: programReport, id: id, status: st}, nil
}

func lowerKey(key []byte) bool {
	for _, b := range key {
		if b < 'a' || b > 'z' {
			return false
		}
	}
	return len(key) > 0
}

// valued reports whether every byte is one the spec allows in a value.
func valued(value []byte) bool {
	for _, b := range value {
		switch {
		case alnum(b):
		case b == '_' || b == '.' || b == ',' || b == '+' || b == '/' || b == '=' || b == '-':
		default:
			return false
		}
	}
	return true
}

// named reports whether every byte is one the spec allows in an id or an
// app.
func named(b byte) bool {
	return alnum(b) || b == '_' || b == '.' || b == '+' || b == '-'
}

func namedString(s string) bool {
	for i := 0; i < len(s); i++ {
		if !named(s[i]) {
			return false
		}
	}
	return true
}

func alnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// programIDOf checks an id against the spec's grammar and limits.
func programIDOf(value string) (string, error) {
	segments := strings.Split(value, "/")
	fits := len(value) <= programID && len(segments) <= programLevels
	if fits {
		for _, segment := range segments {
			if len(segment) == 0 || len(segment) > programSegment || !namedString(segment) {
				fits = false
				break
			}
		}
	}
	if !fits {
		return "", fmt.Errorf("id %s is not the spec's", value)
	}
	return value, nil
}

// programText decodes the base64 text a title or a message carries, one
// line, within `encoded` and `decoded` bytes.
func programText(value []byte, key string, encoded, decoded int) (string, error) {
	if len(value) > encoded {
		return "", fmt.Errorf("a %s over %d bytes", key, encoded)
	}
	var (
		text []byte
		err  error
	)
	if len(value)%4 == 0 {
		text, err = base64.StdEncoding.DecodeString(string(value))
	} else {
		text, err = base64.RawStdEncoding.DecodeString(string(value))
	}
	if err != nil {
		return "", fmt.Errorf("%s is no base64: %w", key, err)
	}
	if len(text) > decoded {
		return "", fmt.Errorf("a %s over %d bytes decoded", key, decoded)
	}
	if !utf8.Valid(text) {
		return "", fmt.Errorf("%s is not UTF-8", key)
	}
	for _, r := range string(text) {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%s holds a control character", key)
		}
	}
	return string(text), nil
}
