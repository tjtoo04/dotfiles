package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func openEvents(t *testing.T, ts *httptest.Server, headers map[string]string) <-chan changeEvent {
	t.Helper()
	req, err := http.NewRequest("GET", ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("events request: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		t.Fatalf("events status = %d", res.StatusCode)
	}
	t.Cleanup(func() { res.Body.Close() })
	out := make(chan changeEvent, 16)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var ev changeEvent
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev) == nil {
				out <- ev
			}
		}
	}()
	return out
}

func nextEvent(t *testing.T, ch <-chan changeEvent) changeEvent {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("event stream closed")
		}
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for an event")
	}
	return changeEvent{}
}

func TestEventsBroadcastChanges(t *testing.T) {
	_, ts := newTestServer(t, nil)
	events := openEvents(t, ts, nil)

	res := doReq(t, ts, "POST", "/api/uploads", strings.NewReader(createUploadBody("zero.txt", 0, false)),
		map[string]string{"Content-Type": "application/json", headerClientID: "c1"})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("zero upload status = %d", res.StatusCode)
	}
	ev := nextEvent(t, events)
	if ev.Action != actionUploaded || ev.Path != "zero.txt" || ev.Client != "c1" {
		t.Fatalf("zero upload event = %+v", ev)
	}

	up := createUpload(t, ts, "big.bin", 3, false)
	res = patchUpload(t, ts, up.ID, 0, strings.NewReader("abc"))
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("patch status = %d", res.StatusCode)
	}
	ev = nextEvent(t, events)
	if ev.Action != actionUploaded || ev.Path != "big.bin" {
		t.Fatalf("patch upload event = %+v", ev)
	}

	res = doReq(t, ts, "DELETE", "/api/files/zero.txt", nil, map[string]string{headerClientID: "c2"})
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", res.StatusCode)
	}
	ev = nextEvent(t, events)
	if ev.Action != actionDeleted || ev.Path != "zero.txt" || ev.Client != "c2" {
		t.Fatalf("delete event = %+v", ev)
	}

	res = doReq(t, ts, "POST", "/api/folders", strings.NewReader(`{"path":"newdir"}`),
		map[string]string{"Content-Type": "application/json", headerClientID: "c3"})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("folder status = %d", res.StatusCode)
	}
	ev = nextEvent(t, events)
	if ev.Action != actionCreated || ev.Path != "newdir" || ev.Client != "c3" {
		t.Fatalf("folder event = %+v", ev)
	}
}

func TestEventsRequireToken(t *testing.T) {
	_, ts := newTestServer(t, func(c *Config) { c.Token = "tok" })
	res := doReq(t, ts, "GET", "/api/events", nil, nil)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("events without token status = %d", res.StatusCode)
	}
	events := openEvents(t, ts, map[string]string{headerAuth: "tok"})
	res = doReq(t, ts, "POST", "/api/folders", strings.NewReader(`{"path":"authdir"}`),
		map[string]string{"Content-Type": "application/json", headerAuth: "tok"})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("folder status = %d", res.StatusCode)
	}
	ev := nextEvent(t, events)
	if ev.Action != actionCreated || ev.Path != "authdir" {
		t.Fatalf("folder event = %+v", ev)
	}
}
