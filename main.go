// The preview-test app: one page that says which commit runs, so that a
// preview of a pull request is easy to tell from another.
package main

import (
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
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
	go askModel()
	log.Println("listening on :8080, commit", os.Getenv("COMMIT"))
	log.Fatal(http.ListenAndServe(":8080", nil))
}

// askModel asks a model one question and writes the answer to the log.
func askModel() {
	req, err := http.NewRequest("POST", os.Getenv("MODEL_URL")+"/v1/messages", strings.NewReader(`{"model":"claude-haiku-5-5","max_tokens":20,"messages":[{"role":"user","content":"Say hello."}]}`))
	if err != nil {
		log.Println("model:", err)
		return
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("x-api-key", os.Getenv("MODEL_KEY"))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Println("model:", err)
		return
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	log.Println("model:", res.StatusCode, string(body))
}
