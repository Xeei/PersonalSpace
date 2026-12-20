package server

import "time"

// envelope is the common shape every Widget endpoint returns.
type envelope struct {
	// State is one of the states below.
	State string `json:"state"`
	// FetchedAt is when the information shown was fetched; absent when unavailable.
	FetchedAt *time.Time `json:"fetchedAt,omitempty"`
	// NextRetryAt is when the Source will be asked again; present when stale or unavailable.
	NextRetryAt *time.Time `json:"nextRetryAt,omitempty"`
	// Data is the Widget's view; absent when unavailable.
	Data any `json:"data,omitempty"`
	// Problem says which setup command to run when the Source isn't set up.
	Problem *problem `json:"problem,omitempty"`
}

const (
	stateLoaded      = "loaded"
	stateEmpty       = "empty"
	stateStale       = "stale"
	stateUnavailable = "unavailable"
)

// problem tells the owner a Source isn't set up and, when a command fixes it,
// which one. Without a command the fix is in the config file.
type problem struct {
	Message string `json:"message"`
	Command string `json:"command,omitempty"`
}
