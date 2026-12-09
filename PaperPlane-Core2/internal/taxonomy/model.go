package taxonomy

type Category struct {
	CategoryKey   int64
	CategoryTitle string
	PathName      string
	Introduce     string
	Icon          string
	Color         string
	NoteCount     int64
}
type Tag struct {
	TagKey    int64
	Title     string
	Level     int
	Color     string
	FatherTag string
}
type DeleteTags struct {
	LevelOne []int64
	LevelTwo []int64
}
