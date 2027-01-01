package library

import (
	"carryondrive/internal/wiki"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

type Connection struct {
	AppUpdate   *AppUpdateNotice
	State       string
	Unavailable []string
}
type connectionControl struct {
	view        Connection
	ctx         context.Context
	cancel      context.CancelFunc
	probing     bool
	last        time.Time
	retry       time.Time
	attempt     int
	waiting     string
	interrupted string
	probe       func(context.Context, string) error
}

var errOffline = errors.New("Deze bron is nu offline.")

func (w *Kiwix) configure(mode string) {
	n := &w.network
	if n.cancel != nil {
		n.cancel()
	}
	*n = connectionControl{view: Connection{State: "unset", Unavailable: []string{}}, probe: probeSource}
	if mode == "offline" {
		n.view.State = "manual"
	}
	if mode == "auto" {
		n.ctx, n.cancel = context.WithCancel(context.Background())
		n.view.State = "checking"
	}
}
func (w *Kiwix) SaveSettings(p Preferences) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	previous := w.l.Preferences().Connection
	if err := w.l.SavePreferences(p); err != nil {
		return err
	}
	if previous != p.Connection {
		w.configure(p.Connection)
	}
	if p.DisableAppUpdateChecks && w.appUpdateCancel != nil {
		w.appUpdateCancel()
	}
	w.startAppUpdateCheck()
	return nil
}
func (w *Kiwix) allowed(source string) bool {
	n := &w.network
	return source == "" || n.ctx != nil && n.ctx.Err() == nil && n.view.State != "offline" && !slices.Contains(n.view.Unavailable, source)
}
func provider(b wiki.Book) string {
	if b.Purpose == "ai-file" {
		if strings.HasPrefix(b.SourceURL, "https://github.com/") {
			return "GitHub"
		}
		if strings.HasPrefix(b.SourceURL, "https://huggingface.co/") {
			return "Hugging Face"
		}
	}
	if b.Format == "TXT" || b.Category == "maps" && b.Format == "GZ" {
		return ""
	}
	if b.Format != "" {
		return b.Publisher
	}
	return "Kiwix"
}

// Link the lifetime of an external operation to both its caller and the drive preference.
func (w *Kiwix) onlineContext(parent context.Context, source string) (context.Context, func(), error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.allowed(source) {
		return nil, nil, errOffline
	}
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(w.network.ctx, cancel)
	return ctx, func() { stop(); cancel() }, nil
}
func probeSource(ctx context.Context, source string) error {
	address := "https://opds.library.kiwix.org/catalog/v2/entries?count=1"
	if source == "OpenStax" {
		address = "https://openstax.org/apps/cms/api/v2/pages/?type=books.Book&limit=1"
	}
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return validateProbe(source, res)
}
func validateProbe(source string, res *http.Response) error {
	if res.StatusCode != 200 {
		return errors.New("unexpected status")
	}
	body := io.LimitReader(res.Body, 128<<10)
	if source == "Kiwix" {
		var feed struct {
			XMLName xml.Name `xml:"feed"`
			Entries []struct {
				ID string `xml:"id"`
			} `xml:"entry"`
		}
		if xml.NewDecoder(body).Decode(&feed) == nil && len(feed.Entries) > 0 && feed.Entries[0].ID != "" {
			return nil
		}
	} else {
		var result struct {
			Items []struct {
				ID int `json:"id"`
			} `json:"items"`
		}
		if json.NewDecoder(body).Decode(&result) == nil && len(result.Items) > 0 && result.Items[0].ID > 0 {
			return nil
		}
	}
	return errors.New("unexpected response")
}
func transportFailure(e error) bool {
	var ne net.Error
	return errors.As(e, &ne) || errors.Is(e, io.ErrUnexpectedEOF)
}

// Probes only run on demand or while an automatically suspended task is waiting.
func (w *Kiwix) Connection(check bool) Connection {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := &w.network
	if n.ctx != nil && w.state.Writable && w.l.writer() != nil {
		n.cancel()
		n.waiting = ""
		return Connection{State: "offline", Unavailable: []string{}}
	}
	if n.ctx != nil && !w.closing && !n.probing && (n.last.IsZero() || check && time.Since(n.last) > 3*time.Second || !n.retry.IsZero() && time.Now().After(n.retry)) {
		n.probing = true
		ctx, probe := n.ctx, n.probe
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			answers := make(chan error, 1)
			go func() { answers <- probe(ctx, "Kiwix") }()
			other := probe(ctx, "OpenStax")
			first := <-answers
			w.mu.Lock()
			defer w.mu.Unlock()
			if ctx.Err() != nil || w.closing {
				return
			}
			n.probing = false
			n.last = time.Now()
			n.view = Connection{State: "online", Unavailable: []string{}}
			if first != nil {
				n.view.Unavailable = append(n.view.Unavailable, "Kiwix")
			}
			if other != nil {
				n.view.Unavailable = append(n.view.Unavailable, "OpenStax")
			}
			if len(n.view.Unavailable) > 0 {
				n.view.State = "limited"
			}
			if transportFailure(first) && transportFailure(other) {
				n.view.State = "offline"
				if w.stop != nil && w.state.Job.Status == "downloading" && len(w.state.Queue) > 0 && w.state.Queue[0].ID == w.state.Job.ID && provider(w.state.Queue[0]) != "" {
					n.interrupted = w.state.Job.ID
					w.stop()
				}
			}
			w.afterCheck()
		}()
	}
	view := n.view
	view.AppUpdate = w.appUpdateNotice()
	return view
}
func (w *Kiwix) afterCheck() {
	w.startAppUpdateCheck()
	if w.startupCheck && !w.closing && w.allowed("GitHub") {
		w.startupCheck = false
		ctx, cancel := context.WithTimeout(w.network.ctx, 90*time.Second)
		w.wg.Add(1)
		go func() { defer w.wg.Done(); defer cancel(); _ = w.checkUpdates(ctx, true) }()
	}
	n := &w.network
	n.retry = time.Time{}
	if n.waiting == "" || len(w.state.Queue) == 0 || w.state.Queue[0].ID != n.waiting || w.stop != nil {
		return
	}
	head := w.state.Queue[0]
	if w.l.writer() != nil || w.available() < workspace {
		n.waiting = ""
		return
	}
	if w.allowed(provider(head)) && n.attempt > 0 {
		n.waiting = ""
		_ = w.launch()
		return
	}
	// Allow reachable sources to proceed when one provider is down.
	if !w.allowed(provider(head)) {
		for i, b := range w.state.Queue {
			if w.allowed(provider(b)) {
				next := slices.Clone(w.state.Queue)
				copy(next[1:i+1], next[:i])
				next[0] = b
				if w.saveQueue(next) == nil {
					n.waiting = ""
					_ = w.launch()
				}
				return
			}
		}
	}
	delay := []time.Duration{15 * time.Second, time.Minute, 5 * time.Minute}[min(n.attempt, 2)]
	n.retry = time.Now().Add(delay)
	n.attempt++
}
