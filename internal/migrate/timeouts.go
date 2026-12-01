package migrate

import "time"

// StartupTimeout bounds Goose work within the repository's 30-second startup
// budget. The repository allows up to 10 seconds to connect.
const StartupTimeout = 20 * time.Second

// Goose retries once a second. Unlock runs as separate cleanup.
const (
	startupLockRetries = 15
	unlockRetries      = 5
)
