package library

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"
)

const chatsPath = "Config/conversations.json"
const maxChatsBytes = 16 << 20

var chatID = regexp.MustCompile("^[a-zA-Z0-9-]{8,64}$")

type ConversationRef struct{ ID, Title, Path, Text string }
type ConversationTurn struct {
	Stopped  bool              `json:"stopped,omitempty"`
	Question string            `json:"q"`
	Answer   string            `json:"a"`
	Mode     string            `json:"mode"`
	Filename string            `json:"filename,omitempty"`
	Refs     []ConversationRef `json:"refs"`
}
type Conversation struct {
	ID, Title string
	Updated   int64
	Turns     []ConversationTurn `json:",omitempty"`
}
type ChatAction struct {
	Action string
	Conversation
}

func (l *Library) Conversations(req ChatAction) ([]Conversation, error) {
	l.chatMu.Lock()
	defer l.chatMu.Unlock()
	var rows []Conversation
	if err := l.safe(chatsPath, false); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	f, err := l.root.Open(chatsPath)
	if err == nil {
		b, err := io.ReadAll(io.LimitReader(f, maxChatsBytes+1))
		f.Close()
		if err != nil || len(b) > maxChatsBytes || json.Unmarshal(b, &rows) != nil {
			return nil, fs.ErrInvalid
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if req.Action != "list" && !chatID.MatchString(req.ID) {
		return nil, fs.ErrInvalid
	}
	idx := slices.IndexFunc(rows, func(row Conversation) bool { return row.ID == req.ID })
	if req.Action == "open" {
		if idx < 0 {
			return nil, fs.ErrNotExist
		}
		return rows[idx : idx+1], nil
	}
	if req.Action != "list" {
		switch req.Action {
		case "delete":
			if idx < 0 {
				return nil, fs.ErrNotExist
			}
			rows = slices.Delete(rows, idx, idx+1)
		case "rename":
			if idx < 0 || strings.TrimSpace(req.Title) == "" || len(req.Title) > 400 {
				return nil, fs.ErrInvalid
			}
			rows[idx].Title = req.Title
		case "save":
			if len(req.Turns) == 0 {
				return nil, fs.ErrInvalid
			}
			for i, t := range req.Turns {
				if t.Refs == nil {
					req.Turns[i].Refs = []ConversationRef{}
				}
			}
			req.Title = string([]rune(req.Turns[0].Question)[:min(64, len([]rune(req.Turns[0].Question)))])
			if idx >= 0 {
				req.Title = rows[idx].Title
				rows = slices.Delete(rows, idx, idx+1)
			}
			req.Updated = time.Now().UnixMilli()
			rows = append([]Conversation{req.Conversation}, rows...)
		default:
			return nil, fs.ErrInvalid
		}
		b, e := json.Marshal(rows)
		if e != nil || len(b) > maxChatsBytes {
			return nil, fs.ErrInvalid
		}
		if e = l.save(chatsPath, b); e != nil {
			return nil, e
		}
	}
	for i := range rows {
		rows[i].Turns = nil
	}
	if rows == nil {
		rows = []Conversation{}
	}
	return rows, nil
}
