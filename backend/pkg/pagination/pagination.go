package pagination

type integer interface {
	~int | ~int32 | ~int64
}

func NormalizePage[T integer](page, pageSize, defaultSize, maxSize T) (normPage, normPageSize, offset T) {
	normPage = page
	if normPage <= 0 {
		normPage = 1
	}

	normPageSize = pageSize
	switch {
	case normPageSize <= 0:
		normPageSize = defaultSize
	case normPageSize > maxSize:
		normPageSize = maxSize
	}

	offset = (normPage - 1) * normPageSize
	return normPage, normPageSize, offset
}

func NormalizePageSize[T integer](pageSize, defaultSize, maxSize T) T {
	_, normPageSize, _ := NormalizePage(1, pageSize, defaultSize, maxSize)
	return normPageSize
}
