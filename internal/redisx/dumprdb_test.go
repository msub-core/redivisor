package redisx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// startReplFakeServer spins up a TCP listener that replays scripted
// responses to the client's commands. The script is a slice of
// (expectedCommand, reply) pairs. The trailing `body` (optional) is
// written after the script — that's the RDB payload + any post-header
// framing the test sets up.
type replScript struct {
	want  string
	reply string
}

func startReplFakeServer(t *testing.T, script []replScript, body []byte) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

		r := bufio.NewReader(conn)
		for _, step := range script {
			got, err := readClientCommand(r)
			if err != nil {
				t.Errorf("fake server: read command %q: %v", step.want, err)
				return
			}
			if got != step.want {
				t.Errorf("fake server: command = %q, want %q", got, step.want)
				return
			}
			if _, err := conn.Write([]byte(step.reply)); err != nil {
				t.Errorf("fake server: write reply: %v", err)
				return
			}
		}
		if len(body) > 0 {
			if _, err := conn.Write(body); err != nil {
				t.Errorf("fake server: write body: %v", err)
			}
		}
		// Keep the conn open until the client closes it.
		_, _ = io.Copy(io.Discard, conn)
	}()

	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	return ln.Addr().String()
}

// readClientCommand consumes one RESP array of bulk strings and returns
// it as a space-joined string ("AUTH user pass"). Tests assert on the
// joined form, which is easier to read than the raw RESP frame.
func readClientCommand(r *bufio.Reader) (string, error) {
	header, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	header = strings.TrimRight(header, "\r\n")
	if !strings.HasPrefix(header, "*") {
		return "", fmt.Errorf("expected array header, got %q", header)
	}
	var n int
	if _, err := fmt.Sscanf(header[1:], "%d", &n); err != nil {
		return "", err
	}
	parts := make([]string, n)
	for i := 0; i < n; i++ {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return "", err
		}
		lenLine = strings.TrimRight(lenLine, "\r\n")
		if !strings.HasPrefix(lenLine, "$") {
			return "", fmt.Errorf("expected bulk header, got %q", lenLine)
		}
		var bl int
		if _, err := fmt.Sscanf(lenLine[1:], "%d", &bl); err != nil {
			return "", err
		}
		buf := make([]byte, bl+2) // +CRLF
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		parts[i] = string(buf[:bl])
	}
	return strings.Join(parts, " "), nil
}

func TestDumpRDBBulkString(t *testing.T) {
	t.Parallel()

	body := bytes.Repeat([]byte("REDIS-payload"), 100)
	script := []replScript{
		{want: "REPLCONF listening-port 0", reply: "+OK\r\n"},
		{want: "REPLCONF capa eof capa psync2", reply: "+OK\r\n"},
		{want: "PSYNC ? -1", reply: "+FULLRESYNC abcdef0000000000000000000000000000000000 0\r\n"},
	}
	// After PSYNC reply, the master writes the bulk-string header
	// followed by exactly N bytes of RDB. No trailing CRLF, no
	// replication commands.
	header := []byte(fmt.Sprintf("$%d\r\n", len(body)))
	addr := startReplFakeServer(t, script, append(header, body...))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream, err := openReplStream(ctx, addr, "", "", DialOptions{}.defaulted())
	if err != nil {
		t.Fatalf("openReplStream: %v", err)
	}
	defer stream.Close()

	if got := stream.Size(); got != int64(len(body)) {
		t.Errorf("Size() = %d, want %d", got, len(body))
	}
	got, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Errorf("body mismatch: got %d bytes, want %d", len(got), len(body))
	}
}

func TestDumpRDBEOFMarker(t *testing.T) {
	t.Parallel()

	body := []byte("REDIS-diskless-stream-content")
	marker := strings.Repeat("a", rdbEOFMarkerLen)
	script := []replScript{
		{want: "REPLCONF listening-port 0", reply: "+OK\r\n"},
		{want: "REPLCONF capa eof capa psync2", reply: "+OK\r\n"},
		{want: "PSYNC ? -1", reply: "+FULLRESYNC abcdef0000000000000000000000000000000000 0\r\n"},
	}
	header := []byte(fmt.Sprintf("$EOF:%s\r\n", marker))
	stream := append(header, body...)
	stream = append(stream, []byte(marker)...)
	addr := startReplFakeServer(t, script, stream)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s, err := openReplStream(ctx, addr, "", "", DialOptions{}.defaulted())
	if err != nil {
		t.Fatalf("openReplStream: %v", err)
	}
	defer s.Close()

	if got := s.Size(); got != -1 {
		t.Errorf("Size() = %d, want -1 for EOF mode", got)
	}
	got, err := io.ReadAll(s)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Errorf("body mismatch: got %q, want %q", got, body)
	}
}

func TestDumpRDBWithAuth(t *testing.T) {
	t.Parallel()

	body := []byte("auth-payload")
	script := []replScript{
		{want: "AUTH alice hunter2", reply: "+OK\r\n"},
		{want: "REPLCONF listening-port 0", reply: "+OK\r\n"},
		{want: "REPLCONF capa eof capa psync2", reply: "+OK\r\n"},
		{want: "PSYNC ? -1", reply: "+FULLRESYNC abcdef0000000000000000000000000000000000 0\r\n"},
	}
	header := []byte(fmt.Sprintf("$%d\r\n", len(body)))
	addr := startReplFakeServer(t, script, append(header, body...))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream, err := openReplStream(ctx, addr, "alice", "hunter2", DialOptions{}.defaulted())
	if err != nil {
		t.Fatalf("openReplStream: %v", err)
	}
	defer stream.Close()
	got, _ := io.ReadAll(stream)
	if !bytes.Equal(got, body) {
		t.Errorf("body mismatch")
	}
}

func TestDumpRDBAuthFailure(t *testing.T) {
	t.Parallel()

	script := []replScript{
		{want: "AUTH wrong", reply: "-ERR invalid password\r\n"},
	}
	addr := startReplFakeServer(t, script, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := openReplStream(ctx, addr, "", "wrong", DialOptions{}.defaulted())
	if err == nil {
		t.Fatal("expected AUTH failure")
	}
	if !strings.Contains(err.Error(), "AUTH") || !strings.Contains(err.Error(), "invalid password") {
		t.Errorf("error = %q, want AUTH/invalid password", err.Error())
	}
}

func TestDumpRDBRejectsMalformedFullresync(t *testing.T) {
	t.Parallel()

	script := []replScript{
		{want: "REPLCONF listening-port 0", reply: "+OK\r\n"},
		{want: "REPLCONF capa eof capa psync2", reply: "+OK\r\n"},
		{want: "PSYNC ? -1", reply: "-ERR replication disabled\r\n"},
	}
	addr := startReplFakeServer(t, script, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := openReplStream(ctx, addr, "", "", DialOptions{}.defaulted())
	if err == nil {
		t.Fatal("expected FULLRESYNC rejection")
	}
	if !strings.Contains(err.Error(), "FULLRESYNC") {
		t.Errorf("error = %q, want FULLRESYNC mention", err.Error())
	}
}

func TestEOFMarkerReaderSplitsCorrectly(t *testing.T) {
	t.Parallel()

	marker := []byte(strings.Repeat("z", rdbEOFMarkerLen))
	payload := bytes.Repeat([]byte("abcd"), 1024)

	full := append(append([]byte(nil), payload...), marker...)
	r := newEOFMarkerReader(bufio.NewReader(bytes.NewReader(full)), marker)
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("got %d bytes, want %d", len(got), len(payload))
	}
}

func TestEOFMarkerReaderShortReads(t *testing.T) {
	t.Parallel()

	marker := []byte(strings.Repeat("z", rdbEOFMarkerLen))
	payload := []byte("hello, redivisor")
	full := append(append([]byte(nil), payload...), marker...)

	r := newEOFMarkerReader(bufio.NewReader(bytes.NewReader(full)), marker)
	out := make([]byte, 0, len(payload))
	tmp := make([]byte, 3) // tiny destination buffer forces many Read calls
	for {
		n, err := r.Read(tmp)
		out = append(out, tmp[:n]...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
	}
	if !bytes.Equal(out, payload) {
		t.Errorf("got %q, want %q", out, payload)
	}
}

// TestDumpRDBKeepaliveBeforeFullresync exercises the diskless-sync-delay
// scenario observed against msub.kr:6318 — the master streams a few
// bare-LF "\n" keepalives before the +FULLRESYNC reply.
func TestDumpRDBKeepaliveBeforeFullresync(t *testing.T) {
	t.Parallel()

	body := []byte("keepalive-then-bulk-payload")
	script := []replScript{
		{want: "REPLCONF listening-port 0", reply: "+OK\r\n"},
		{want: "REPLCONF capa eof capa psync2", reply: "+OK\r\n"},
		{want: "PSYNC ? -1", reply: "\n\n\n\n\n+FULLRESYNC abcdef0000000000000000000000000000000000 0\r\n"},
	}
	header := []byte(fmt.Sprintf("$%d\r\n", len(body)))
	addr := startReplFakeServer(t, script, append(header, body...))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream, err := openReplStream(ctx, addr, "", "", DialOptions{}.defaulted())
	if err != nil {
		t.Fatalf("openReplStream: %v", err)
	}
	defer stream.Close()
	got, _ := io.ReadAll(stream)
	if !bytes.Equal(got, body) {
		t.Errorf("body mismatch: got %q, want %q", got, body)
	}
}

// TestDumpRDBKeepaliveBeforeRDBHeader covers the WAIT_BGSAVE_END
// scenario — disk-backed BGSAVE in progress: the master sends
// +FULLRESYNC immediately, then keepalive '\n' bytes, then the $N
// header once the dump file is ready.
func TestDumpRDBKeepaliveBeforeRDBHeader(t *testing.T) {
	t.Parallel()

	body := []byte("disk-backed-payload")
	header := fmt.Sprintf("\n\n\n$%d\r\n", len(body))
	script := []replScript{
		{want: "REPLCONF listening-port 0", reply: "+OK\r\n"},
		{want: "REPLCONF capa eof capa psync2", reply: "+OK\r\n"},
		{want: "PSYNC ? -1", reply: "+FULLRESYNC abcdef0000000000000000000000000000000000 0\r\n"},
	}
	addr := startReplFakeServer(t, script, append([]byte(header), body...))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream, err := openReplStream(ctx, addr, "", "", DialOptions{}.defaulted())
	if err != nil {
		t.Fatalf("openReplStream: %v", err)
	}
	defer stream.Close()
	got, _ := io.ReadAll(stream)
	if !bytes.Equal(got, body) {
		t.Errorf("body mismatch: got %q, want %q", got, body)
	}
}

func TestEOFMarkerReaderUnexpectedEOF(t *testing.T) {
	t.Parallel()

	marker := []byte(strings.Repeat("z", rdbEOFMarkerLen))
	// Body without the trailing marker → reader should error rather
	// than silently return what it has.
	body := []byte("incomplete")
	r := newEOFMarkerReader(bufio.NewReader(bytes.NewReader(body)), marker)
	_, err := io.ReadAll(r)
	if err == nil {
		t.Fatal("expected error for missing EOF marker")
	}
	if !strings.Contains(err.Error(), "EOF marker") {
		t.Errorf("error = %q, want EOF marker mention", err.Error())
	}
}
