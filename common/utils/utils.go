package utils

import "context"

// Ptr returns a pointer to v. Useful for creating pointers to literal values.
func Ptr[T any](v T) *T {
	return &v
}

// IsCanceled reports whether ctx has been canceled.
func IsCanceled(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	default:
		return false
	}
}
