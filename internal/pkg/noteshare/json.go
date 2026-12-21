package noteshare

//go:generate go tool easyjson -all json.go

import "time"

type shareLinkJSON struct {
	URL       string    `json:"url,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

type shareResponse struct {
	Share *shareLinkJSON `json:"share"`
}

type copySharedNoteResponse struct {
	NoteID string `json:"note_id"`
}
