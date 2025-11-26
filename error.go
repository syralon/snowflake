package snowflake

import "errors"

var (
	ErrNodeBitsInvalid   = errors.New("node bits and step bits must be positive, and the maximum of 22 bits can be shared between these two values")
	ErrNodeNumberInvalid = errors.New("node number is invalid")
)
