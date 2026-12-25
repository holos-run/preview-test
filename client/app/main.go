package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"go.temporal.io/api/common/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
)

// sealed encrypts inputs and results before they leave the pod.
type sealed struct{ cipher.AEAD }

func (s sealed) Encode(in []*common.Payload) (out []*common.Payload, err error) {
	for _, p := range in {
		b, err := p.Marshal()
		if err != nil {
			return nil, err
		}
		out = append(out, &common.Payload{Metadata: map[string][]byte{"encoding": []byte("binary/encrypted")}, Data: s.Seal(nil, nil, b, nil)})
	}
	return
}

func (s sealed) Decode(in []*common.Payload) (out []*common.Payload, err error) {
	for _, p := range in {
		if string(p.Metadata["encoding"]) == "binary/encrypted" {
			b, err := s.Open(nil, nil, p.Data, nil)
			if err != nil {
				return nil, err
			}
			p = &common.Payload{}
			if err := p.Unmarshal(b); err != nil {
				return nil, err
			}
		}
		out = append(out, p)
	}
	return
}

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

// forged is what an app would send to look like another.
type forged struct{}

func (forged) GetHeaders(context.Context) (map[string]string, error) {
	return map[string]string{"authorization": "Bearer forged"}, nil
}

const page = `<!doctype html><title>Orders</title><h1>Orders</h1><button onclick="fetch('do?op=start&id=click-'+Date.now(),{method:'POST'}).then(r=>r.text()).then(t=>out.textContent=t)">Start</button><pre id=out></pre>`

func main() {
	key := must(base64.StdEncoding.DecodeString(os.Getenv("ENCRYPTION_KEY")))
	gcm := must(cipher.NewGCMWithRandomNonce(must(aes.NewCipher(key))))
	dial := func(ns string, forge bool) (client.Client, error) {
		o := client.Options{HostPort: os.Getenv("TEMPORAL_ADDRESS"), Namespace: ns,
			DataConverter: converter.NewCodecDataConverter(converter.GetDefaultDataConverter(), sealed{gcm})}
		if forge {
			o.HeadersProvider = forged{}
		}
		return client.NewLazyClient(o)
	}
	mine := must(dial(os.Getenv("TEMPORAL_NAMESPACE"), false))
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	http.HandleFunc("/do", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		q := r.URL.Query()
		id, c, begin := q.Get("id"), mine, time.Now()
		if ns := q.Get("ns"); ns != "" || q.Get("forge") != "" {
			if ns == "" {
				ns = os.Getenv("TEMPORAL_NAMESPACE")
			}
			var err error
			if c, err = dial(ns, q.Get("forge") != ""); err != nil {
				fmt.Fprintln(w, err)
				return
			}
			defer c.Close()
		}
		var out string
		var err error
		switch q.Get("op") {
		case "start":
			var run client.WorkflowRun
			if run, err = c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: id, TaskQueue: "hello"}, "Greet", "Ada"); err == nil {
				out = run.GetRunID()
			}
		case "result":
			err = c.GetWorkflow(ctx, id, "").Get(ctx, &out)
		case "signal":
			err = c.SignalWorkflow(ctx, id, "", "note", "Ada")
		case "dial":
			var n net.Conn
			if n, err = net.DialTimeout("tcp", id, 5*time.Second); err == nil {
				n.Close()
				out = "open"
			}
		}
		fmt.Fprintf(w, "%s %s: %s err=%v in %dms\n", q.Get("op"), id, out, err, time.Since(begin).Milliseconds())
	})
	http.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, page)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
