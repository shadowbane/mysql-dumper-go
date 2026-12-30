//go:build !unix

package destinations

import "errors"

func localDiskCapacity(_ string) (totalBytes, availableBytes int64, err error) {
	return 0, 0, errors.New("disk capacity check is not supported on this OS")
}
