package main

type num interface {
	~int | ~int32 | ~int64 | ~float64
}

func min[T num](a, b T) T {
	if a < b {
		return a
	}
	return b
}
func max[T num](a, b T) T {
	if a > b {
		return a
	}
	return b
}
