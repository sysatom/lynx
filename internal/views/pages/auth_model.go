package pages

import ()

// AuthPageData is the auth page model.
type AuthPageData struct {
	CSRFToken string
	Tokens    []TokenRow
}

// GitHubConnectionData is the GitHub OAuth connection model shown on
// the Apps page and returned by the OAuth status API. Login, Name, and
// ProfileURL are public identity only; tokens are never included.
