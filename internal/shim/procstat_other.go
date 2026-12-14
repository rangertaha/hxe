//go:build !linux

package shim

import (
	"errors"
	"time"
)

func groupStat(pgid int) (time.Duration, uint64, error) {
	return 0, 0, errors.New("process stats are only available on Linux")
}
