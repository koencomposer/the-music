package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A pretend speaker: takes the program, is away for a moment, comes back.
func fake(t *testing.T, version string, status int) (*speaker, *[]byte) {
	var got []byte
	music, away := false, time.Time{}
	build := "old"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if time.Now().Before(away) {
			http.Error(w, "starting", 503)
			return
		}
		switch r.URL.Path {
		case "/api/agent/version":
			io.WriteString(w, `{"version":"`+version+`","build":"`+build+`","friendlyName":"Keuken","model":"SoundTouch 10","goLibrespot":"present"}`)
		case "/api/agent/update":
			if status == 1 { // the wifi drops halfway
				panic(http.ErrAbortHandler)
			}
			if status != 200 {
				io.Copy(io.Discard, r.Body)
				http.Error(w, "no room", status)
				return
			}
			got, _ = io.ReadAll(r.Body)
			if int64(len(got)) != r.ContentLength || r.Header.Get("Origin") != "" {
				t.Error("bad upload")
			}
			music, build, away = bytes.Equal(got, musicBin), "new", time.Now().Add(150*time.Millisecond)
			io.WriteString(w, `{"ok":true}`)
		default:
			if music {
				io.WriteString(w, mark)
			} else {
				io.WriteString(w, "<title>ST Reborn</title>")
			}
		}
	}))
	t.Cleanup(srv.Close)
	p := look(srv.URL)
	if p == nil || p.Name != "Keuken" || p.Music {
		t.Fatalf("not seen: %+v", p)
	}
	return p, &got
}

func TestInstall(t *testing.T) {
	p, got := fake(t, base, 200)
	if err := send(p, musicBin, true, 3*time.Second, 20*time.Millisecond); err != nil || !p.Music || !bytes.Equal(*got, musicBin) {
		t.Fatal(err, p.Music)
	}
}
func TestRefusedAndSilent(t *testing.T) {
	p, _ := fake(t, base, 507)
	if err := send(p, musicBin, true, time.Second, 20*time.Millisecond); err == nil || !strings.Contains(err.Error(), "no room") {
		t.Fatal(err)
	}
	p, _ = fake(t, base, 1)
	began := time.Now()
	if err := send(p, musicBin, true, 5*time.Second, 20*time.Millisecond); err == nil || !strings.Contains(err.Error(), "lost") || time.Since(began) > 3*time.Second {
		t.Fatal(err, time.Since(began))
	}
	p, _ = fake(t, base, 200)
	if err := send(p, []byte("something else"), true, 500*time.Millisecond, 20*time.Millisecond); err == nil {
		t.Fatal("called it done without The Music on the speaker")
	}
}
func TestOtherVersion(t *testing.T) {
	p, _ := fake(t, "v1.24.0", 200)
	if refusal(p) == "" || refusal(&speaker{Version: base}) != "" {
		t.Fatal("version check")
	}
}
func TestOriginal(t *testing.T) {
	b, err := original()
	if err != nil {
		t.Skip("no internet: ", err)
	}
	if len(b) != 18612384 {
		t.Fatal(len(b))
	}
}
