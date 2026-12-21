package ticket

import (
	"context"
	"errors"

	"github.com/phemera-dev/phemera/internal/secret"
)

// ErrInvalid indicates a rejected ticket
var ErrInvalid = errors.New("the ticket is not valid for admission")

// Checker validates tickets without redeeming them
// Errors must not contain the ticket
type Checker interface {
	Check(ctx context.Context, admissionTicket secret.String) error
}
