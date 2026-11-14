package report

// WaitingForReview reports whether an agent is waiting for its review: it
// filed its report and a reviewer of its task is active. Such an agent is
// making progress through the review, so no guard may interrupt, nudge,
// resume or escalate it. The live stall guard (internal/flow) and the
// watchdog table (internal/watchdog) both ask this one predicate, so the rule
// lives in one place.
func WaitingForReview(reportFiled, reviewerActive bool) bool {
	return reportFiled && reviewerActive
}
