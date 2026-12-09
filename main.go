package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webAssets embed.FS

func newRouter() (http.Handler, error) {
	sub, err := fs.Sub(webAssets, "web")
	if err != nil {
		return nil, fmt.Errorf("loading web assets: %w", err)
	}

	lessons := getLessons()
	byID := make(map[string]Lesson, len(lessons))
	for _, l := range lessons {
		byID[l.ID] = l
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/lessons", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, lessons)
	})
	mux.HandleFunc("POST /api/run", func(w http.ResponseWriter, r *http.Request) {
		var req RunRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCodeBytes+4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request JSON"})
			return
		}
		lesson, ok := byID[req.LessonID]
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("unknown lesson %q", req.LessonID)})
			return
		}
		res := runLesson(r.Context(), lesson, req.Code)
		writeJSON(w, http.StatusOK, res)
	})
	mux.Handle("/", http.FileServer(http.FS(sub)))
	return mux, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	flag.Parse()

	handler, err := newRouter()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize server: %v\n", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Tour of Privateer listening on http://localhost%s", *addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
