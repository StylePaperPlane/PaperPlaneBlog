package domain

type Page[T any] struct {
	Items          []T
	Total          int64
	Page, PageSize int
}

func PageBounds(page, size, defaultSize int) (int, int, error) {
	if page == 0 {
		page = 1
	}
	if size == 0 {
		size = defaultSize
	}
	if page < 1 || page > 100000 || size < 1 || size > 100 {
		return 0, 0, Fail(Invalid, "Invalid pagination")
	}
	return page, size, nil
}
