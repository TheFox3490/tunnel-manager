//go:build !darwin || !cgo

package vault

import "errors"

const Supported = false

var unsupported = errors.New("Хранилище недоступно")

func Read(string) ([]byte, error) { return nil, unsupported }
func Save(string, []byte) error   { return unsupported }
func Forget(string) error         { return unsupported }

func Has(string) (bool, error) { return false, unsupported }
