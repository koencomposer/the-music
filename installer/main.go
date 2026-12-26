// The Music installer: finds the Reborn speakers in this home network and puts
// The Music on the one you pick, or puts the original Reborn back.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed speaker.bin
var musicBin []byte

//go:embed build.txt
var buildFile string

// musicBuild is the build stamp inside speaker.bin.
var musicBuild = strings.TrimSpace(buildFile)

// The Music is made from this Reborn release and goes only onto a speaker that
// runs it, so nothing is ever turned back or mixed up.
const (
	base        = "v1.23.0"
	originalURL = "https://github.com/JRpersonal/streborn/releases/download/v1.23.0/streborn-armv7l"
	originalSum = "a90abf4f7d6aedc30945259094121fbaef7e7f616e0cbbf1f7fe7473cd980fcf"
	mark        = "<title>The Music</title>"
)

type speaker struct {
	URL, IP, Name, Model, Version, Build, Engine string
	Music                                        bool
}

// Speakers are reached directly, never through a proxy.
var lan = &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 1500 * time.Millisecond}).DialContext, DisableKeepAlives: true}}

func get(c *http.Client, url string, wait time.Duration) ([]byte, error) {
	cc := *c
	cc.Timeout = wait
	r, err := cc.Get(url)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, errors.New(r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, 30<<20))
}

// look asks one address whether a Reborn speaker answers there.
func look(url string) *speaker {
	b, err := get(lan, url+"/api/agent/version", 4*time.Second)
	if err != nil {
		return nil
	}
	var v map[string]any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	s := func(k string) string { x, _ := v[k].(string); return x }
	if s("version") == "" {
		return nil
	}
	p := &speaker{URL: url, Name: s("friendlyName"), Model: s("model"), Version: s("version"), Build: s("build"), Engine: s("goLibrespot")}
	page, _ := get(lan, url+"/", 6*time.Second)
	p.Music = bytes.Contains(page, []byte(mark))
	return p
}

func homeAddresses() (out []string) {
	addrs, _ := net.InterfaceAddrs()
	seen := map[string]bool{}
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
			continue
		}
		ip := n.IP.To4()
		for i := 1; i < 255; i++ {
			if s := fmt.Sprintf("%d.%d.%d.%d", ip[0], ip[1], ip[2], i); !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return
}

func find(ips []string) (out []*speaker) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	room := make(chan struct{}, 96)
	for _, ip := range ips {
		wg.Add(1)
		go func() {
			defer wg.Done()
			room <- struct{}{}
			defer func() { <-room }()
			for _, port := range []string{"17008", "8888"} {
				if p := look("http://" + ip + ":" + port); p != nil {
					p.IP = ip
					if p.Name == "" {
						p.Name = ip
					}
					mu.Lock()
					out = append(out, p)
					mu.Unlock()
					return
				}
			}
		}()
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return
}

type meter struct {
	r     io.Reader
	n, of int64
	shown int64
}

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.r.Read(p)
	m.n += int64(n)
	if pc := m.n * 100 / m.of; pc != m.shown {
		m.shown = pc
		fmt.Printf("\r  Sending: %d%% ", pc)
	}
	return n, err
}

// send hands the program to the speaker's own update route, which checks it
// before it writes anything, and then waits until the speaker is back.
func send(p *speaker, bin []byte, want bool, patience, pause time.Duration) error {
	req, err := http.NewRequest("POST", p.URL+"/api/agent/update", &meter{r: bytes.NewReader(bin), of: int64(len(bin)), shown: -1})
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(bin))
	req.Header.Set("Content-Type", "application/octet-stream")
	c := *lan
	c.Timeout = 10 * time.Minute
	r, err := c.Do(req)
	if err == nil {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 2000))
		r.Body.Close()
		if r.StatusCode != 200 {
			return fmt.Errorf("the speaker said no: %s %s", r.Status, strings.TrimSpace(string(b)))
		}
	} // a connection lost right at the end can still mean it worked: the check below decides
	lost, sent := err, time.Now()
	fmt.Print("\n  The speaker restarts now. This takes a few minutes. Keep it plugged in.\n  ")
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(pause) {
		fmt.Print(".")
		q := look(p.URL)
		if q != nil && lost != nil && q.Build == p.Build && time.Since(sent) > patience/5 {
			break // the upload broke off and the speaker simply carries on as it was
		}
		if q != nil && q.Music == want && q.Build != p.Build {
			fmt.Println()
			*p = speaker{q.URL, p.IP, p.Name, p.Model, q.Version, q.Build, q.Engine, q.Music}
			return nil
		}
	}
	fmt.Println()
	if lost != nil {
		return fmt.Errorf("the connection was lost: %v", lost)
	}
	return errors.New("the speaker did not come back in time")
}

func original() ([]byte, error) {
	fmt.Println("  Getting the original Reborn program...")
	b, err := get(http.DefaultClient, originalURL, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	if s := sha256.Sum256(b); hex.EncodeToString(s[:]) != originalSum {
		return nil, errors.New("the download is not the file it should be, so nothing was changed")
	}
	return b, nil
}

// refusal says in plain words why The Music does not go onto this speaker.
func refusal(p *speaker) string {
	if p.Version == base {
		return ""
	}
	return fmt.Sprintf("%s runs Reborn %s, and this version of The Music is made for %s.\nNothing was changed. Tell Claude: \"my speaker runs %s\".", p.Name, p.Version, base, p.Version)
}

// put installs on one speaker and tells how it went.
func put(p *speaker, bin []byte, want bool) bool {
	if err := send(p, bin, want, 8*time.Minute, 4*time.Second); err != nil {
		fmt.Println("\n  That did not work:", err)
		fmt.Println("  Unplug the speaker for 10 seconds, plug it in, wait 3 minutes and start this program again.")
		return false
	}
	fmt.Printf("\n  Done! Open this address on your phone or laptop:\n\n      %s\n", p.URL)
	if p.Engine != "present" {
		fmt.Println("\n  Radio works. For Spotify: open the address above, tap the settings line at the bottom,\n  then More, Software update, Install the Spotify engine.")
	}
	open(p.URL)
	return true
}

func open(url string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		exec.Command("open", url).Start()
	}
}

func main() {
	in := bufio.NewReader(os.Stdin)
	ask := func(q string) string {
		fmt.Print(q)
		s, err := in.ReadString('\n')
		if err != nil && s == "" {
			os.Exit(0)
		}
		return strings.ToLower(strings.TrimSpace(s))
	}
	fmt.Print("THE MUSIC\nBased on STR (SoundTouch Reborn), Copyright 2026 Jens Roggenfelder (JRpersonal)\nhttps://github.com/JRpersonal/streborn (Apache License 2.0). Modified. Not made by or with Bose.\n")
	ips := os.Args[1:]
	for {
		look := ips
		if len(look) == 0 {
			look = homeAddresses()
		}
		fmt.Print("\nLooking for your speakers...\n\n")
		all := find(look)
		if len(all) == 0 {
			fmt.Print("No speaker with Reborn found.\nCheck that this laptop is on the same wifi and that the speaker is plugged in.\n\n")
			ask("Press Enter to look again, or close this window. ")
			continue
		}
		var due []*speaker // these can get this version of The Music
		for i, p := range all {
			has := "Reborn " + p.Version
			if p.Music && p.Build == musicBuild {
				has = "The Music, newest"
			} else {
				if p.Music {
					has = "The Music, older"
				}
				if refusal(p) == "" {
					due = append(due, p)
				}
			}
			fmt.Printf("  %d. %s  (%s, now: %s)\n", i+1, p.Name, p.Model, has)
		}
		if len(due) > 1 {
			fmt.Printf("  A. All %d speakers that can get the newest version\n", len(due))
		}
		answer := ask("\nType your choice and press Enter: ")
		if answer == "a" && len(due) > 1 {
			if ask("\nThe music stops and the speakers restart, one after the other. Your saved stations stay.\nType Y and press Enter to start: ") != "y" {
				continue
			}
			for _, p := range due {
				fmt.Printf("\n%s\n", p.Name)
				if !put(p, musicBin, true) {
					break // never go on to the next one after a problem
				}
			}
			ask("\nPress Enter to go on, or close this window. ")
			continue
		}
		n, err := strconv.Atoi(answer)
		if err != nil || n < 1 || n > len(all) {
			continue
		}
		p := all[n-1]
		bin, want := musicBin, true
		if p.Music {
			q := fmt.Sprintf("\n%s already has the newest version of The Music.\nType O to put the original Reborn back, or press Enter to go back: ", p.Name)
			if p.Build != musicBuild {
				q = fmt.Sprintf("\n%s has an older version of The Music.\nPress Enter to update it, or type O to put the original Reborn back: ", p.Name)
			}
			if a := ask(q); a == "o" {
				want = false
			} else if p.Build == musicBuild {
				continue
			}
		}
		if why := refusal(p); why != "" {
			fmt.Println("\n" + why)
			ask("\nPress Enter to go on. ")
			continue
		}
		if ask(fmt.Sprintf("\nThe music on %s stops and the speaker restarts. Your saved stations stay.\nType Y and press Enter to start: ", p.Name)) != "y" {
			continue
		}
		if !want {
			if bin, err = original(); err != nil {
				fmt.Println("\n  That did not work:", err)
				ask("\nPress Enter to go on. ")
				continue
			}
		}
		put(p, bin, want)
		ask("\nPress Enter to do another speaker, or close this window. ")
	}
}
