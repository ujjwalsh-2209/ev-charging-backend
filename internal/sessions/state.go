package sessions

type Status string

const (
	StatusPending   Status = "pending"
	StatusStarting  Status = "starting"
	StatusActive    Status = "active"
	StatusStopping  Status = "stopping"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

// allowed lists every legal status move. Anything else is rejected by the
// service, so a duplicate or out-of-order OCPP message cannot corrupt a session.
var allowed = map[Status][]Status{
	StatusPending:  {StatusStarting, StatusFailed},
	StatusStarting: {StatusActive, StatusFailed},
	StatusActive:   {StatusStopping, StatusCompleted, StatusFailed},
	StatusStopping: {StatusCompleted, StatusFailed},
}

func CanTransition(from, to Status) bool {
	for _, candidate := range allowed[from] {
		if candidate == to {
			return true
		}
	}
	return false
}

func (s Status) IsLive() bool {
	return s == StatusPending || s == StatusStarting || s == StatusActive || s == StatusStopping
}
