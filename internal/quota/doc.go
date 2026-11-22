// Package quota provides quota check through a configured command (anjir v1's capacity.sh fits as one).
// The command prints the remaining percent on line 1 and may print `reset <RFC3339>` on a later line.
// A malformed reset line is an error for Read, so PickLane warns and takes the lane; Percent ignores reset lines.
package quota
