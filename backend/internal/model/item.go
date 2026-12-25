package model

type ItemType string

const (
	ItemTypeText  ItemType = "text"
	ItemTypeImage ItemType = "image"
	ItemTypeFile  ItemType = "file"
)

type Item struct {
	ID        string   `json:"id"`
	Type      ItemType `json:"type"`
	Content   string   `json:"content"`
	FileKey   string   `json:"file_key,omitempty"`
	FileName  string   `json:"file_name,omitempty"`
	MimeType  string   `json:"mime_type,omitempty"`
	FileSize  int64    `json:"file_size,omitempty"`
	FileURL   string   `json:"file_url,omitempty"`
	Device    string   `json:"device"`
	Pinned    bool     `json:"pinned"`
	CreatedAt int64    `json:"created_at"`
}

type SSEEvent struct {
	Type string `json:"type"` // item.created | item.updated | item.deleted | ping
	Data any    `json:"data,omitempty"`
}
