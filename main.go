// The preview-test app: one page that says which commit runs, so that a
// preview of a pull request is easy to tell from another.
package main

import (
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"time"
)

// message is what a pull request changes to see its change in the preview.
const message = "Hello from the main branch."

func main() {
	started := time.Now()
	http.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		who := r.Header.Get("X-Auth-Request-Email")
		if who == "" {
			who = "nobody"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8"><title>preview-test</title>
<style>body{font:18px/1.6 system-ui;margin:4rem auto;max-width:40rem;padding:0 1rem}code{font-size:.85em}</style>
<h1>%s</h1><p>Commit <code>%s</code></p><p>Signed in as %s</p><p>Running since %s</p></html>
`, html.EscapeString(message), html.EscapeString(os.Getenv("COMMIT")), html.EscapeString(who), started.UTC().Format(time.RFC3339))
	})
	log.Println("listening on :8080, commit", os.Getenv("COMMIT"))
	log.Fatal(http.ListenAndServe(":8080", nil))
}
// push one
// push two
