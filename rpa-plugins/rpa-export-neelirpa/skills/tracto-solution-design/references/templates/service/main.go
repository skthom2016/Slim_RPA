// Command example-service is the shape of a service a script calls with http.post. Copy the
// folder, rename the module and the settings, and replace /text/find and /text/save with the calls needed.
package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"tracto/example-service/internal/api"
	"tracto/example-service/internal/envfile"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if err := envfile.Load(".env"); err != nil {
		log.Fatalf("reading .env: %v", err)
	}
	// The service has no sign-in, so it listens on this machine only unless told otherwise.
	addr := net.JoinHostPort(env("EXAMPLE_HOST", "127.0.0.1"), env("EXAMPLE_PORT", "5120"))

	folder := os.Getenv("EXAMPLE_ROOT")
	if folder == "" {
		log.Fatal("EXAMPLE_ROOT is not set: the folder the service may read and write")
	}
	// os.Root refuses every path that leads out of the folder, through ".." or through a link.
	root, err := os.OpenRoot(folder)
	if err != nil {
		log.Fatalf("EXAMPLE_ROOT: %v", err)
	}
	defer root.Close()

	srv := &http.Server{Addr: addr, Handler: api.New(root), ReadHeaderTimeout: 15 * time.Second}
	log.Printf("listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}
