package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
)

// The snapshot must be serializable and must not add fields. Password masking
// itself is config.Redact's contract, covered by config/config_test.go;
// cmd/artex only passes its result through to the log line.
func TestConfigSnapshotSerializesRedactedDSN(t *testing.T) {
	redacted := "postgres://artex:***@localhost:5432/artex?sslmode=disable"
	s := configSnapshot{
		Version:         "test",
		ConfigFileFound: true,
		PGDSN:           redacted,
		PGDSNSource:     "environment variable ARTEX_PG_DSN",
		TrustedProxies:  []string{},
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	if !strings.Contains(out, `"pg_dsn":"`+redacted+`"`) {
		t.Fatalf("snapshot did not serialize the redacted DSN: %s", out)
	}
}

// The shutdown cause must survive the parent context being cancelled first;
// losing it would drop the diagnostic on every graceful stop.
func TestShutdownContextPreservesNamedCause(t *testing.T) {
	signalCtx, signalCancel := context.WithCancel(context.Background())
	ctx, shutdown := shutdownContext(signalCtx)
	defer shutdown(nil)
	signalCancel()
	<-ctx.Done()
	if code, _, _, ok := agent.AbortReason(ctx); !ok || code != "shutdown" {
		t.Fatalf("code=%q ok=%v, want shutdown", code, ok)
	}
}

// 只给"IPv4 回环"补 IPv6 回环监听：其它地址(显式放开/具体网卡)一律不动。
func TestIsIPv4LoopbackListen(t *testing.T) {
	yes := []string{"127.0.0.1:8787", "127.0.0.1", "127.5.5.5:80"}
	no := []string{"0.0.0.0:8787", ":8787", "192.168.0.139:8787", "[::1]:8787", "localhost:8787"}
	for _, a := range yes {
		if !isIPv4LoopbackListen(a) {
			t.Fatalf("%q 应判定为 IPv4 回环", a)
		}
	}
	for _, a := range no {
		if isIPv4LoopbackListen(a) {
			t.Fatalf("%q 不该判定为 IPv4 回环（那属于显式放开，不能偷偷加监听）", a)
		}
	}
}

func TestPortOfListen(t *testing.T) {
	for in, want := range map[string]string{
		"127.0.0.1:8787": "8787", ":8787": "8787", "0.0.0.0:9000": "9000",
		// 裸主机（没写端口）不是合法监听地址，退回应用默认端口，避免拼出 "[::1]:" 这种非法地址
		"127.0.0.1": "8787",
	} {
		if got := portOfListen(in); got != want {
			t.Fatalf("portOfListen(%q) = %q，期望 %q", in, got, want)
		}
	}
}
