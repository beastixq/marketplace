package v2

import "time"

type AuthState struct {
	UserID         int64
	FailedAttempts int
	LockedUntil    *time.Time
}

type ChallengePurpose string

const (
	LoginChallenge    ChallengePurpose = "login"
	RecoveryChallenge ChallengePurpose = "recovery"
)

// AuthChallenge is persisted only as a digest, never as a confirmation code.
type AuthChallenge struct {
	ID             string
	UserID         int64
	Purpose        ChallengePurpose
	Digest         []byte
	CreatedAt      time.Time
	ExpiresAt      time.Time
	FailedAttempts int
}

type Confirmation struct {
	ChallengeID string
	ExpiresAt   time.Time
}
