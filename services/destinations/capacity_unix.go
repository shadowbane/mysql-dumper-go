//go:build unix

package destinations

import "syscall"

func localDiskCapacity(dir string) (totalBytes, availableBytes int64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0, err
	}
	bsize := uint64(st.Bsize)
	total := uint64(st.Blocks) * bsize
	avail := uint64(st.Bavail) * bsize
	return int64(total), int64(avail), nil
}
