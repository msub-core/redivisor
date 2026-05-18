// Package redisx is the topology-aware Redis client wrapper redivisor
// uses everywhere it needs to talk to Redis.
//
// The wrapper exists so the rest of the codebase can stay agnostic of
// whether an instance is Standalone, Sentinel, or Cluster — all three
// satisfy the same small Client interface. M1 ships the Standalone
// implementation; Sentinel and Cluster return ErrTopologyNotSupported
// until M3 wires them up.
package redisx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/lee101570/redivisor/internal/inventory"
)

// silentRedisLogger satisfies go-redis's logger interface (a single
// Printf(ctx, format, args...) method) while emitting nothing. We swap
// in our own quiet logger at package init so the default — which dumps
// pool diagnostics straight to stderr — doesn't pollute CLI output.
// Structured logging will replace this once the obs package lands.
type silentRedisLogger struct{}

func (silentRedisLogger) Printf(_ context.Context, _ string, _ ...any) {}

func init() {
	goredis.SetLogger(silentRedisLogger{})
}

// ErrTopologyNotSupported is returned when callers try to connect to a
// topology whose redisx implementation has not landed yet.
var ErrTopologyNotSupported = errors.New("redisx: topology not supported in this build")

// Client is the topology-agnostic interface every implementation
// satisfies. The surface stays tight on purpose — every method here is
// either visible in the dashboard or used by the backup engine.
type Client interface {
	// Ping checks the connection. Returns the server reply ("PONG").
	Ping(ctx context.Context) (string, error)
	// Info returns the parsed INFO output. Passing no sections requests
	// the default ("all") section; otherwise sections are passed verbatim.
	Info(ctx context.Context, sections ...string) (map[string]string, error)
	// ConfigGet returns Redis CONFIG GET parameter values. The
	// argument is forwarded verbatim, so callers can pass globs like
	// "save".
	ConfigGet(ctx context.Context, param string) (map[string]string, error)
	// BgSave triggers an asynchronous RDB snapshot. Returns the server
	// status string (typically "Background saving started").
	BgSave(ctx context.Context) (string, error)
	// LastSave reports the timestamp of the last successful save.
	LastSave(ctx context.Context) (time.Time, error)
	// DumpRDB opens a streaming reader over the source's RDB snapshot,
	// delivered via the Redis replication handshake (PSYNC). No
	// filesystem access on either side is required. Callers MUST Close
	// the returned stream; closing it terminates the replication
	// connection and discards any commands the master may have started
	// streaming after the RDB body.
	DumpRDB(ctx context.Context) (RDBStream, error)

	// Scan walks the keyspace cooperatively (SCAN). Returns the page of
	// keys, the cursor to pass next (0 = end), and any error. match and
	// count map directly to SCAN's MATCH / COUNT options; pass "" / 0 to
	// rely on Redis defaults.
	Scan(ctx context.Context, cursor uint64, match string, count int64) (ScanPage, error)
	// KeyType returns the Redis type ("string","list","hash","set",
	// "zset","stream","none").
	KeyType(ctx context.Context, key string) (string, error)
	// KeyTTL returns the remaining TTL. A value <0 means "no expiry"
	// (Redis returns -1 for keys with no TTL, -2 for keys that don't
	// exist) — the wrapper preserves that semantics by returning -1
	// / -2 as a time.Duration of -time.Second / -2*time.Second so
	// callers can distinguish without an extra round trip.
	KeyTTL(ctx context.Context, key string) (time.Duration, error)
	// PreviewKey returns a small, human-readable summary of a key's
	// value plus its length. The kind argument is the value returned by
	// KeyType; PreviewKey trusts it (no extra TYPE round trip).
	// elementLimit bounds how many sub-elements / bytes are returned —
	// pass 0 for the implementation's default (~50 elements / 1 KB).
	PreviewKey(ctx context.Context, key, kind string, elementLimit int) (KeyPreview, error)

	// CommandStats fetches the parsed `INFO commandstats` section, one
	// CommandStat per non-zero command. Implementations skip the
	// `cmdstat_` prefix when populating Command, so callers can render
	// it verbatim.
	CommandStats(ctx context.Context) ([]CommandStat, error)
	// SlowLog returns the most recent slow-log entries (SLOWLOG GET).
	// count caps how many entries the server returns; 0 falls back to
	// the implementation's default (~50).
	SlowLog(ctx context.Context, count int64) ([]SlowLogEntry, error)

	// Close releases the underlying connections.
	Close() error
}

// CommandStat is one row from `INFO commandstats`.
type CommandStat struct {
	Command       string
	Calls         int64
	UsecTotal     int64
	UsecPerCall   float64
	RejectedCalls int64
	FailedCalls   int64
}

// SlowLogEntry mirrors one record from `SLOWLOG GET`. Time and
// Duration are wrapped in real Go types; the Command / Args split
// matches Redis's own ("first array element is the command, the rest
// are arguments").
type SlowLogEntry struct {
	ID         int64
	At         time.Time
	Duration   time.Duration
	Command    string
	Args       []string
	ClientAddr string
	ClientName string
}

// ScanPage is one cursor-paged window of a SCAN walk.
type ScanPage struct {
	Keys       []string
	NextCursor uint64
}

// KeyPreview is a one-shot snapshot suitable for showing in the
// dashboard. Length reports the underlying collection's size (or the
// string's byte length); Elements holds at most elementLimit items
// rendered as strings.
type KeyPreview struct {
	// Kind echoes the key type ("string","list",...). Lets the UI
	// pick a renderer without keeping a separate state field.
	Kind     string
	Length   int64
	Elements []KeyPreviewElement
	// Truncated reports whether Length > len(Elements) — i.e. the
	// preview omits some content.
	Truncated bool
}

// KeyPreviewElement is one rendered sub-element. Field is meaningful
// only for hash entries (the field name) and stream entries (the
// entry id); Score is meaningful only for sorted-set members. For
// plain list/set/string values both are empty.
type KeyPreviewElement struct {
	Field string  `json:"field,omitempty"`
	Value string  `json:"value"`
	Score float64 `json:"score,omitempty"`
}

// RDBStream is the body of an RDB snapshot delivered over the
// replication socket. Read returns the raw RDB bytes; Close terminates
// the connection.
type RDBStream interface {
	io.ReadCloser
	// Size reports the byte length of the body when the master delivered
	// it as a length-prefixed bulk string. Returns -1 when the master
	// used diskless EOF-marker framing — in that case the size is only
	// known once the stream finishes.
	Size() int64
}

// DialOptions tunes the connection. Zero values mean "use a sensible default".
type DialOptions struct {
	// DialTimeout caps how long a single TCP/TLS handshake may take.
	DialTimeout time.Duration
	// ReadTimeout caps how long a single read on a connection may take.
	ReadTimeout time.Duration
	// WriteTimeout caps how long a single write on a connection may take.
	WriteTimeout time.Duration
	// PoolSize is the maximum number of socket connections. 0 → go-redis default.
	PoolSize int
}

func (o DialOptions) defaulted() DialOptions {
	if o.DialTimeout == 0 {
		o.DialTimeout = 5 * time.Second
	}
	if o.ReadTimeout == 0 {
		o.ReadTimeout = 3 * time.Second
	}
	if o.WriteTimeout == 0 {
		o.WriteTimeout = 3 * time.Second
	}
	return o
}

// Connect dials the instance described by inst using the supplied creds.
// The returned Client is topology-specific; callers should always
// invoke Close on it.
func Connect(_ context.Context, inst inventory.Instance, creds inventory.Credentials, opts DialOptions) (Client, error) {
	opts = opts.defaulted()
	switch inst.Topology {
	case inventory.TopologyStandalone:
		cfg, ok := inst.Config.(inventory.StandaloneConfig)
		if !ok {
			return nil, fmt.Errorf("redisx: standalone instance has %T config", inst.Config)
		}
		return newStandalone(cfg, creds, opts), nil

	case inventory.TopologySentinel, inventory.TopologyCluster:
		return nil, fmt.Errorf("%w: %s", ErrTopologyNotSupported, inst.Topology)

	default:
		return nil, fmt.Errorf("redisx: unknown topology %q", inst.Topology)
	}
}

// standaloneClient wraps a single-node *goredis.Client. The replication
// connection used by DumpRDB is opened separately (raw net.Conn) so we
// keep enough connection metadata to dial it.
type standaloneClient struct {
	rdb      *goredis.Client
	addr     string
	username string
	password string
	dialOpts DialOptions
}

func newStandalone(cfg inventory.StandaloneConfig, creds inventory.Credentials, opts DialOptions) *standaloneClient {
	return &standaloneClient{
		rdb: goredis.NewClient(&goredis.Options{
			Addr:         cfg.Addr,
			DB:           cfg.DB,
			Username:     creds.Username,
			Password:     creds.Password,
			DialTimeout:  opts.DialTimeout,
			ReadTimeout:  opts.ReadTimeout,
			WriteTimeout: opts.WriteTimeout,
			PoolSize:     opts.PoolSize,
		}),
		addr:     cfg.Addr,
		username: creds.Username,
		password: creds.Password,
		dialOpts: opts,
	}
}

func (c *standaloneClient) Ping(ctx context.Context) (string, error) {
	return c.rdb.Ping(ctx).Result()
}

func (c *standaloneClient) Info(ctx context.Context, sections ...string) (map[string]string, error) {
	res, err := c.rdb.Info(ctx, sections...).Result()
	if err != nil {
		return nil, err
	}
	return parseInfo(res), nil
}

func (c *standaloneClient) ConfigGet(ctx context.Context, param string) (map[string]string, error) {
	pairs, err := c.rdb.ConfigGet(ctx, param).Result()
	if err != nil {
		return nil, err
	}
	// go-redis already returns CONFIG GET as a map[string]string, so
	// this method exists mostly to satisfy the topology-agnostic Client.
	return pairs, nil
}

func (c *standaloneClient) BgSave(ctx context.Context) (string, error) {
	return c.rdb.BgSave(ctx).Result()
}

func (c *standaloneClient) LastSave(ctx context.Context) (time.Time, error) {
	secs, err := c.rdb.LastSave(ctx).Result()
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(secs, 0), nil
}

func (c *standaloneClient) DumpRDB(ctx context.Context) (RDBStream, error) {
	return openReplStream(ctx, c.addr, c.username, c.password, c.dialOpts)
}

func (c *standaloneClient) Scan(ctx context.Context, cursor uint64, match string, count int64) (ScanPage, error) {
	keys, next, err := c.rdb.Scan(ctx, cursor, match, count).Result()
	if err != nil {
		return ScanPage{}, err
	}
	return ScanPage{Keys: keys, NextCursor: next}, nil
}

func (c *standaloneClient) KeyType(ctx context.Context, key string) (string, error) {
	return c.rdb.Type(ctx, key).Result()
}

func (c *standaloneClient) KeyTTL(ctx context.Context, key string) (time.Duration, error) {
	d, err := c.rdb.TTL(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	return d, nil
}

// defaultPreviewLimit caps how many sub-elements PreviewKey returns
// when the caller passes 0. Picked so a JSON page render stays small
// (~few KB) for the worst case (hashes with long string values).
const defaultPreviewLimit = 50

// previewStringMaxBytes caps the byte length of a single rendered
// element. Anything longer is truncated with an ellipsis so a single
// 10 MB value can't drag a page render down.
const previewStringMaxBytes = 1024

func (c *standaloneClient) PreviewKey(ctx context.Context, key, kind string, elementLimit int) (KeyPreview, error) {
	if elementLimit <= 0 {
		elementLimit = defaultPreviewLimit
	}
	switch kind {
	case "string":
		val, err := c.rdb.Get(ctx, key).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		return KeyPreview{
			Kind:      "string",
			Length:    int64(len(val)),
			Elements:  []KeyPreviewElement{{Value: clipString(val, previewStringMaxBytes)}},
			Truncated: int64(len(val)) > int64(previewStringMaxBytes),
		}, nil

	case "list":
		length, err := c.rdb.LLen(ctx, key).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		stop := int64(elementLimit) - 1
		if stop >= length {
			stop = length - 1
		}
		var items []string
		if length > 0 {
			items, err = c.rdb.LRange(ctx, key, 0, stop).Result()
			if err != nil {
				return KeyPreview{}, err
			}
		}
		els := make([]KeyPreviewElement, 0, len(items))
		for _, v := range items {
			els = append(els, KeyPreviewElement{Value: clipString(v, previewStringMaxBytes)})
		}
		return KeyPreview{Kind: "list", Length: length, Elements: els, Truncated: length > int64(len(els))}, nil

	case "hash":
		length, err := c.rdb.HLen(ctx, key).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		// HSCAN one shot with COUNT=elementLimit. Redis may return more
		// or fewer than COUNT — we clamp afterwards.
		fieldsAndValues, _, err := c.rdb.HScan(ctx, key, 0, "", int64(elementLimit)).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		els := make([]KeyPreviewElement, 0, len(fieldsAndValues)/2)
		for i := 0; i+1 < len(fieldsAndValues) && len(els) < elementLimit; i += 2 {
			els = append(els, KeyPreviewElement{
				Field: clipString(fieldsAndValues[i], previewStringMaxBytes),
				Value: clipString(fieldsAndValues[i+1], previewStringMaxBytes),
			})
		}
		return KeyPreview{Kind: "hash", Length: length, Elements: els, Truncated: length > int64(len(els))}, nil

	case "set":
		length, err := c.rdb.SCard(ctx, key).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		members, _, err := c.rdb.SScan(ctx, key, 0, "", int64(elementLimit)).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		if len(members) > elementLimit {
			members = members[:elementLimit]
		}
		els := make([]KeyPreviewElement, 0, len(members))
		for _, v := range members {
			els = append(els, KeyPreviewElement{Value: clipString(v, previewStringMaxBytes)})
		}
		return KeyPreview{Kind: "set", Length: length, Elements: els, Truncated: length > int64(len(els))}, nil

	case "zset":
		length, err := c.rdb.ZCard(ctx, key).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		stop := int64(elementLimit) - 1
		if stop >= length {
			stop = length - 1
		}
		var members []goredis.Z
		if length > 0 {
			members, err = c.rdb.ZRangeWithScores(ctx, key, 0, stop).Result()
			if err != nil {
				return KeyPreview{}, err
			}
		}
		els := make([]KeyPreviewElement, 0, len(members))
		for _, m := range members {
			els = append(els, KeyPreviewElement{
				Value: clipString(fmt.Sprintf("%v", m.Member), previewStringMaxBytes),
				Score: m.Score,
			})
		}
		return KeyPreview{Kind: "zset", Length: length, Elements: els, Truncated: length > int64(len(els))}, nil

	case "stream":
		length, err := c.rdb.XLen(ctx, key).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		entries, err := c.rdb.XRangeN(ctx, key, "-", "+", int64(elementLimit)).Result()
		if err != nil {
			return KeyPreview{}, err
		}
		els := make([]KeyPreviewElement, 0, len(entries))
		for _, e := range entries {
			// Render the field/value map compactly so the dashboard
			// renderer doesn't need stream-specific support yet.
			var sb strings.Builder
			first := true
			for k, v := range e.Values {
				if !first {
					sb.WriteString(", ")
				}
				first = false
				sb.WriteString(k)
				sb.WriteString("=")
				sb.WriteString(fmt.Sprintf("%v", v))
			}
			els = append(els, KeyPreviewElement{
				Field: e.ID,
				Value: clipString(sb.String(), previewStringMaxBytes),
			})
		}
		return KeyPreview{Kind: "stream", Length: length, Elements: els, Truncated: length > int64(len(els))}, nil

	case "none", "":
		// Key vanished between TYPE and PreviewKey — surface it as a
		// caller-visible state rather than an opaque error.
		return KeyPreview{Kind: "none"}, nil

	default:
		return KeyPreview{}, fmt.Errorf("redisx: unsupported key type %q", kind)
	}
}

// clipString truncates s at maxBytes and appends an ellipsis marker
// when truncation happened. We measure in bytes, not runes, so the
// cap matches the wire-level cost of including the value in a JSON
// response — UTF-8 boundaries are honoured by truncating to the
// nearest valid prefix.
func clipString(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	// Walk back to the start of the previous rune so we don't emit
	// half a code point.
	cut := maxBytes
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return s[:cut] + "…"
}

// defaultSlowLogCount caps how many entries SlowLog asks for when the
// caller passes 0. The dashboard surface shows a paged table, so a
// modest cap keeps the round-trip predictable on busy servers.
const defaultSlowLogCount int64 = 50

func (c *standaloneClient) CommandStats(ctx context.Context) ([]CommandStat, error) {
	raw, err := c.rdb.Info(ctx, "commandstats").Result()
	if err != nil {
		return nil, err
	}
	return parseCommandStats(raw), nil
}

func (c *standaloneClient) SlowLog(ctx context.Context, count int64) ([]SlowLogEntry, error) {
	if count <= 0 {
		count = defaultSlowLogCount
	}
	entries, err := c.rdb.SlowLogGet(ctx, count).Result()
	if err != nil {
		return nil, err
	}
	out := make([]SlowLogEntry, 0, len(entries))
	for _, e := range entries {
		cmd := ""
		var args []string
		if len(e.Args) > 0 {
			cmd = e.Args[0]
			if len(e.Args) > 1 {
				args = append(args, e.Args[1:]...)
			}
		}
		out = append(out, SlowLogEntry{
			ID:         e.ID,
			At:         e.Time,
			Duration:   e.Duration,
			Command:    cmd,
			Args:       args,
			ClientAddr: e.ClientAddr,
			ClientName: e.ClientName,
		})
	}
	return out, nil
}

func (c *standaloneClient) Close() error { return c.rdb.Close() }

// parseCommandStats turns the INFO commandstats text payload into
// CommandStat rows. Each line looks like:
//
//	cmdstat_get:calls=1234,usec=5678,usec_per_call=4.61,rejected_calls=0,failed_calls=0
//
// Lines without the `cmdstat_` prefix (section headers, blanks) are
// ignored. Malformed pairs are silently skipped so a single bad row
// doesn't poison the entire response.
func parseCommandStats(raw string) []CommandStat {
	out := make([]CommandStat, 0, 32)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(line, "cmdstat_") {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			continue
		}
		cmd := strings.TrimPrefix(line[:colon], "cmdstat_")
		stat := CommandStat{Command: cmd}
		for _, kv := range strings.Split(line[colon+1:], ",") {
			eq := strings.IndexByte(kv, '=')
			if eq < 0 {
				continue
			}
			k, v := kv[:eq], kv[eq+1:]
			switch k {
			case "calls":
				stat.Calls = parseInt64(v)
			case "usec":
				stat.UsecTotal = parseInt64(v)
			case "usec_per_call":
				stat.UsecPerCall = parseFloat64(v)
			case "rejected_calls":
				stat.RejectedCalls = parseInt64(v)
			case "failed_calls":
				stat.FailedCalls = parseInt64(v)
			}
		}
		if stat.Calls > 0 {
			out = append(out, stat)
		}
	}
	return out
}

func parseInt64(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func parseFloat64(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

// parseInfo turns the colon-separated INFO format into a flat map.
// Section headers (lines starting with "# ") and blank lines are
// dropped; duplicate keys keep the later value, which matches the
// behaviour of redis-cli.
func parseInfo(raw string) map[string]string {
	out := make(map[string]string, 64)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		out[line[:idx]] = line[idx+1:]
	}
	return out
}
