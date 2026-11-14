// Package service is the calculator office-calculatord serves:
// calcapi.Calculator over one engine.Calculator every renderer shares, its
// changes told to every renderer and saved. The renderers' tests run it in
// their own process.
package service

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/engine"
)

// Service is the calculator every renderer shares: calcapi.Calculator,
// one key at a time, each change told to every renderer and saved.
type Service struct {
	lock       sync.Mutex
	calculator *engine.Calculator
	clients    int
	publish    func(calcapi.State) // to every renderer, under the lock: clienthost's SetState (R13)
	changed    func()              // what is kept changed: the daemon's statefile.Saver hears it
	notice     string              // a passing remark for the next state: "rates updated"

	// Fetch fetches the currencies' rates (units per euro) for Currency's
	// "update"; nil where the daemon fetches none.
	Fetch    func(ctx context.Context) (date, source string, rates map[string]string, err error)
	fetching sync.Mutex
}

// New is the calculator as saved; publish tells every renderer of a
// change, called under the service's lock so that the states it sets
// follow the changes (it must not wait: clienthost's SetState never
// does), changed (nil for none) that what is kept changed, for the
// daemon to save it (Saved).
func New(saved engine.Saved, publish func(calcapi.State), changed func()) *Service {
	calculator := engine.New()
	calculator.Restore(saved)
	return &Service{calculator: calculator, publish: publish, changed: changed}
}

// Saved is what is kept of the calculator, for the daemon's
// statefile.Saver, which calls it as each write begins.
func (thisRef *Service) Saved() engine.Saved {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.calculator.Save()
}

// Publish tells every renderer the calculator as it is now: the daemon
// calls it as it starts, its states not kept across a restart.
func (thisRef *Service) Publish() {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.publish(thisRef.stateLocked())
}

// change makes a change and tells every renderer under the lock, so two
// changes' states never cross, then saves what is kept.
func (thisRef *Service) change(change func(c *engine.Calculator)) calcapi.State {
	thisRef.lock.Lock()
	change(thisRef.calculator)
	state := thisRef.stateLocked()
	thisRef.publish(state)
	thisRef.lock.Unlock()
	if thisRef.changed != nil {
		thisRef.changed()
	}
	return state
}

func (thisRef *Service) stateLocked() calcapi.State {
	state := thisRef.calculator.State()
	state.Clients = thisRef.clients
	if thisRef.notice != "" {
		state.Notice, thisRef.notice = thisRef.notice, ""
	}
	return state
}

// Connected counts a renderer coming (+1) or going (−1), and tells them all.
func (thisRef *Service) Connected(delta int) {
	thisRef.change(func(*engine.Calculator) { thisRef.clients += delta })
}

func (thisRef *Service) State(context.Context) (calcapi.State, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.stateLocked(), nil
}

func (thisRef *Service) Modes(context.Context) ([]calcapi.Mode, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.calculator.Modes(), nil
}

// errNoMode is SetMode's error for a tab that is not; errHidden for one
// not shown now, the calculator basic (Settings.Advanced off).
var (
	errNoMode = errors.New("no such tab")
	errHidden = errors.New("that tab shows in advanced mode only")
)

func (thisRef *Service) SetMode(_ context.Context, mode string) (calcapi.State, error) {
	err := error(nil)
	state := thisRef.change(func(c *engine.Calculator) {
		if c.SetMode(mode) {
			return
		}
		err = errNoMode
		if slices.ContainsFunc(c.Modes(), func(m calcapi.Mode) bool { return m.ID == mode }) {
			err = errHidden
		}
	})
	return state, err
}

func (thisRef *Service) SetField(_ context.Context, field calcapi.FieldValue) (calcapi.State, error) {
	var err error
	state := thisRef.change(func(c *engine.Calculator) { err = c.SetField(field.ID, field.Value) })
	return state, err
}

// Act runs a panel's action; Currency's "update" is fetched here, outside
// the lock, and the rates given to the calculator when they come, every
// renderer told.
func (thisRef *Service) Act(ctx context.Context, action calcapi.ActionInput) (calcapi.State, error) {
	var err error
	state := thisRef.change(func(c *engine.Calculator) { err = c.Act(action.ID, action.Index) })
	if !errors.Is(err, engine.ErrNeedsRates) {
		return state, err
	}
	if thisRef.Fetch == nil {
		return state, errors.New("this daemon fetches no rates: set them by hand")
	}
	if !thisRef.fetching.TryLock() {
		return state, nil // a fetch is on its way
	}
	go func() {
		defer thisRef.fetching.Unlock()
		fetching, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		date, source, rates, err := thisRef.Fetch(fetching)
		thisRef.change(func(c *engine.Calculator) {
			if err != nil {
				thisRef.notice = "the rates could not be fetched: " + err.Error()
				return
			}
			c.SetRates(date, source, rates)
			thisRef.notice = "rates of " + date + " from " + source
		})
	}()
	return state, nil
}

func (thisRef *Service) Press(_ context.Context, key string) (calcapi.State, error) {
	return thisRef.change(func(c *engine.Calculator) { c.Press(key) }), nil
}

// errNotTyped is Type's error for text that holds what no key types.
var errNotTyped = errors.New("the text holds what no key types")

func (thisRef *Service) Type(_ context.Context, text string) (calcapi.State, error) {
	typed := true
	state := thisRef.change(func(c *engine.Calculator) { typed = c.Type(text) })
	if !typed {
		return state, errNotTyped
	}
	return state, nil
}

func (thisRef *Service) Recall(_ context.Context, index int) (calcapi.State, error) {
	return thisRef.change(func(c *engine.Calculator) { c.Recall(index) }), nil
}

func (thisRef *Service) ClearTape(context.Context) (calcapi.State, error) {
	return thisRef.change(func(c *engine.Calculator) { c.ClearTape() }), nil
}

func (thisRef *Service) Undo(context.Context) (calcapi.State, error) {
	return thisRef.change(func(c *engine.Calculator) { c.Undo() }), nil
}

func (thisRef *Service) Redo(context.Context) (calcapi.State, error) {
	return thisRef.change(func(c *engine.Calculator) { c.Redo() }), nil
}

func (thisRef *Service) SetSettings(_ context.Context, settings calcapi.Settings) (calcapi.State, error) {
	return thisRef.change(func(c *engine.Calculator) { c.SetSettings(settings) }), nil
}

func (thisRef *Service) Evaluate(_ context.Context, expression string) (calcapi.Result, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.calculator.EvaluateText(expression), nil
}
