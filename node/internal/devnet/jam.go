package devnet

import (
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"shard/node/jam"
)

// Jam on the devnet. Every endpoint publishes the same data to everyone: wallets download the
// whole note feed and nullifier list and work out their own balances locally, so the service
// never learns which notes belong to whom from wallet queries.
//
// DEVNET STAND-IN: submitted spends carry their witness (see package jam), so the devnet
// verifier itself can link spends to notes. That disappears when the Stwo spend proof exists.

func (s *Server) jamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/jam/submit", s.jamSubmit)
	mux.HandleFunc("GET /v1/jam/feed", s.jamFeed)
	mux.HandleFunc("GET /v1/jam/nullifiers", s.jamNullifiers)
	mux.HandleFunc("GET /v1/jam/stats", s.jamStats)
}

// jamLoop settles the Jam queue at the end of every epoch.
func (s *Server) jamLoop() {
	for {
		e := s.currentEpoch()
		time.Sleep(time.Until(s.epochEnds(e)) + 50*time.Millisecond)
		res := s.jam.CloseEpoch(e)
		if res.Applied > 0 || len(res.Rejected) > 0 {
			s.log.Printf("jam epoch %d: %d settled, %d rejected, %d withdrawals, bundle %.16s",
				e, res.Applied, len(res.Rejected), len(res.Withdrawals), res.BundleID)
		} else if res.Held {
			s.log.Printf("jam epoch %d: holding the queue for a bigger batch", e)
		}
	}
}

func (s *Server) jamSubmit(w http.ResponseWriter, r *http.Request) {
	var tx jam.Tx
	if err := readJSON(r, &tx); err != nil {
		fail(w, 400, "bad request: %v", err)
		return
	}
	if err := s.jam.Submit(tx); err != nil {
		fail(w, 400, "%v", err)
		return
	}
	e := s.currentEpoch()
	writeJSON(w, 202, map[string]any{"queued": true, "settles_after": s.epochEnds(e).UTC().Format(time.RFC3339)})
}

func (s *Server) jamFeed(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.ParseUint(r.URL.Query().Get("from"), 10, 64)
	entries := s.jam.Feed(from)
	if entries == nil {
		entries = []jam.FeedEntry{}
	}
	writeJSON(w, 200, entries)
}

func (s *Server) jamNullifiers(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	out := []string{}
	for _, nf := range s.jam.Nullifiers(from) {
		out = append(out, hex.EncodeToString(nf[:]))
	}
	writeJSON(w, 200, out)
}

func (s *Server) jamStats(w http.ResponseWriter, _ *http.Request) {
	st := s.jam.Stats()
	e := s.currentEpoch()
	writeJSON(w, 200, map[string]any{"pool": st, "epoch": e, "epoch_ends_at": s.epochEnds(e).UTC().Format(time.RFC3339),
		"scale": jam.Scale, "stand_in": "devnet spends reveal their witness to the verifier; not private until the Stwo spend proof exists"})
}
