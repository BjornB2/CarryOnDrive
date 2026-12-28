package library

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Tool names, effects and validators come only from the launcher. Neither
// descriptions returned by a model nor arguments can grant permissions.
type toolEffect uint8

const (
	toolLocalCalculation toolEffect = iota + 1
	toolReadFact
	toolLibrarySearch
	toolChange
	toolShare
)

type toolRule struct {
	effect   toolEffect
	validate func(question string, args json.RawMessage) (string, error)
}

// One outstanding review per launcher. Future changes and file transfers
// must bind all relevant details (including destination and file version)
// in the validated action. No such tools are registered in this release.
type toolReview struct {
	ID, Name, Action string
}
type toolPolicy struct {
	rules   map[string]toolRule
	mu      sync.Mutex
	pending *toolReview
	session string
	expires time.Time
}

var localTools = &toolPolicy{rules: map[string]toolRule{
	"search_library": {effect: toolLibrarySearch, validate: readerArguments},
	"clock":          factRule("clock"), "storage": factRule("storage"), "system": factRule("system"),
	"calculate": {effect: toolLocalCalculation, validate: calculationArguments},
}}

// prepare returns either an immediately permitted local operation or a review
// for the trusted UI. Only the former may be sent directly to an executor.
func (p *toolPolicy) prepare(session, question, name string, args json.RawMessage) (string, *toolReview, error) {
	r, ok := p.rules[name]
	if !ok || r.validate == nil {
		return "", nil, fs.ErrPermission
	}
	if len(args) == 0 || len(args) > 4096 || !utf8.Valid(args) || len(question) > 2048 || !utf8.ValidString(question) {
		return "", nil, fs.ErrInvalid
	}
	action, err := r.validate(question, args)
	if err != nil || action == "" {
		return "", nil, fs.ErrInvalid
	}
	switch r.effect {
	case toolReadFact, toolLibrarySearch:
		return action, nil, nil
	case toolLocalCalculation:
		if name != "calculate" {
			return "", nil, fs.ErrPermission
		}
		return action, nil, nil
	case toolChange, toolShare:
		if session == "" {
			return "", nil, fs.ErrPermission
		}
		review := toolReview{ID: rand.Text(), Name: name, Action: action}
		saved := review
		p.mu.Lock()
		defer p.mu.Unlock()
		p.pending = &saved
		p.session = session
		p.expires = time.Now().Add(2 * time.Minute)
		return "", &review, nil
	default:
		return "", nil, fs.ErrPermission
	}
}

// resolve must be called only by an authenticated UI confirmation handler,
// never by a model or a document. Consume a matched review before dispatch,
// including rejection or a failed recheck. Dispatch only the saved action.
func (p *toolPolicy) resolve(session string, review toolReview, approved bool) (toolReview, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending == nil || session == "" || p.session != session || review.ID != p.pending.ID {
		return toolReview{}, fs.ErrPermission
	}
	saved, expires := *p.pending, p.expires
	p.pending, p.session, p.expires = nil, "", time.Time{}
	if !approved || saved != review || !time.Now().Before(expires) {
		return toolReview{}, fs.ErrPermission
	}
	return saved, nil
}

// Every candidate, including fallback text wrapped as an expression by the
// launcher, must pass the same checks before reaching web/calculator.ts.
func validateCalculation(question, name string, args json.RawMessage) (string, error) {
	expr, review, err := localTools.prepare("", question, name, args)
	if err != nil {
		return "", err
	}
	if review != nil || name != "calculate" {
		return "", fs.ErrPermission
	}
	return expr, nil
}

var calculationNumbers = regexp.MustCompile(`[0-9]+([.,][0-9]+)*`)

func calculationArguments(question string, args json.RawMessage) (string, error) {
	// Decode the single allowed field token by token. Decoder.Decode(struct)
	// alone would accept duplicate fields and case-insensitive aliases.
	d := json.NewDecoder(bytes.NewReader(args))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return "", fs.ErrInvalid
	}
	key, err := d.Token()
	if err != nil || key != "expression" {
		return "", fs.ErrInvalid
	}
	var expr string
	if d.Decode(&expr) != nil || d.More() {
		return "", fs.ErrInvalid
	}
	if token, err = d.Token(); err != nil || token != json.Delim('}') {
		return "", fs.ErrInvalid
	}
	if _, err = d.Token(); err != io.EOF {
		return "", fs.ErrInvalid
	}
	expr = strings.Trim(expr, " \t")
	if len(expr) == 0 || len(expr) > 512 {
		return "", fs.ErrInvalid
	}

	// Match the exact multiset used by checkedExpression, including decimals
	// and repeated amounts. No generated constants or substituted separators.
	counts := map[string]int{}
	numbers := calculationNumbers.FindAllString(question, -1)
	if len(numbers) < 2 {
		return "", fs.ErrInvalid
	}
	for _, n := range numbers {
		counts[n]++
	}
	depth, used := 0, 0
	wantValue := true
	for i := 0; i < len(expr); {
		ch := expr[i]
		switch {
		case ch == ' ' || ch == '\t':
		case ch == '(' && wantValue:
			depth++
			if depth > 32 {
				return "", fs.ErrInvalid
			}
		case ch == ')' && !wantValue && depth > 0:
			depth--
		case ch == '+' || ch == '-':
			wantValue = true
		case (ch == '*' || ch == '/') && !wantValue:
			wantValue = true
		case ch >= '0' && ch <= '9' && wantValue:
			n := calculationNumbers.FindString(expr[i:])
			if counts[n] == 0 {
				return "", fs.ErrInvalid
			}
			counts[n]--
			used++
			i += len(n) - 1
			wantValue = false
		default:
			return "", fs.ErrInvalid
		}
		i++
	}
	if wantValue || depth != 0 || used != len(numbers) {
		return "", fs.ErrInvalid
	}
	return expr, nil
}
