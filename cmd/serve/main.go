package main

import (
	"flag"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os"
)

func main() {
	port := flag.String("port", "8080", "port to listen on")
	dir := flag.String("dir", "web", "directory to serve")
	flag.Parse()

	if _, err := os.Stat(*dir); err != nil {
		fmt.Fprintf(os.Stderr, "yum: cannot find %s — run ./build.sh first\n", *dir)
		os.Exit(1)
	}

	if err := mime.AddExtensionType(".wasm", "application/wasm"); err != nil {
		log.Fatal(err)
	}

	fs := http.FileServer(http.Dir(*dir))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Friendly route for the playground.
		switch r.URL.Path {
		case "/play", "/play/":
			http.Redirect(w, r, "/play.html", http.StatusFound)
			return
		}

		// Cross-origin isolation enables SharedArrayBuffer, which lets the
		// worker block on ask() while the page shows a prompt.
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
		w.Header().Set("Cache-Control", "no-store")
		fs.ServeHTTP(w, r)
	})

	addr := ":" + *port
	fmt.Printf("Serving Yum at http://localhost:%s\n", *port)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
