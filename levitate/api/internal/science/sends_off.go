package science

import (
	"context"
	"errors"
)

// ErrSendsOff is every PubMed, OpenAlex and Unpaywall call on a copy of the
// API that sends nothing outward (OUTWARD_SENDS_OFF, ADR 073).
var ErrSendsOff = errors.New("outward sends are off")

// sendsOff stands in for all three services when Config.SendsOff is set, and
// fails each call as an upstream error without a request.
type sendsOff struct{ service string }

func (s sendsOff) err() error { return &UpstreamError{Service: s.service, Err: ErrSendsOff} }

func (s sendsOff) Search(context.Context, string, int, int, int) ([]string, int, error) {
	return nil, 0, s.err()
}
func (s sendsOff) Summaries(context.Context, []string) ([]Paper, error)  { return nil, s.err() }
func (s sendsOff) FindByDOI(context.Context, string) (string, error)     { return "", s.err() }
func (s sendsOff) Abstract(context.Context, string) (string, error)      { return "", s.err() }
func (s sendsOff) Work(context.Context, string) (*Paper, error)          { return nil, s.err() }
func (s sendsOff) OpenAccessURL(context.Context, string) (string, error) { return "", s.err() }
