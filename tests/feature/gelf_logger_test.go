package feature_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"reflect"
	"testing"
	"time"

	gelf "github.com/shadowbane/laravel-go-gelf-logger"
	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestGELFLoggerDisabledByDefaultInTests(t *testing.T) {
	client := tests.New(t)

	svc := gelf.From(client.Context())
	if svc == nil {
		t.Fatal("expected gelf service to be registered")
	}
	if svc.Enabled() {
		t.Fatal("expected gelf logger to be disabled by default in tests")
	}

	client.Command("gelf:send-test-exception").
		AssertSuccessful().
		AssertErrorOutputContains("disabled")
}

func TestGELFLoggerSendsTestExceptionOverTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	if tcpLn, ok := ln.(*net.TCPListener); ok {
		if err := tcpLn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatalf("failed to set listener deadline: %v", err)
		}
	}

	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("failed to split listener address: %v", err)
	}

	received := make(chan []byte, 1)
	errCh := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer conn.Close()

		if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			errCh <- err
			return
		}

		frame, err := bufio.NewReader(conn).ReadBytes('\x00')
		if err != nil {
			errCh <- err
			return
		}
		received <- bytes.TrimSuffix(frame, []byte{0})
	}()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_NAME":                  "DB Dumper",
		"GELF_LOGGER_ENABLED":       "true",
		"GELF_LOGGER_HOST":          host,
		"GELF_LOGGER_PORT":          port,
		"GELF_LOGGER_TRANSPORT":     "tcp",
		"GELF_LOGGER_LEVEL":         "warning",
		"GELF_LOGGER_TAGS":          "mysql-dumper",
		"GELF_LOGGER_BUFFER":        "true",
		"GELF_LOGGER_ERROR_CHANNEL": "false",
	}))

	svc := gelf.From(client.Context())
	if svc == nil || !svc.Enabled() {
		t.Fatal("expected gelf service to be registered and enabled")
	}
	t.Cleanup(func() { _ = svc.Close() })

	client.Command("gelf:send-test-exception").
		AssertSuccessful().
		AssertErrorOutputContains("Test exception sent to GELF logger successfully.")

	var raw []byte
	select {
	case raw = <-received:
	case err := <-errCh:
		t.Fatalf("TCP server error: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for GELF payload over TCP")
	}

	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("failed to unmarshal GELF payload %q: %v", raw, err)
	}

	if got := payload["version"]; got != "1.1" {
		t.Fatalf("payload version = %v, want %q", got, "1.1")
	}
	if got := payload["_service"]; got != "DB Dumper" {
		t.Fatalf("payload _service = %v, want %q", got, "DB Dumper")
	}
	if got := payload["_exception_class"]; got != "*gelf.TestError" {
		t.Fatalf("payload _exception_class = %v, want %q", got, "*gelf.TestError")
	}

	tagsRaw, ok := payload["_tags"].(string)
	if !ok {
		t.Fatalf("payload _tags = %T (%v), want string", payload["_tags"], payload["_tags"])
	}
	var tags []string
	if err := json.Unmarshal([]byte(tagsRaw), &tags); err != nil {
		t.Fatalf("failed to unmarshal _tags %q: %v", tagsRaw, err)
	}
	wantTags := []string{"glfapp", "mysql-dumper"}
	if !reflect.DeepEqual(tags, wantTags) {
		t.Fatalf("_tags = %v, want %v", tags, wantTags)
	}
}
