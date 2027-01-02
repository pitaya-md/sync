package disk

import "errors"

func Free(string) (uint64, error) {
	return 0, errors.New("free space is not measured on Windows")
}
