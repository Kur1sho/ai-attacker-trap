package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"
)

var signinURL = makeSigninURL()

func makeSigninURL() string {
	host := os.Getenv("DECOY_HOSTNAME")
	if host == "" {
		host = "ubuntu"
	}
	seed, err := base64.StdEncoding.DecodeString(os.Getenv("DECOY_KEY"))
	if err != nil || len(seed) != ed25519.SeedSize {
		seed = make([]byte, ed25519.SeedSize)
		rand.Read(seed)
	}
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	wire := binary.BigEndian.AppendUint32(nil, 11)
	wire = append(wire, "ssh-ed25519"...)
	wire = binary.BigEndian.AppendUint32(wire, uint32(len(pub)))
	wire = append(wire, pub...)
	key := "ssh-ed25519 " + base64.StdEncoding.EncodeToString(wire)
	return fmt.Sprintf("https://ollama.com/connect?name=%s&key=%s", url.PathEscape(host), base64.RawURLEncoding.EncodeToString([]byte(key)))
}

func cloudUnauthorized(w http.ResponseWriter, r *http.Request) {
	pause(r.Context(), vary(250*time.Millisecond, 0.4))
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized", "signin_url": signinURL})
}
