// Command preview serves the site locally while developing.
//
//	go run ./cmd/preview            # http://127.0.0.1:8080/
//	go run ./cmd/preview -addr :9000
//
// It serves the repository root, so it reads the same data/catalog.json the
// GitHub Pages build publishes, plus data/catalog-full.json when the indexer
// was run with -full-out: the full-catalog toggle works locally too. JSON
// responses are sent with no-store so the page picks up a freshly generated
// catalog on its next refresh.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on")
	dir := flag.String("dir", ".", "directory to serve")
	flag.Parse()

	if _, err := os.Stat(*dir); err != nil {
		log.Fatalf("preview: %v", err)
	}

	fmt.Printf("2amradio preview: http://%s/ (serving %s)\n", *addr, *dir)
	if _, err := os.Stat(filepath.Join(*dir, "data", "catalog-full.json")); err != nil {
		fmt.Println("note: data/catalog-full.json is missing, so the page offers no full catalog.")
		fmt.Println("      build it with: go run ./cmd/indexer -limit 2000 -full-out data/catalog-full.json")
	}
	server := &http.Server{
		Addr:    *addr,
		Handler: noStoreJSON(http.FileServer(http.Dir(*dir))),
	}
	log.Fatal(server.ListenAndServe())
}

// noStoreJSON marks JSON responses as uncached, so a regenerated catalog is
// picked up immediately instead of sitting behind the browser cache.
func noStoreJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".json") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
