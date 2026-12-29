# Log

[![Test](https://github.com/taybart/log/actions/workflows/test.yaml/badge.svg)](https://github.com/taybart/log/actions/workflows/test.yaml) [![Go Reference](https://pkg.go.dev/badge/github.com/taybart/log.svg)](https://pkg.go.dev/github.com/taybart/log)

Simple level logging

### Levels

Levels can be:

1. TRACE
1. VERBOSE
1. DEBUG
1. INFO
1. WARN
1. ERROR
1. FATAL
1. NONE

### Usage

```go
package main

import (
  "os"
  "github.com/taybart/log"
)


// All levels
func main() {
  log.SetLevel(log.TRACE)
  log.SetTimeFmt("2006-01-02 15:04:05") // Default time format

  // output defaults to stdout
  log.SetOutput("./logfile.log") // set output file
  log.SetOutputWriter(os.Stdout) // can also be set with an io.Writer

  log.UseColors(true) // defaults to true

  amount := 1
  thingy := "thingy"

  log.Trace(amount, thingy) // alias for "ln" version
  log.Traceln(amount, thingy)
  log.Tracef("test %s", thingy)

  log.Verbose(amount, thingy) // alias for "ln" version
  log.Verboseln(amount, thingy)
  log.Verbosef("test %s", thingy)

  log.Debug(amount) // alias for "ln" version
  log.Debugln(amount)
  log.Debugf("test %s", thingy)

  log.Info(amount, thingy) // alias for "ln" version
  log.Infoln(amount, thingy)
  log.Infof("test %s", thingy)

  log.Warn(amount, thingy) // alias for "ln" version
  log.Warnln(amount, thingy)
  log.Warnf("test %s", thingy)

  log.Error(amount, thingy) // alias for "ln" version
  log.Errorln(amount, thingy)
  log.Errorf("test %s", thingy)
}
```

## Output plugins

A plugin can implement `io.Writer` and receive each formatted log message. This
writer adds a prefix before forwarding the message to the original output.

```go
package main

import (
	"io"

	"github.com/taybart/log"
)

type prefixWriter struct{ out io.Writer }

func (w prefixWriter) Write(p []byte) (int, error) {
	if _, err := io.WriteString(w.out, "[worker] "); err != nil {
		return 0, err
	}
	return w.out.Write(p)
}

func main() {
	log.SetOutputWriter(prefixWriter{log.Output})
	log.Info("ready")
}
```

Use `io.MultiWriter(log.Output, plugin)` to send the same message to both
destinations. Calling the logger inside `Write` would call the plugin again.

## HTTP logging

```go
package main

import (
  "fmt"

  "github.com/taybart/log"
)

type server struct {
  router *http.ServeMux
}

func (s *server) routes() {
  // Add logging to a route
  s.router.HandleFunc("/ping", log.Middleware(func(w http.ResponseWriter, r *http.Request) {
    fmt.Fprint(w, "pong")
  }))
}

func main() {
  srv := &http.Server{
    Handler:      s.router,
    Addr:         c.addr,
    WriteTimeout: 15 * time.Second,
    ReadTimeout:  15 * time.Second,
  }

  log.Infof("Serving at %s\n", c.addr)
  log.Fatal(srv.ListenAndServe())
}
```

`log.MiddlewareWith` adds request headers to each line, and can leave requests out:

```go
log.MiddlewareWith(log.MiddlewareOptions{
  Headers: []string{"User-Agent", "Referer"}, // ... GET /ping ua="curl/8.7.1" ref="-"
  Skip: func(r *http.Request, status int) bool { return status < 400 },
}, handler)
```

## Templates

```go
package main

import (
	"bytes"
	"text/template"

	"github.com/taybart/log"
)

type Block struct {
	Text string
}

func main() {
	log.SetPlain()
	b := Block{Text: "hello world!"}
	tmpl := `{{green "~~~~~START~~~~~" }}
{{red .Text}}
{{ green "~~~~~~END~~~~~~" }}`

	t := template.Must(template.New("block").Funcs(log.TmplFuncs).Parse(tmpl))

	var buf bytes.Buffer
	t.Execute(&buf, b)
	log.Info(buf.String())
}
```

### Control via environment variables

```bash
LOG_NO_COLOR=true go run .
LOG_PLAIN=true go run .
LOG_LEVEL=verbose go run .
```
