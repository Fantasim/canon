package jsongen

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
)

// fnError is err in this package's words: a stored fn without its stored results is ErrFn naming it, as gen/json said before ir.DataMethods and ir.PackageFns held its `$` method index; any other error, nil included, is returned as it is.
func fnError(err error) error {
	var stored *ir.StoredError
	if errors.As(err, &stored) {
		return fmt.Errorf(fmtNamed, ErrFn, stored.Fn)
	}
	return err
}
