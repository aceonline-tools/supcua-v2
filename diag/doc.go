// Package diag is the stuck-modifier diagnostic: an ordered, bounded log of every modifier event
// the app's hooks see and injects, hook memory changes and combo decisions, and a detector that writes
// one LONG-DOWN line when Windows reads a modifier as down for over 2 s while no script runs. It
// deliberately uses no Raw Input: registering for it could change what the hooks receive.
//
// It exists only in a build made with -tags ctrldiag (Enabled is then true). A normal build gets
// the no-op API of off.go and none of the recorder or the log file. It never
// injects input and never changes a decision; every hook or injection path only hands a fixed-size
// Entry to a lock-free bounded ring (no lock, allocation, file or system call beyond a timestamp).
//
// Privacy: only modifier keys are named. Any other key is logged as "other-key" with no code. No
// text, window title, program, script or user name is ever recorded (see sanitize in ring.go).
package diag
