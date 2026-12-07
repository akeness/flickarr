//go:build windows

package storage

func DiskUsage(dir string) (freeBytes, totalBytes int64) {
	return 0, 0
}
