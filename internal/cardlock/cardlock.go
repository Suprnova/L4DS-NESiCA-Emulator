// Package cardlock keeps a card's player from playing on two games at once. A shim knows which
// player each of its games is playing as: a game is in session from reading a registered card
// until its close, its next card read, its disconnecting, or going idle (ReadIdle before its login
// succeeds, Idle after). The shim reports its sessions to the server whenever they change and
// every time it checks the server; the server claims a player's session when it answers the card
// read, and refuses a card whose player is in session on another game (the game's "in use on
// another cabinet"). The card read is where the game can be refused: it carries on after a refused
// login.
package cardlock

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Idle is how long a logged-in session may go without a request from its game before the shim
// drops it, in case the game ended it without a close. A chapter's time limit keeps a game in play
// well under it.
const Idle = 30 * time.Minute

// ReadIdle is how long a session may go from its card read without a request before the shim drops
// it, for a game that read a card and went back to its title without logging in. The card
// confirmation and credit screens count down well within it.
const ReadIdle = 3 * time.Minute

// Session is a game in session: the player it plays as, and the game, as Holder, which names its
// shim and its connection to the shim.
type Session struct {
	Holder   string `json:"holder"`
	PlayerID int64  `json:"player"`
}

// Reporter takes a shim's sessions: all of them each time, so a session the shim no longer
// reports has ended.
type Reporter interface {
	ReportSessions(shim string, sessions []Session) error
}

// phase is where a game stands with its player's card.
type phase int

const (
	// free is a game in no session.
	free phase = iota
	// read is a game that read a registered card and has not logged in yet.
	read
	// playing is a game logged in as the card's player.
	playing
)

// idleLimit is how long a game in phase p may go without a request before its session drops.
func (p phase) idleLimit() time.Duration {
	if p == read {
		return ReadIdle
	}
	return Idle
}

// game is a game's state: its phase, the player, and when it last sent a request.
type game struct {
	phase  phase
	player int64
	seen   time.Time
}

// Tracker keeps the sessions of one shim's games and reports them.
type Tracker struct {
	shim     string
	reporter Reporter
	now      func() time.Time

	// reporting keeps reports in order: each sends the state as it was when the report began, so a
	// report may not overtake a later one.
	reporting sync.Mutex

	mu    sync.Mutex
	next  int
	games map[string]*game
}

// NewTracker returns a tracker of a shim's games reporting to reporter, under an id of its own:
// a shim started again is a new shim, whose earlier sessions end when they are not renewed.
func NewTracker(reporter Reporter) *Tracker {
	id := make([]byte, 6)
	rand.Read(id)
	return &Tracker{shim: hex.EncodeToString(id), reporter: reporter, now: time.Now, games: map[string]*game{}}
}

// Open starts tracking a newly connected game. A nil tracker tracks nothing and returns nil, a
// Game whose methods do nothing.
func (t *Tracker) Open() *Game {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.next++
	holder := fmt.Sprintf("%s/%d", t.shim, t.next)
	t.games[holder] = &game{seen: t.now()}
	return &Game{tracker: t, holder: holder}
}

// Report sends the sessions to the reporter: every game in session, less those idle too long.
func (t *Tracker) Report() error {
	if t == nil {
		return nil
	}
	t.reporting.Lock()
	defer t.reporting.Unlock()
	t.mu.Lock()
	var sessions []Session
	for holder, g := range t.games {
		if g.phase != free && t.now().Sub(g.seen) >= g.phase.idleLimit() {
			slog.Info("session dropped as idle", "holder", holder, "player", g.player)
			g.phase, g.player = free, 0
		}
		if g.phase != free {
			sessions = append(sessions, Session{Holder: holder, PlayerID: g.player})
		}
	}
	t.mu.Unlock()
	return t.reporter.ReportSessions(t.shim, sessions)
}

// change applies change to the game's state and reports the sessions when it changes whether
// the game is in session or as whom.
func (t *Tracker) change(holder string, change func(*game)) {
	t.mu.Lock()
	g, found := t.games[holder]
	if !found {
		t.mu.Unlock()
		return
	}
	wasFree, wasPlayer := g.phase == free, g.player
	change(g)
	g.seen = t.now()
	changed := (g.phase == free) != wasFree || g.player != wasPlayer
	t.mu.Unlock()

	if changed {
		if err := t.Report(); err != nil {
			slog.Warn("sessions not reported", "error", err)
		}
	}
}

// Game is one connected game's part of a tracker. Its methods do nothing on a nil Game.
type Game struct {
	tracker *Tracker
	holder  string
}

// Read puts the game in session as playerID, the player of the card it just read, which the
// server claimed for it in answering the read.
func (g *Game) Read(playerID int64) {
	if g != nil {
		g.tracker.change(g.holder, func(s *game) { s.phase, s.player = read, playerID })
	}
}

// Begin marks the game in play as playerID, after its login succeeded.
func (g *Game) Begin(playerID int64) {
	if g != nil {
		g.tracker.change(g.holder, func(s *game) { s.phase, s.player = playing, playerID })
	}
}

// Seen notes a request from the game, which keeps its session from going idle.
func (g *Game) Seen() {
	if g != nil {
		g.tracker.change(g.holder, func(*game) {})
	}
}

// End takes the game out of session: it closed, read a card, or stopped.
func (g *Game) End() {
	if g != nil {
		g.tracker.change(g.holder, func(s *game) { s.phase, s.player = free, 0 })
	}
}

// Close ends the game's session and stops tracking it, when the game disconnects.
func (g *Game) Close() {
	if g == nil {
		return
	}
	g.End()
	g.tracker.mu.Lock()
	delete(g.tracker.games, g.holder)
	g.tracker.mu.Unlock()
}
