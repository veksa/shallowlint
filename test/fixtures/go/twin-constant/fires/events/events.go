package events

// ReadyEvent is what the worker sends once it has started.
const ReadyEvent = "worker:ready"

const (
	// QueueName is the queue the jobs go to.
	QueueName string = "jobs-default"
)
