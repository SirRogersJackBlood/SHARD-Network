package devnet

import (
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"shard/node/blackfrost"
)

// Blackfrost Reserve on the devnet. Every endpoint publishes the same data to everyone: wallets download the
// whole note feed and nullifier list and work out their own balances locally, so the service
// never learns which notes belong to whom from wallet queries.
//
// Every submitted transaction carries a Stwo proof (zk/spend-circuit) instead of its details.
// Those proofs are sound; their hiding has not been reviewed, so devnet transfers are not private yet.

func (s *Server) blackfrostRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/blackfrost/submit", s.blackfrostSubmit)
	mux.HandleFunc("GET /v1/blackfrost/feed", s.blackfrostFeed)
	mux.HandleFunc("GET /v1/blackfrost/nullifiers", s.blackfrostNullifiers)
	mux.HandleFunc("GET /v1/blackfrost/stats", s.blackfrostStats)
	mux.HandleFunc("GET /v1/blackfrost/caches", s.blackfrostCaches)
}

// blackfrostLoop settles the Blackfrost queue at the end of every epoch.
func (s *Server) blackfrostLoop() {
	for {
		e := s.currentEpoch()
		time.Sleep(time.Until(s.epochEnds(e)) + 50*time.Millisecond)
		res := s.reserve.CloseEpoch(e)
		if res.Applied > 0 || len(res.Rejected) > 0 {
			s.log.Printf("blackfrost epoch %d: %d settled, %d rejected, %d withdrawals, bundle %.16s",
				e, res.Applied, len(res.Rejected), len(res.Withdrawals), res.BundleID)
		} else if res.Held {
			s.log.Printf("blackfrost epoch %d: holding the queue for a bigger batch", e)
		}
	}
}

func (s *Server) blackfrostSubmit(w http.ResponseWriter, r *http.Request) {
	var tx blackfrost.Tx
	if err := readJSON(r, &tx); err != nil {
		fail(w, 400, "bad request: %v", err)
		return
	}
	if err := s.reserve.Submit(tx); err != nil {
		fail(w, 400, "%v", err)
		return
	}
	e := s.currentEpoch()
	writeJSON(w, 202, map[string]any{"queued": true, "settles_after": s.epochEnds(e).UTC().Format(time.RFC3339)})
}

func (s *Server) blackfrostFeed(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.ParseUint(r.URL.Query().Get("from"), 10, 64)
	entries := s.reserve.Feed(from)
	if entries == nil {
		entries = []blackfrost.FeedEntry{}
	}
	writeJSON(w, 200, entries)
}

func (s *Server) blackfrostNullifiers(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	out := []string{}
	for _, nf := range s.reserve.Nullifiers(from) {
		out = append(out, hex.EncodeToString(nf[:]))
	}
	writeJSON(w, 200, out)
}

// blackfrostCaches lists every cache record. Owners are tags, never addresses; wallets find their
// own caches locally.
func (s *Server) blackfrostCaches(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	writeJSON(w, 200, s.reserve.Caches(from))
}

func (s *Server) blackfrostStats(w http.ResponseWriter, _ *http.Request) {
	st := s.reserve.Stats()
	e := s.currentEpoch()
	writeJSON(w, 200, map[string]any{"pool": st, "epoch": e, "epoch_ends_at": s.epochEnds(e).UTC().Format(time.RFC3339),
		"scale": blackfrost.Scale, "notice": "spends carry Stwo proofs that are sound and hide their notes with a candidate zero-knowledge mode not yet reviewed; treat devnet transfers as not private"})
}
