package utils

import "slices"

func Find[T any](haystack []T, comparator func(T) bool) (T, bool) {
	i := slices.IndexFunc(haystack, comparator)
	if i >= 0 {
		return haystack[i], true
	}
	return *new(T), false
}
