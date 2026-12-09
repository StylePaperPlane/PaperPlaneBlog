package notes

import "paperplane/core2/internal/domain"

// Summary cannot carry article bodies, regardless of the repository adapter.
type Summary struct {
	NoteKey          int64
	NoteTitle        string
	Description      string
	Cover            string
	NoteCategory     int64
	NoteCategoryName string
	NoteTags         string
	IsTop            int
	Status           string
	CreateTime       domain.Timestamp
	PublishTime      domain.Timestamp
	UpdateTime       domain.Timestamp
}
type Note struct {
	Summary
	NoteContent string
}
type Create struct {
	NoteTitle, NoteContent, Description, Cover string
	NoteCategory                               int64
	NoteTags                                   string
	IsTop                                      int
	Status                                     string
	PublishTime                                domain.Timestamp
}
type Patch struct {
	NoteTitle    *string
	NoteContent  *string
	Description  *string
	Cover        *string
	NoteCategory *int64
	NoteTags     *string
	IsTop        *int
	Status       *string
	PublishTime  *domain.Timestamp
	UpdateTime   *domain.Timestamp
}
type Query struct {
	Title      string
	Categories *string
	Top        *int
	Tags       []int64
	StartTime  *domain.Timestamp
	EndTime    *domain.Timestamp
	Status     *string
	Page       int
	PageSize   int
	Paged      bool
	Public     bool
}
