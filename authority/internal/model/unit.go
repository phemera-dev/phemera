package model

import "context"

// Unit is a unit of work. It collects writes and runs them in one transaction
// at Commit. Until then it writes nothing.
type Unit interface {
	// Users returns the users for this unit.
	Users() UserReadWriter
	// LoginSessions returns the login sessions for this unit.
	LoginSessions() LoginSessionReadWriter
	// Projects returns the projects for this unit.
	Projects() ProjectReadWriter
	// Roles returns the roles for this unit.
	Roles() RoleReadWriter
	// Assets returns the assets for this unit.
	Assets() AssetReadWriter
	// Bindings returns the bindings for this unit.
	Bindings() BindingReadWriter
	// Tickets returns the tickets for this unit.
	Tickets() TicketReadWriter
	// StoredSecrets returns the tracking rows of stored secrets for this
	// unit.
	StoredSecrets() StoredSecretWriter
	// Commit runs the pending writes in the order they were added. If one
	// fails, none is kept. It returns ErrChangedSinceRead if a row changed
	// after it was read. If it fails, the models it wrote may hold versions
	// that were never stored, so read them again before you write them. A
	// unit can be committed once.
	Commit(ctx context.Context) error
}

// UnitFactory starts units of work.
type UnitFactory interface {
	// NewUnit returns an empty unit of work.
	NewUnit() Unit
}
