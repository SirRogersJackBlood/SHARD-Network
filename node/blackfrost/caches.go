package blackfrost

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
)

// Blackfrost caches: SHRD locked for a fixed period, growing with rewards (docs/caches.md).
//
// A lock is a transaction that spends private notes and sends one denomination to a public
// cache record instead of to an address. The record shows the amount, the lock period and the
// unlock epoch; its owner is only a cache tag, Poseidon2(ck, tag 4), where the cache key ck is
// derived from the owner's spending key and the lock's first nullifier. After the unlock epoch,
// a claim transaction proves knowledge of ck inside the spend proof and moves the cache's value
// into new private notes.
//
// Growth uses share accounting. Each tier has a public index that starts at 1. A cache holds
// amount / index shares when it is locked. Each epoch's cache rewards are split between tiers
// by weight × value locked, and raise each tier's index. A cache is worth shares × index; its
// value is frozen at its unlock epoch.
//
// DEVNET: rewards come from Config.CacheRewardPerEpoch, a stand-in for the Glacier rule's
// payouts to the stake behind nodes (docs/token.md). There is no slashing on the devnet.

// CacheTier is a lock period and its reward weight in percent (100 = 1.0×).
type CacheTier struct {
	Months    int `json:"months"`
	WeightPct int `json:"weight_pct"`
}

// DefaultCacheTiers are the draft tiers: 3, 6, 8 and 14 months.
var DefaultCacheTiers = []CacheTier{{3, 100}, {6, 125}, {8, 140}, {14, 175}}

// LockRequest turns a withdrawal-shaped transaction into a cache.
type LockRequest struct {
	Months int      `json:"months"`
	Tag    [32]byte `json:"tag"`
}

// ClaimRequest names a matured cache this transaction claims.
type ClaimRequest struct {
	Cache uint64   `json:"cache"`
	Tag   [32]byte `json:"tag"`
}

// Cache is one public cache record.
type Cache struct {
	ID            uint64   `json:"id"`
	Tag           [32]byte `json:"tag"`
	Months        int      `json:"months"`
	Amount        uint64   `json:"amount"` // locked, in Blackfrost units
	LockNullifier [32]byte `json:"lock_nullifier"`
	LockEpoch     uint64   `json:"lock_epoch"`
	UnlockEpoch   uint64   `json:"unlock_epoch"`
	Value         uint64   `json:"value"` // current value; final once matured
	Matured       bool     `json:"matured"`
	Claimed       bool     `json:"claimed"`
	shares        *big.Rat
}

// TierView is one tier's public figures.
type TierView struct {
	Months    int    `json:"months"`
	WeightPct int    `json:"weight_pct"`
	Index     string `json:"index"`  // growth since launch: 1.000000 at the start
	Locked    uint64 `json:"locked"` // value of caches still locked in this tier
	Caches    int    `json:"caches"`
}

func (p *Pool) tier(months int) (CacheTier, bool) {
	for _, t := range p.cfg.CacheTiers {
		if t.Months == months {
			return t, true
		}
	}
	return CacheTier{}, false
}

func (p *Pool) index(months int) *big.Rat {
	if p.indexes == nil {
		p.indexes = map[int]*big.Rat{}
	}
	if p.indexes[months] == nil {
		p.indexes[months] = big.NewRat(1, 1)
	}
	return p.indexes[months]
}

func floorRat(r *big.Rat) uint64 {
	return new(big.Int).Quo(r.Num(), r.Denom()).Uint64()
}

// checkCache validates a lock or claim against the current state. Called with p.mu held.
func (p *Pool) checkCache(tx *Tx) error {
	if tx.Lock != nil && len(tx.Claims) > 0 {
		return errors.New("a transaction cannot both lock and claim")
	}
	if tx.Lock != nil {
		if _, ok := p.tier(tx.Lock.Months); !ok {
			return fmt.Errorf("no %d-month cache tier", tx.Lock.Months)
		}
		if len(tx.Inputs) == 0 || tx.PublicIn > 0 || tx.Recipient != "" {
			return errors.New("a lock spends notes into a cache: no deposit and no recipient")
		}
		if !isDenomination(tx.PublicOut) {
			return errors.New("caches lock exactly one denomination (1, 10, 100 or 1000 SHRD)")
		}
		if !Canonical(tx.Lock.Tag) {
			return ErrNotCanonical
		}
		for _, c := range p.caches {
			if c.Tag == tx.Lock.Tag {
				return errors.New("cache tag already in use")
			}
		}
	}
	if len(tx.Claims) > 0 {
		if len(tx.Claims) > 4 || len(tx.Inputs) > 0 || tx.PublicOut > 0 {
			return errors.New("a claim moves 1 to 4 matured caches into new notes, and spends nothing else")
		}
		// Claims already waiting in the queue (empty at settlement, when the queue is taken).
		queued := map[uint64]bool{}
		for _, q := range p.queue {
			for _, c := range q.Claims {
				queued[c.Cache] = true
			}
		}
		var total uint64
		seen := map[uint64]bool{}
		for _, cl := range tx.Claims {
			if cl.Cache >= uint64(len(p.caches)) {
				return errors.New("no such cache")
			}
			c := p.caches[cl.Cache]
			switch {
			case c.Tag != cl.Tag:
				return errors.New("cache tag does not match")
			case !c.Matured:
				return fmt.Errorf("cache %d is locked until epoch %d", c.ID, c.UnlockEpoch)
			case c.Claimed || seen[c.ID] || queued[c.ID]:
				return errors.New("cache already claimed")
			}
			seen[c.ID] = true
			total += c.Value
		}
		if tx.PublicIn != total {
			return fmt.Errorf("a claim must bring in exactly the caches' value, %d", total)
		}
	}
	return nil
}

// applyCache records a settled lock or claim. Called with p.mu held, after check passed.
func (p *Pool) applyCache(tx *Tx, epoch uint64) {
	if tx.Lock != nil {
		t, _ := p.tier(tx.Lock.Months)
		shares := new(big.Rat).Quo(new(big.Rat).SetInt64(int64(tx.PublicOut)), p.index(t.Months))
		p.caches = append(p.caches, &Cache{
			ID: uint64(len(p.caches)), Tag: tx.Lock.Tag, Months: t.Months, Amount: tx.PublicOut,
			LockNullifier: tx.Inputs[0].Nullifier, LockEpoch: epoch,
			UnlockEpoch: epoch + uint64(t.Months*p.cfg.EpochsPerMonth),
			Value:       tx.PublicOut, shares: shares,
		})
	}
	for _, cl := range tx.Claims {
		p.caches[cl.Cache].Claimed = true
	}
}

// accrueCaches pays one epoch of cache rewards into the tier indexes, then freezes the value of
// caches that reach their unlock epoch. Called with p.mu held, once per epoch.
func (p *Pool) accrueCaches(epoch uint64) {
	shares := map[int]*big.Rat{}
	weighted := new(big.Rat)
	for _, c := range p.caches {
		if c.Matured {
			continue
		}
		if shares[c.Months] == nil {
			shares[c.Months] = new(big.Rat)
		}
		shares[c.Months].Add(shares[c.Months], c.shares)
	}
	weights := map[int]*big.Rat{}
	for months, s := range shares {
		t, _ := p.tier(months)
		w := new(big.Rat).Mul(s, p.index(months))
		w.Mul(w, big.NewRat(int64(t.WeightPct), 100))
		weights[months] = w
		weighted.Add(weighted, w)
	}
	if reward := p.cfg.CacheRewardPerEpoch; reward > 0 && weighted.Sign() > 0 {
		for months, w := range weights {
			part := new(big.Rat).Mul(new(big.Rat).SetInt64(int64(reward)), w)
			part.Quo(part, weighted)
			p.index(months).Add(p.index(months), part.Quo(part, shares[months]))
		}
		p.cacheRewards += reward
	}
	for _, c := range p.caches {
		if c.Matured {
			continue
		}
		c.Value = floorRat(new(big.Rat).Mul(c.shares, p.index(c.Months)))
		if epoch >= c.UnlockEpoch {
			c.Matured = true
		}
	}
}

// Caches returns the public cache records from position `from` on.
func (p *Pool) Caches(from int) []Cache {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []Cache{}
	for i := from; i >= 0 && i < len(p.caches); i++ {
		out = append(out, *p.caches[i])
	}
	return out
}

func (p *Pool) tierViews() []TierView {
	views := []TierView{}
	for _, t := range p.cfg.CacheTiers {
		v := TierView{Months: t.Months, WeightPct: t.WeightPct, Index: p.index(t.Months).FloatString(6)}
		for _, c := range p.caches {
			if c.Months == t.Months && !c.Claimed {
				v.Caches++
				if !c.Matured {
					v.Locked += c.Value
				}
			}
		}
		views = append(views, v)
	}
	return views
}

// CacheKey is the secret behind a cache's tag, derived from the spending key and the first
// nullifier of the lock transaction, so a wallet can always find its caches again.
func (sk SpendingKey) CacheKey(lockNullifier [32]byte) [32]byte {
	return digestFromBytes(sk.derive("cache-"+hex.EncodeToString(lockNullifier[:]), 64))
}
