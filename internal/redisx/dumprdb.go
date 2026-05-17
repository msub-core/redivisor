package redisx

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// rdbEOFMarkerLen is the hex length of the diskless-replication EOF
// marker. Redis writes the marker on both sides of the RDB body when
// the receiver advertised REPLCONF capa eof.
const rdbEOFMarkerLen = 40

// rdbStream owns the replication socket for the duration of a dump and
// reads the RDB body off it. Closing it terminates the connection — any
// replication commands the master may have started streaming after the
// RDB are dropped on the floor.
type rdbStream struct {
	conn io.Closer
	body io.Reader
	size int64
}

func (r *rdbStream) Read(p []byte) (int, error) { return r.body.Read(p) }
func (r *rdbStream) Close() error               { return r.conn.Close() }
func (r *rdbStream) Size() int64                { return r.size }

// openReplStream dials addr and runs the PSYNC handshake. On success it
// returns a stream that yields exactly the RDB body — the caller still
// owns the socket via Close.
func openReplStream(ctx context.Context, addr, username, password string, opts DialOptions) (RDBStream, error) {
	d := net.Dialer{Timeout: opts.DialTimeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("redisx: dial %s: %w", addr, err)
	}
	// Either we hand `conn` to a returned stream (success) or we close
	// it on the error path.
	success := false
	defer func() {
		if !success {
			_ = conn.Close()
		}
	}()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))

	if err := runReplHandshake(rw, username, password); err != nil {
		return nil, err
	}

	// During disk-backed BGSAVE the master continues to send bare-LF
	// keepalives between +FULLRESYNC and the RDB header, so use the
	// keepalive-tolerant reader here too.
	header, err := readReplLine(rw.Reader)
	if err != nil {
		return nil, fmt.Errorf("redisx: read RDB header: %w", err)
	}
	body, size, err := openRDBBody(rw.Reader, header)
	if err != nil {
		return nil, err
	}

	// Once we're in body-streaming mode, the per-command deadline set
	// from ctx is no longer appropriate — a multi-GB sync can take
	// arbitrarily long. The caller's ctx still governs cancellation via
	// Close.
	_ = conn.SetDeadline(time.Time{})
	success = true
	return &rdbStream{conn: conn, body: body, size: size}, nil
}

// runReplHandshake performs AUTH (if creds present), REPLCONF
// listening-port 0, REPLCONF capa, and PSYNC ? -1 — leaving the reader
// positioned just before the RDB header line.
func runReplHandshake(rw *bufio.ReadWriter, username, password string) error {
	if password != "" {
		parts := []string{"AUTH", password}
		if username != "" {
			parts = []string{"AUTH", username, password}
		}
		if err := writeRESP(rw.Writer, parts); err != nil {
			return fmt.Errorf("redisx: write AUTH: %w", err)
		}
		if err := expectOK(rw, "AUTH"); err != nil {
			return err
		}
	}

	if err := writeRESP(rw.Writer, []string{"REPLCONF", "listening-port", "0"}); err != nil {
		return fmt.Errorf("redisx: write REPLCONF listening-port: %w", err)
	}
	if err := expectOK(rw, "REPLCONF listening-port"); err != nil {
		return err
	}

	// REPLCONF capa eof capa psync2 — opts into diskless EOF-marker
	// delivery and the modern PSYNC reply format. We do not require a
	// +OK here: older Redis versions reject unknown capabilities with
	// -ERR and we still fall through to a normal length-prefixed sync.
	if err := writeRESP(rw.Writer, []string{"REPLCONF", "capa", "eof", "capa", "psync2"}); err != nil {
		return fmt.Errorf("redisx: write REPLCONF capa: %w", err)
	}
	if err := rw.Flush(); err != nil {
		return fmt.Errorf("redisx: flush REPLCONF capa: %w", err)
	}
	capaReply, err := readLine(rw.Reader)
	if err != nil {
		return fmt.Errorf("redisx: read REPLCONF capa reply: %w", err)
	}

	if err := writeRESP(rw.Writer, []string{"PSYNC", "?", "-1"}); err != nil {
		return fmt.Errorf("redisx: write PSYNC: %w", err)
	}
	if err := rw.Flush(); err != nil {
		return fmt.Errorf("redisx: flush PSYNC: %w", err)
	}

	// Redis defers +FULLRESYNC for up to repl-diskless-sync-delay
	// seconds (5s by default) so additional replicas can attach and
	// share one diskless RDB. While waiting, the master sends bare-LF
	// "\n" keepalive bytes; we must skip them before parsing the real
	// reply line.
	line, err := readReplLine(rw.Reader)
	if err != nil {
		return fmt.Errorf("redisx: read PSYNC reply (capa reply was %q): %w", capaReply, err)
	}
	if !strings.HasPrefix(line, "+FULLRESYNC ") {
		follow, _ := readReplLine(rw.Reader)
		return fmt.Errorf(
			"redisx: expected +FULLRESYNC reply, got %q (capa reply was %q, next line %q)",
			line, capaReply, follow,
		)
	}
	return nil
}

// readReplLine reads one CRLF-terminated line from the replication
// socket, transparently skipping any leading bare-LF keepalive bytes.
// The master writes a single "\n" while a replica sits in
// WAIT_BGSAVE_START (diskless-delay window) or WAIT_BGSAVE_END (disk
// BGSAVE in progress) — those bytes are not part of any real reply.
func readReplLine(r *bufio.Reader) (string, error) {
	for {
		b, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if b == '\n' {
			continue
		}
		if err := r.UnreadByte(); err != nil {
			return "", err
		}
		return readLine(r)
	}
}

// openRDBBody interprets the RDB header line ("$<N>" or "$EOF:<40-hex>")
// and returns a reader scoped to exactly the body bytes.
func openRDBBody(r *bufio.Reader, header string) (io.Reader, int64, error) {
	if !strings.HasPrefix(header, "$") {
		return nil, 0, fmt.Errorf("redisx: expected bulk-string RDB header, got %q", header)
	}
	rest := strings.TrimPrefix(header, "$")
	if strings.HasPrefix(rest, "EOF:") {
		marker := strings.TrimPrefix(rest, "EOF:")
		if len(marker) != rdbEOFMarkerLen {
			return nil, 0, fmt.Errorf("redisx: malformed EOF marker length %d", len(marker))
		}
		return newEOFMarkerReader(r, []byte(marker)), -1, nil
	}
	n, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || n < 0 {
		return nil, 0, fmt.Errorf("redisx: invalid bulk length %q", rest)
	}
	return io.LimitReader(r, n), n, nil
}

// writeRESP encodes one command as a RESP array of bulk strings. We
// could lean on go-redis to do this, but the replication socket lives
// outside its connection pool — easier to keep the wire format local.
func writeRESP(w *bufio.Writer, parts []string) error {
	if _, err := fmt.Fprintf(w, "*%d\r\n", len(parts)); err != nil {
		return err
	}
	for _, p := range parts {
		if _, err := fmt.Fprintf(w, "$%d\r\n%s\r\n", len(p), p); err != nil {
			return err
		}
	}
	return nil
}

// readLine reads one CRLF-terminated line from the reader and strips
// the trailing CR/LF.
func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// expectOK flushes the writer and asserts the next reply line is "+OK".
// "-ERR …" replies are propagated verbatim (minus the leading byte).
func expectOK(rw *bufio.ReadWriter, ctx string) error {
	if err := rw.Flush(); err != nil {
		return fmt.Errorf("redisx: flush %s: %w", ctx, err)
	}
	line, err := readLine(rw.Reader)
	if err != nil {
		return fmt.Errorf("redisx: %s reply: %w", ctx, err)
	}
	if line == "+OK" {
		return nil
	}
	if strings.HasPrefix(line, "-") {
		return fmt.Errorf("redisx: %s: %s", ctx, strings.TrimPrefix(line, "-"))
	}
	return fmt.Errorf("redisx: %s: unexpected reply %q", ctx, line)
}

// eofMarkerReader streams the body of a diskless RDB sync. The master
// frames the body with a random 40-byte hex marker repeated before and
// after the payload; the prefix marker was already consumed by the
// header parser. This reader yields bytes up to (but not including)
// the trailing marker, then EOF.
type eofMarkerReader struct {
	src     *bufio.Reader
	marker  []byte
	pending []byte // bytes from src not yet emitted (held to detect marker)
	eof     bool
}

func newEOFMarkerReader(src *bufio.Reader, marker []byte) *eofMarkerReader {
	return &eofMarkerReader{src: src, marker: marker}
}

func (r *eofMarkerReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	// Refill pending until we either find the marker or hold more than
	// len(marker) bytes (so we can safely emit some). The check is
	// "<=" because if pending == len(marker), the entire pending buffer
	// could still be the marker — we can't emit yet.
	for !r.eof && len(r.pending) <= len(r.marker) {
		buf := make([]byte, 4096)
		n, err := r.src.Read(buf)
		if n > 0 {
			r.pending = append(r.pending, buf[:n]...)
			if idx := bytes.Index(r.pending, r.marker); idx >= 0 {
				r.pending = r.pending[:idx]
				r.eof = true
				break
			}
		}
		if err != nil {
			if err == io.EOF {
				return 0, fmt.Errorf("redisx: RDB stream ended before EOF marker")
			}
			return 0, fmt.Errorf("redisx: read RDB body: %w", err)
		}
	}

	emittable := len(r.pending) - len(r.marker)
	if r.eof {
		emittable = len(r.pending)
	}
	if emittable > len(p) {
		emittable = len(p)
	}
	copied := copy(p, r.pending[:emittable])
	r.pending = r.pending[copied:]
	if r.eof && len(r.pending) == 0 {
		return copied, io.EOF
	}
	return copied, nil
}
