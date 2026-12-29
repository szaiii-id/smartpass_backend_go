package apperr

import "errors"

// Sentinel errors returned by the service/repository layers. Handlers map these
// to the exact HTTP status codes and Indonesian messages required by the API
// contract.
var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrTokenInvalid       = errors.New("invalid token")
	ErrForbidden          = errors.New("forbidden")

	ErrEventNotFound   = errors.New("event not found")
	ErrEventHasOrders  = errors.New("event has orders")
	ErrQuotaExceeded   = errors.New("quota exceeded")
	ErrQuotaBelowSold  = errors.New("quota below sold tickets")
	ErrInvalidQuantity = errors.New("invalid quantity")

	ErrUserInactive = errors.New("user inactive")

	ErrOrderNotFound        = errors.New("order not found")
	ErrOrderExpired         = errors.New("order expired")
	ErrOrderAlreadyPaid     = errors.New("order already paid")
	ErrOrderNotPaid         = errors.New("order not paid")
	ErrOrderAlreadyVerified = errors.New("order already verified")
	ErrOrderHasUsedTickets  = errors.New("order has used tickets")

	ErrUserNotFound     = errors.New("user not found")
	ErrInvalidRole      = errors.New("invalid role")
	ErrCannotModifySelf = errors.New("cannot modify own admin account")
	ErrLastAdmin        = errors.New("last active admin")

	ErrPaymentProofRequired = errors.New("payment proof required")
	ErrPaymentProofInvalid  = errors.New("payment proof invalid")
	ErrPaymentProofTooLarge = errors.New("payment proof too large")

	ErrTicketNotFound = errors.New("ticket not found")
	ErrTicketUsed     = errors.New("ticket used")
	ErrTicketInvalid  = errors.New("ticket invalid")
)
