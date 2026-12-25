package log

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// (before the tests w/ servers: their connections can still log after they end,
// and this replaces Output)
func TestMiddlewareWith(t *testing.T) {
	old := Output
	t.Cleanup(func() { Output = old })
	var buf bytes.Buffer
	Output = &buf

	h := MiddlewareWith(MiddlewareOptions{
		Headers: []string{"User-Agent", "Referer", "Host", "X-Id"},
		Skip:    func(r *http.Request, status int) bool { return status < 400 && r.URL.Path == "/skip" },
	}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("missing") != "" {
			w.WriteHeader(http.StatusNotFound)
		}
	})
	do := func(url string) string {
		buf.Reset()
		r := httptest.NewRequest("GET", url, nil)
		r.Header.Set("User-Agent", `bot" ref="fake`)
		r.Header.Add("X-Id", "a")
		r.Header.Add("X-Id", "b")
		h(httptest.NewRecorder(), r)
		return buf.String()
	}
	want := `GET /page ua="bot\" ref=\"fake" ref="-" host="example.com" x-id="a, b"`
	if got := do("/page"); !strings.Contains(got, want) {
		t.Errorf("got %q, want %q in it", got, want)
	}
	if got := do("/skip"); got != "" {
		t.Errorf("skipped request logged: %q", got)
	}
	if got := do("/skip?missing=1"); !strings.Contains(got, "[404]") {
		t.Errorf("got %q, want a 404", got)
	}
}

// The client must receive a flushed chunk before the handler returns.
func TestMiddlewareStreams(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(Middleware(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "first\n")
		w.(http.Flusher).Flush()
		<-release
		io.WriteString(w, "second\n")
	}))
	defer srv.Close()
	defer close(release)

	// read in a goroutine: with a buffering middleware even the headers
	// never arrive, so http.Get itself would block until the handler returns
	got := make(chan string, 1)
	go func() {
		res, err := http.Get(srv.URL)
		if err != nil {
			got <- "error: " + err.Error()
			return
		}
		defer res.Body.Close()
		line, _ := bufio.NewReader(res.Body).ReadString('\n')
		got <- line
	}()
	select {
	case line := <-got:
		if line != "first\n" {
			t.Fatalf("got %q, want %q", line, "first\n")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first chunk not received before handler returned; response is buffered")
	}
}

// A connection upgrade (as websockets do) must be able to hijack through Middleware.
func TestMiddlewareHijack(t *testing.T) {
	srv := httptest.NewServer(Middleware(func(w http.ResponseWriter, r *http.Request) {
		h, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "no hijacker", http.StatusInternalServerError)
			return
		}
		conn, rw, err := h.Hijack()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer conn.Close()
		rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: test\r\nConnection: Upgrade\r\n\r\nhello\n")
		rw.Flush()
	}))
	defer srv.Close()

	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	io.WriteString(conn, "GET / HTTP/1.1\r\nHost: x\r\nUpgrade: test\r\nConnection: Upgrade\r\n\r\n")

	br := bufio.NewReader(conn)
	res, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status %d, want 101", res.StatusCode)
	}
	line, err := br.ReadString('\n')
	if err != nil || line != "hello\n" {
		t.Fatalf("got %q, %v; want %q", line, err, "hello\n")
	}
}

func TestMiddlewareRecordsStatus(t *testing.T) {
	cases := []struct {
		name string
		h    http.HandlerFunc
		want int
	}{
		{"explicit", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) }, http.StatusTeapot},
		{"implicit write", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "x") }, http.StatusOK},
		{"first wins", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			w.WriteHeader(http.StatusOK)
		}, http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			sw := &statusWriter{ResponseWriter: rec}
			c.h(sw, httptest.NewRequest("GET", "/", nil))
			if sw.status != c.want {
				t.Fatalf("recorded %d, want %d", sw.status, c.want)
			}
			if rec.Code != c.want {
				t.Fatalf("passed through %d, want %d", rec.Code, c.want)
			}
		})
	}
}

type readerFrom struct {
	*httptest.ResponseRecorder
	used bool
}

func (w *readerFrom) ReadFrom(src io.Reader) (int64, error) {
	w.used = true
	return io.Copy(w.ResponseRecorder, src)
}

// Files are sent w/ the underlying writer's ReadFrom (sendfile).
func TestMiddlewareReadFrom(t *testing.T) {
	rec := &readerFrom{ResponseRecorder: httptest.NewRecorder()}
	Middleware(func(w http.ResponseWriter, r *http.Request) {
		w.(io.ReaderFrom).ReadFrom(io.LimitReader(strings.NewReader("file"), 4)) // (like net/http)
	})(rec, httptest.NewRequest("GET", "/", nil))
	if !rec.used || rec.Body.String() != "file" {
		t.Errorf("used %v, body %q", rec.used, rec.Body.String())
	}
}
