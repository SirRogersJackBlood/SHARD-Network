package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/google/go-attestation/attest"

	"shard/node/internal/protocol"
)

// Run answers one TPM challenge per epoch until ctx is cancelled. Missing epochs (sleep,
// network loss) is normal: the node simply earns nothing for them and is never penalised.
func Run(ctx context.Context, statePath string, logf func(string, ...any)) error {
	st, err := Load(statePath)
	if err != nil {
		return err
	}
	c := NewClient(st.Verifier)
	tpm, err := attest.OpenTPM(nil)
	if err != nil {
		return fmt.Errorf("opening the TPM: %w", err)
	}
	defer tpm.Close()
	ak, err := tpm.LoadAK(st.AKBlob)
	if err != nil {
		return fmt.Errorf("loading the attestation key (was this machine enrolled by another user?): %w", err)
	}
	defer ak.Close(tpm)
	logf("node %s running against %s", st.NodeID, st.Verifier)

	backoff := 5 * time.Second
	for {
		wait, err := answerEpoch(c, tpm, ak, st, statePath, logf)
		if err != nil {
			st.LastError = err.Error()
			_ = st.Save(statePath)
			logf("error: %v (retrying in %s)", err, backoff)
			wait = backoff
			if backoff < 2*time.Minute {
				backoff *= 2
			}
		} else {
			backoff = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			logf("stopping")
			return nil
		case <-time.After(wait):
		}
	}
}

// answerEpoch quotes the current epoch if it has not been answered yet, and returns how long to
// wait before checking again.
func answerEpoch(c *Client, tpm *attest.TPM, ak *attest.AK, st *State, statePath string, logf func(string, ...any)) (time.Duration, error) {
	var ep protocol.Epoch
	if err := c.Get("/v1/epoch", &ep); err != nil {
		return 0, err
	}
	untilNext := time.Until(mustTime(ep.EndsAt)) + 2*time.Second
	if untilNext < time.Second {
		untilNext = time.Second
	}
	if ep.Epoch == st.LastEpoch && !st.LastQuoteAt.IsZero() {
		return untilNext, nil
	}
	binding, err := protocol.EpochBinding(ep.Epoch, ep.Nonce, st.IdentityPK)
	if err != nil {
		return 0, err
	}
	q, err := ak.Quote(tpm, binding, attest.HashSHA256)
	if err != nil {
		return 0, fmt.Errorf("TPM quote: %w", err)
	}
	pcrs, err := tpm.PCRs(attest.HashSHA256)
	if err != nil {
		return 0, err
	}
	var res struct {
		Tier string `json:"tier"`
	}
	if err := c.Post("/v1/nodes/"+st.NodeID+"/quote", protocol.EpochQuote{Epoch: ep.Epoch,
		Quote: protocol.Quote{Quote: q.Quote, Signature: q.Signature, PCRs: pcrsFrom(pcrs)}}, &res); err != nil {
		return 0, err
	}
	st.LastEpoch, st.LastQuoteAt, st.LastError = ep.Epoch, time.Now().UTC(), ""
	if err := st.Save(statePath); err != nil {
		return 0, err
	}
	logf("epoch %d: quote accepted (tier %s); next epoch in %s", ep.Epoch, res.Tier, untilNext.Round(time.Second))
	return untilNext, nil
}

func mustTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Now().Add(30 * time.Second)
	}
	return t
}
