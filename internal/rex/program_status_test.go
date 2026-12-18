package rex

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func feed(t *testing.T, r *ProgramRecords, s string) []byte {
	t.Helper()
	return r.Feed([]byte(s))
}

func TestProgramRecordsReadReports(t *testing.T) {
	var r ProgramRecords
	reply := feed(t, &r, "\x1b]7501;state=working:progress=40:app=omp\033\\")
	if len(reply) != 0 {
		t.Fatalf("report answered %q", reply)
	}
	st := r.Shown()
	if st == nil || st.State != "working" || st.Progress == nil || *st.Progress != 40 || st.App != "omp" {
		t.Fatalf("shown %+v", st)
	}

	// The last of a key wins, unknown keys pass, malformed pairs are skipped.
	feed(t, &r, "\x1b]7501;state=done:state=blocked:kind=question:unknown=1:oops\033\\")
	st = r.Shown()
	if st == nil || st.State != "blocked" || st.Kind != "question" {
		t.Fatalf("shown %+v", st)
	}
}

func TestProgramRecordsAnswerQueries(t *testing.T) {
	var r ProgramRecords
	reply := feed(t, &r, "\x1b]7501;?\x1b\\")
	if string(reply) != ProgramReply {
		t.Fatalf("reply %q", reply)
	}
	// A query cut across reads is answered once whole.
	half := []byte("\x1b]7501;")
	r2 := ProgramRecords{}
	if reply := r2.Feed(append(half, '?')); len(reply) != 0 {
		t.Fatalf("partial query answered %q", reply)
	}
	if reply := r2.Feed([]byte("\x07")); string(reply) != ProgramReply {
		t.Fatalf("split query answered %q", reply)
	}
}

func TestProgramRecordsDropBadSequences(t *testing.T) {
	longID := strings.Repeat("a", programID+1)
	cases := []string{
		"\x1b]7501;state=nope\033\\",
		"\x1b]7501;progress=10\033\\",
		"\x1b]7501;state=working:id=" + longID + "\033\\",
		"\x1b]7501;state=working:id=a//b\033\\",
		"\x1b]7501;state=working:app=" + strings.Repeat("a", programApp+1) + "\033\\",
		"\x1b]7501;state=working:keytoolongkeytoolong=1\033\\",
		"\x1b]7501;state=working:title=A\033\\",
		"\x1b]7501;state=working:" + strings.Repeat("a", programSequence) + "\033\\",
	}
	for _, seq := range cases {
		var r ProgramRecords
		feed(t, &r, seq)
		if st := r.Shown(); st != nil {
			t.Errorf("%q kept %+v", seq, st)
		}
	}

	// Control characters in decoded text drop the whole sequence.
	control := base64.StdEncoding.EncodeToString([]byte("a\nb"))
	var r ProgramRecords
	feed(t, &r, "\x1b]7501;state=working:title="+control+"\033\\")
	if st := r.Shown(); st != nil {
		t.Errorf("control character kept %+v", st)
	}
}

func TestProgramRecordsTextAndKinds(t *testing.T) {
	var r ProgramRecords
	title := base64.RawStdEncoding.EncodeToString([]byte("构建中"))
	feed(t, &r, "\x1b]7501;state=blocked:kind=permission:title="+title+":progress=999\033\\")
	st := r.Shown()
	if st == nil || st.Kind != "permission" || st.Title != "构建中" || st.Progress != nil {
		t.Fatalf("shown %+v", st)
	}
	// A kind on a state that takes none is dropped.
	feed(t, &r, "\x1b]7501;state=working:kind=permission:progress=0\033\\")
	st = r.Shown()
	if st == nil || st.State != "working" || st.Kind != "" || st.Progress == nil || *st.Progress != 0 {
		t.Fatalf("shown %+v", st)
	}
}

func TestProgramRecordsPrecedenceAndClear(t *testing.T) {
	var r ProgramRecords
	feed(t, &r, "\x1b]7501;state=idle\033\\")
	feed(t, &r, "\x1b]7501;state=done\033\\")
	feed(t, &r, "\x1b]7501;state=working:id=a/b\033\\")
	if st := r.Shown(); st == nil || st.State != "working" {
		t.Fatalf("working shows over done: %+v", st)
	}
	feed(t, &r, "\x1b]7501;state=error:id=x\033\\")
	if st := r.Shown(); st == nil || st.State != "error" {
		t.Fatalf("error shows over working: %+v", st)
	}
	feed(t, &r, "\x1b]7501;state=blocked:kind=auth:id=x\033\\")
	if st := r.Shown(); st == nil || st.State != "blocked" || st.Kind != "auth" {
		t.Fatalf("blocked shows over error: %+v", st)
	}
	// Clearing an id drops it and the records under it.
	feed(t, &r, "\x1b]7501;state=clear:id=a\033\\")
	if st := r.Shown(); st == nil || st.State != "blocked" {
		t.Fatalf("clear under a leaves x: %+v", st)
	}
	feed(t, &r, "\x1b]7501;state=clear:id=x\033\\")
	if st := r.Shown(); st == nil || st.State != "done" {
		t.Fatalf("clear x leaves the root's done: %+v", st)
	}
	feed(t, &r, "\x1b]7501;state=clear\033\\")
	if st := r.Shown(); st != nil {
		t.Fatalf("full clear left %+v", st)
	}
}

func TestProgramRecordsCapAndSeen(t *testing.T) {
	var r ProgramRecords
	for i := 0; i < programRecords+2; i++ {
		feed(t, &r, fmt.Sprintf("\x1b]7501;state=working:id=id%d\033\\", i))
	}
	if r.Len() != programRecords {
		t.Fatalf("kept %d records, want %d", r.Len(), programRecords)
	}
	feed(t, &r, "\x1b]7501;state=clear\033\\")
	feed(t, &r, "\x1b]7501;state=done\033\\")
	if st := r.Shown(); st == nil || st.State != "done" {
		t.Fatalf("done %+v", st)
	}
	r.Seen()
	if st := r.Shown(); st != nil {
		t.Fatalf("seen kept %+v", st)
	}
}

func TestProgramRecordsAware(t *testing.T) {
	var r ProgramRecords
	if r.Aware() {
		t.Fatal("new records are aware")
	}
	feed(t, &r, "\x1b]7501;state=done\033\\")
	if !r.Aware() {
		t.Fatal("a report did not make it aware")
	}
	// 敲键盘清掉 done 记录后仍记得这个程序会上报。
	r.Seen()
	if r.Shown() != nil || !r.Aware() {
		t.Fatal("seen dropped aware")
	}
	// 带 id 的清除不算退出；整终端清除（程序停止上报）才忘掉。
	feed(t, &r, "\x1b]7501;state=clear:id=a\033\\")
	if !r.Aware() {
		t.Fatal("id clear dropped aware")
	}
	feed(t, &r, "\x1b]7501;state=clear\033\\")
	if r.Aware() {
		t.Fatal("full clear kept aware")
	}
	feed(t, &r, "\x1b]7501;state=idle\033\\")
	r.Disarm()
	if r.Aware() {
		t.Fatal("disarm kept aware")
	}
	if st := r.Shown(); st != nil {
		t.Fatalf("disarm kept status %+v", st)
	}
}

func TestSessionProgramStatus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test script needs a POSIX shell")
	}
	dir, err := os.MkdirTemp("/tmp", "rex")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("GOREX_DIR", dir)
	serverDone := make(chan error, 1)
	go func() { serverDone <- Serve() }()
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(filepath.Join(dir, "server.sock")); err == nil {
			break
		}
		select {
		case err := <-serverDone:
			t.Fatalf("会话服务启动失败：%v", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := c.Shutdown(); err != nil {
			t.Error(err)
		}
		c.Close()
		if err := <-serverDone; err != nil {
			t.Error(err)
		}
	}()
	script := `printf '\033]7501;state=working:progress=40:app=omp\033\\'; sleep 5`
	info, err := c.Create(CreateOptions{Command: []string{"/bin/sh", "-c", script}, Dir: "/tmp", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var st *ProgramStatus
	for time.Now().Before(deadline) {
		list, err := c.List()
		if err == nil && len(list) == 1 && list[0].Status != nil {
			st = list[0].Status
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st == nil || st.State != "working" || st.Progress == nil || *st.Progress != 40 || st.App != "omp" {
		t.Fatalf("status %+v", st)
	}
	if err := c.Kill(info.ID); err != nil {
		t.Fatal(err)
	}
}

func TestProgramRecordsQueryReplyBytes(t *testing.T) {
	var r ProgramRecords
	data := []byte("before\x1b]7501;?\x1b\\after")
	reply := r.Feed(data)
	if !bytes.Equal(reply, []byte(ProgramReply)) {
		t.Fatalf("reply %q", reply)
	}
}
