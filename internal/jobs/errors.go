package jobs

import "errors"

type giveUpError struct{ err error }

func (e giveUpError) Error() string { return e.err.Error() }
func (e giveUpError) Unwrap() error { return e.err }

// GiveUp marks an error that no retry can fix. The job becomes dead at once.
func GiveUp(err error) error {
	if err == nil {
		return nil
	}
	return giveUpError{err: err}
}

type publicError struct {
	text string
	err  error
}

func (e publicError) Error() string {
	if e.err == nil {
		return e.text
	}
	return e.err.Error()
}

func (e publicError) Unwrap() error { return e.err }

// Public marks text that the job API may show for this failure (D-267).
// The text must hold no secret, credential, or text from an error of another system.
func Public(text string, err error) error {
	return publicError{text: text, err: err}
}

// IsGiveUp reports whether err carries GiveUp.
func IsGiveUp(err error) bool {
	var g giveUpError
	return errors.As(err, &g)
}

// PublicText returns the text of the outermost Public in the chain.
func PublicText(err error) (string, bool) {
	var p publicError
	if errors.As(err, &p) {
		return p.text, true
	}
	return "", false
}
