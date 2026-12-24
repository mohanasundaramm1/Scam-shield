// Command standin runs the scam-shield Go stand-in: the three API contracts on top of the in-memory workflow.
// It is a test double for the real backend. Config comes from the same environment variables as deploy/compose.
package main

import (
	"encoding/base64"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"marai.local/scamshield/backend/internal/httpapi"
	"marai.local/scamshield/backend/internal/lab"
)

func envInt(name string, def int) int {
	if v := os.Getenv(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func findRoot() string {
	if r := os.Getenv("PACK_ROOT"); r != "" {
		return r
	}
	dir, _ := os.Getwd()
	for ; dir != "/"; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "config/risk/send_states.json")); err == nil {
			return dir
		}
	}
	log.Fatal("pack root not found; set PACK_ROOT")
	return ""
}

func main() {
	cfg := lab.DefaultConfig()
	cfg.CoolingOff = time.Duration(envInt("LAB_COOLING_OFF_SECONDS", 120)) * time.Second
	cfg.MaxHold = time.Duration(envInt("LAB_MAX_HOLD_SECONDS", 86400)) * time.Second
	cfg.SecondCallbackGap = time.Duration(envInt("LAB_SECOND_CALLBACK_MIN_GAP_SECONDS", 600)) * time.Second
	cfg.ChecksPerHour = envInt("SCAM_CHECKS_PER_HOUR", 5)
	if k := os.Getenv("DESTINATION_HMAC_KEY"); k != "" {
		cfg.HMACKey = []byte(k)
	}
	world, err := lab.Load(findRoot(), cfg, &lab.Clock{})
	if err != nil {
		log.Fatal(err)
	}
	var seed []byte
	if v := os.Getenv("CONTEXT_TOKEN_SEED"); v != "" {
		if seed, err = base64.StdEncoding.DecodeString(v); err != nil {
			log.Fatal("CONTEXT_TOKEN_SEED must be base64: ", err)
		}
	}
	signer, err := httpapi.NewSigner(seed)
	if err != nil {
		log.Fatal(err)
	}
	token := os.Getenv("AGENTBRIDGE_SERVICE_TOKEN")
	if token == "" {
		log.Fatal("AGENTBRIDGE_SERVICE_TOKEN is required")
	}
	origin := os.Getenv("LAB_ORIGIN")
	if origin == "" {
		origin = "http://localhost:3000"
	}
	srv := httpapi.NewServer(world, httpapi.Options{ServiceToken: token, Origin: origin, Signer: signer})
	if os.Getenv("STANDIN_TICK") != "0" { // the eval runner turns the timers off to read states as they are
		go func() {
			for range time.Tick(time.Second) {
				srv.Tick()
			}
		}()
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8081"
	}
	log.Printf("scam-shield stand-in listening on %s (a test double, not the real backend)", addr)
	log.Fatal(http.ListenAndServe(addr, srv))
}
