package flow

// workerPromptWithRules adds the user rules block to the worker prompt.
func workerPromptWithRules(profile, textRule, userRules, userPrompt string, a agentPrompt, scope []string) string {
	base := workerPrompt(profile, textRule, userPrompt, a, scope)
	if userRules == "" {
		return base
	}
	return base + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// fixPromptWithRules adds the user rules block to the fix prompt.
func fixPromptWithRules(userRules string, a agentPrompt, base string, scope []string, g gate) string {
	prompt := fixPrompt(a, base, scope, g)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// reviewFixPromptWithRules adds the user rules block to the review fix prompt.
func reviewFixPromptWithRules(userRules string, a agentPrompt, findings string) string {
	prompt := reviewFixPrompt(a, findings)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// reviewerPromptWithRules adds the user rules block to the reviewer prompt.
func reviewerPromptWithRules(profile, textRule, userRules, request string, a agentPrompt, base string, scope []string, stat string) string {
	prompt := reviewerPrompt(profile, textRule, request, a, base, scope, stat)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// verifyPromptWithRules adds the user rules block to the verify prompt.
func verifyPromptWithRules(profile, textRule, userRules, request string, a agentPrompt, base string, scope []string, stat, findings string) string {
	prompt := verifyPrompt(profile, textRule, request, a, base, scope, stat, findings)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// specPromptWithRules adds the user rules block to the spec prompt.
func specPromptWithRules(seat, profile, textRule, userRules, userPrompt string, a agentPrompt, scope []string) string {
	prompt := specPrompt(seat, profile, textRule, userPrompt, a, scope)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// planPromptWithRules adds the user rules block to the plan prompt.
func planPromptWithRules(seat, profile, textRule, userRules, userPrompt string, a agentPrompt, scope []string) string {
	prompt := planPrompt(seat, profile, textRule, userPrompt, a, scope)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}
