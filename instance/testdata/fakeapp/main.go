// A stand-in product for the instance tests: serves the database file's
// contents at /api/board once /api/version answers.
package main

import (
	"net/http"
	"os"
)

func main() {
	db := os.Getenv("FAKE_DB")
	http.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("v1")) })
	http.HandleFunc("/api/board", func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile(db)
		wal, _ := os.ReadFile(db + "-wal")
		w.Write(append(b, wal...))
	})
	host := "127.0.0.1"
	if os.Getenv("FAKE_BIND_ALL") != "" {
		host = "" // every interface, as surfactor v0.10.0 does
	}
	http.ListenAndServe(host+":"+os.Getenv("FAKE_PORT"), nil)
}
