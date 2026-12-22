package service

import (
	"context"
	"errors"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/internal/secret"
)

// ErrNotSignedIn means a call has no session token, or one that is unknown or
// expired.
var ErrNotSignedIn = errors.New("not signed in")

// Logins signs users in with a local password and logs them out.
type Logins struct {
	authenticator *Authenticator
	loginSessions *LoginSessions
}

// NewLogins returns Logins.
func NewLogins(authenticator *Authenticator, loginSessions *LoginSessions) *Logins {
	return &Logins{authenticator: authenticator, loginSessions: loginSessions}
}

// Login returns a new session token if plaintext is the user's password.
func (l *Logins) Login(ctx context.Context, userName string, plaintext secret.String) (secret.String, error) {
	userID, err := l.authenticator.Authenticate(ctx, userName, plaintext)
	if err != nil {
		return secret.String{}, err
	}

	return l.loginSessions.Issue(ctx, userID)
}

// Logout revokes the session token of the login session. With
// allLoginSessions it revokes every session token of the user.
func (l *Logins) Logout(ctx context.Context, loginSession model.LoginSession, allLoginSessions bool) error {
	if allLoginSessions {
		return l.loginSessions.RevokeAll(ctx, loginSession.UserID)
	}

	return l.loginSessions.Revoke(ctx, loginSession)
}
