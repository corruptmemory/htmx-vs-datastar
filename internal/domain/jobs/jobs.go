// Package jobs runs made-up long jobs: a job has a number of steps that
// complete on timers, a log, and a status that ends as succeeded, failed or
// canceled. A [Runner] holds at most one current job for each lab session and
// publishes a copy of the job on every change.
package jobs

import (
	"errors"
	"time"
)

// DefaultSteps is the number of steps a job has unless the caller asks for
// another.
const DefaultSteps = 20

// ID names a job within one [Runner]: "job-1", "job-2" and so on.
type ID string

// Status is the state of a job.
type Status string

// The statuses of a job. Only [StatusRunning] is not final.
const (
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCanceled  Status = "canceled"
)

// Job is the state of one job. Values handed out by a [Runner] are copies the
// caller may keep and change.
type Job struct {
	// ID is the job's name.
	ID ID `json:"id"`
	// Steps is the number of steps the job has.
	Steps int `json:"steps"`
	// Done is the number of steps completed.
	Done int `json:"done"`
	// FailAt is the step that fails, or 0 when no step fails.
	FailAt int `json:"failAt"`
	// Status is the job's state.
	Status Status `json:"status"`
	// Name says what the job works on, such as an uploaded file. It is empty
	// when the [Spec] gave none.
	Name string `json:"name,omitempty"`
	// Errors holds the problems the job's steps reported without failing, in
	// step order. A step adds its messages when it completes.
	Errors []string `json:"errors,omitempty"`
	// Log holds one line for each event of the job, oldest first.
	Log []string `json:"log"`
	// Started is the time the job started.
	Started time.Time `json:"started"`
	// Ended is the time the job reached a final status. It is the zero time,
	// and left out of JSON, while the job runs.
	Ended time.Time `json:"ended,omitzero"`
}

// Percent returns the share of steps done, from 0 to 100, rounded down.
func (j Job) Percent() int {
	if j.Steps <= 0 {
		return 0
	}
	return j.Done * 100 / j.Steps
}

// Finished reports whether the job has reached a final status.
func (j Job) Finished() bool { return j.Status != StatusRunning }

// Spec describes a job to start.
type Spec struct {
	// Steps is the number of steps, from 1 to 100.
	Steps int
	// FailAt is the step that fails, from 1 to Steps, or 0 for none.
	FailAt int
	// Name says what the job works on, such as an uploaded file; it is copied
	// to [Job.Name].
	Name string
	// StepErrors lists, by step, problems the step reports without failing
	// the job: the step completes and its messages are added to [Job.Errors].
	// Each key is from 1 to Steps. A failing step reports none.
	StepErrors map[int][]string
}

var (
	// ErrBusy is returned by Start while the session's job is running.
	ErrBusy = errors.New("a job is already running")
	// ErrNoJob is returned by Cancel when the session has no job.
	ErrNoJob = errors.New("no job")
	// ErrClosed is returned by Start and Cancel once the runner is closed.
	ErrClosed = errors.New("job runner closed")
)
