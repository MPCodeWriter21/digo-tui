//go:build !linux && !darwin && !windows

package trash

// trashPath reports that this platform has no trash backend.
func trashPath(string) error {
	return ErrUnsupported
}
