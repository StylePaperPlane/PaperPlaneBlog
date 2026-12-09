// Package contracts defines HTTP wire types, independent of business entities.
package contracts

type NoteSummary struct {
	NoteKey          int64   `json:"noteKey"`
	NoteTitle        string  `json:"noteTitle"`
	Description      string  `json:"description"`
	Cover            string  `json:"cover"`
	NoteCategory     int64   `json:"noteCategory"`
	NoteCategoryName string  `json:"noteCategoryName"`
	NoteTags         string  `json:"noteTags"`
	IsTop            int     `json:"isTop" enum:"0,1"`
	Status           string  `json:"status" enum:"public,private,draft"`
	CreateTime       *string `json:"createTime"`
	PublishTime      *string `json:"publishTime"`
	UpdateTime       *string `json:"updateTime"`
}
type NoteDetail struct {
	NoteSummary
	NoteContent string `json:"noteContent"`
}
type CreateNoteRequest struct {
	NoteTitle    string  `json:"noteTitle"`
	NoteContent  string  `json:"noteContent"`
	Description  string  `json:"description,omitempty"`
	Cover        string  `json:"cover,omitempty"`
	NoteCategory int64   `json:"noteCategory"`
	NoteTags     string  `json:"noteTags,omitempty"`
	IsTop        int     `json:"isTop,omitempty" enum:"0,1"`
	Status       string  `json:"status,omitempty" enum:"public,private,draft"`
	PublishTime  *string `json:"publishTime,omitempty"`
}
type PatchNoteRequest struct {
	NoteTitle    *string `json:"noteTitle,omitempty"`
	NoteContent  *string `json:"noteContent,omitempty"`
	Description  *string `json:"description,omitempty"`
	Cover        *string `json:"cover,omitempty"`
	NoteCategory *int64  `json:"noteCategory,omitempty"`
	NoteTags     *string `json:"noteTags,omitempty"`
	IsTop        *int    `json:"isTop,omitempty" enum:"0,1"`
	Status       *string `json:"status,omitempty" enum:"public,private,draft"`
	PublishTime  *string `json:"publishTime,omitempty"`
}
type SearchNotesRequest struct {
	Page       int     `json:"page,omitempty"`
	PageSize   int     `json:"pageSize,omitempty"`
	Title      string  `json:"title,omitempty"`
	Categories *string `json:"categories,omitempty"`
	Top        *int    `json:"top,omitempty" enum:"-1,0,1"`
	Tags       []int64 `json:"tagsLab,omitempty"`
	StartTime  *string `json:"startTime,omitempty"`
	EndTime    *string `json:"endTime,omitempty"`
	Status     *string `json:"status,omitempty" enum:"public,private,draft"`
}

type PagedEnvelope[T any] struct {
	Code     int    `json:"code"`
	Message  string `json:"message"`
	Data     []T    `json:"data"`
	Total    int64  `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}
type Envelope[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}
type ErrorResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"requestId,omitempty"`
}
type ProtectionResponse struct {
	Code                 int    `json:"code"`
	Reason               string `json:"reason"`
	RetryAfter           int    `json:"retryAfter"`
	VerificationRequired bool   `json:"verificationRequired"`
}
