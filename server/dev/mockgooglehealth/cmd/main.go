// Command mockgooglehealth runs the development-only stand-in for Google's
// OAuth endpoints and the Google Health API, with 60 days of synthetic data.
package main

import (
	"cmp"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"app/dev/mockgooglehealth"
)

func main() {
	server := mockgooglehealth.New(mockgooglehealth.Config{
		ClientID:     os.Getenv("GOOGLE_HEALTH_CLIENT_ID"),
		ClientSecret: os.Getenv("GOOGLE_HEALTH_CLIENT_SECRET"),
		RedirectURI:  cmp.Or(os.Getenv("APP_URL"), "http://localhost:8000") + "/connections/google_health/callback",
	})
	server.Seed(time.Now(), 60)

	addr := net.JoinHostPort(cmp.Or(os.Getenv("MOCK_GOOGLE_HEALTH_HOST"), "127.0.0.1"), cmp.Or(os.Getenv("MOCK_GOOGLE_HEALTH_PORT"), "8121"))
	log.Printf("Mock Google Health listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, server.Handler()))
}
