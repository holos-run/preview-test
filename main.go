// The preview-test app: one page that says which commit runs and which data it
// has, so that a preview of a pull request is easy to tell from another.
//
//	app          serves the page
//	app migrate  applies the migrations as the database's admin, and waits
//	app worker   writes a heartbeat with its commit each 10 seconds
package main

import (
	"context"
	"crypto/x509"
	"embed"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// message is what a pull request changes to see its change in the preview.
const message = "Hello from the main branch."

//go:embed migrations/*.sql
var migrations embed.FS

func connect(ctx context.Context) (*pgx.Conn, error) {
	c, err := pgx.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		return nil, err
	}
	if c.TLSConfig != nil {
		c.TLSConfig.RootCAs = x509.NewCertPool()
		if !c.TLSConfig.RootCAs.AppendCertsFromPEM([]byte(os.Getenv("DATABASE_CA"))) {
			return nil, errors.New("DATABASE_CA holds no certificate")
		}
	}
	return pgx.ConnectConfig(ctx, c)
}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	mode := "serve"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	log.Println("changed", mode, "of commit", os.Getenv("COMMIT"))
	switch mode {
	case "migrate":
		if err := migrate(ctx); err != nil {
			log.Fatal(err)
		}
		log.Println("migrations are done")
		<-ctx.Done()
	case "worker":
		for ctx.Err() == nil {
			if err := beat(ctx); err != nil {
				log.Println(err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
		}
	default:
		serve()
	}
}

// migrate applies each migration once, in the order of their names.
func migrate(ctx context.Context) error {
	c, err := connect(ctx)
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	if _, err := c.Exec(ctx, "CREATE TABLE IF NOT EXISTS migrations (name text PRIMARY KEY)"); err != nil {
		return err
	}
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, f := range files {
		sql, err := migrations.ReadFile("migrations/" + f.Name())
		if err != nil {
			return err
		}
		if err := pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, "INSERT INTO migrations VALUES ($1) ON CONFLICT DO NOTHING", f.Name())
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			_, err = tx.Exec(ctx, string(sql))
			return err
		}); err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
		log.Println("applied", f.Name())
	}
	return nil
}

func beat(ctx context.Context) error {
	c, err := connect(ctx)
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	_, err = c.Exec(ctx, "INSERT INTO heartbeats (commit) VALUES ($1)", os.Getenv("COMMIT"))
	return err
}

// data says what the preview sees of its database: who it is there, the tables, how
// many visits each commit made, the last heartbeat, and what the database answers to
// a change of the schema.
func data(ctx context.Context) (string, error) {
	c, err := connect(ctx)
	if err != nil {
		return "", err
	}
	defer c.Close(context.Background())
	if _, err := c.Exec(ctx, "INSERT INTO visits (commit) VALUES ($1)", os.Getenv("COMMIT")); err != nil {
		return "", err
	}
	out := "database " + c.Config().Host + "\n"
	for _, q := range []struct{ what, sql string }{
		{"login", "SELECT current_user::text"},
		{"columns", "SELECT string_agg(table_name || '.' || column_name, ', ' ORDER BY table_name, ordinal_position) FROM information_schema.columns WHERE table_schema = 'public'"},
		{"visits", "SELECT string_agg(left(commit, 7) || ': ' || n, ', ') FROM (SELECT commit, count(*) AS n FROM visits GROUP BY commit ORDER BY commit) v"},
		{"last heartbeat", "SELECT coalesce((SELECT left(commit, 7) || ' at ' || at FROM heartbeats ORDER BY at DESC LIMIT 1), 'none')"},
	} {
		var s *string
		if err := c.QueryRow(ctx, q.sql).Scan(&s); err != nil {
			s = new(string)
			*s = err.Error()
		}
		if s != nil {
			out += q.what + ": " + *s + "\n"
		}
	}
	for _, sql := range []string{"CREATE TABLE mine (a int)", "ALTER TABLE visits ADD COLUMN mine int", "DROP TABLE heartbeats"} {
		answer := "DONE, which is wrong"
		if _, err := c.Exec(ctx, sql); err != nil {
			answer = err.Error()
		}
		out += sql + ": " + answer + "\n"
	}
	return out, nil
}

func serve() {
	started := time.Now()
	http.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	http.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		who := r.Header.Get("X-Auth-Request-Email")
		if who == "" {
			who = "nobody"
		}
		text := "no database"
		if os.Getenv("DATABASE_URL") != "" {
			ctx, stop := context.WithTimeout(r.Context(), 20*time.Second)
			defer stop()
			var err error
			if text, err = data(ctx); err != nil {
				text = err.Error()
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8"><title>preview-test</title>
<style>body{font:18px/1.6 system-ui;margin:4rem auto;max-width:40rem;padding:0 1rem}code,pre{font-size:.85em}pre{white-space:pre-wrap}</style>
<h1>%s</h1><p>Commit <code>%s</code></p><p>Signed in as %s</p><p>Running since %s</p><pre>%s</pre></html>
`, html.EscapeString(message), html.EscapeString(os.Getenv("COMMIT")), html.EscapeString(who), started.UTC().Format(time.RFC3339), html.EscapeString(text))
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
