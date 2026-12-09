//go:build !linux

package recovery

import (
	"context"
	"errors"
)

func lock(context.Context, string) (func(), error) {
	return nil, errors.New("durable checkpoints require a Linux local filesystem")
}
func syncDirectory(string) error {
	return errors.New("durable checkpoints require Linux directory fsync")
}
