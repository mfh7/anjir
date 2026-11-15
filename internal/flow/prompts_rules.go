package flow

// This file holds prompt wrappers that add user rules blocks.
// It keeps prompts.go under 400 lines.

// workerPromptWithRules is like workerPrompt but adds the user rules block.
func workerPromptWithRules(profile, textRule, userRules, userPrompt string, a agentPrompt, scope []string) string {
	base := workerPrompt(profile, textRule, userPrompt, a, scope)
	if userRules == "" {
		return base
	}
	return base + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// fixPromptWithRules is like fixPrompt but adds the user rules block.
func fixPromptWithRules(userRules string, a agentPrompt, base string, scope []string, g gate) string {
	prompt := fixPrompt(a, base, scope, g)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// reviewFixPromptWithRules is like reviewFixPrompt but adds the user rules block.
func reviewFixPromptWithRules(userRules string, a agentPrompt, findings string) string {
	prompt := reviewFixPrompt(a, findings)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// reviewerPromptWithRules is like reviewerPrompt but adds the user rules block.
func reviewerPromptWithRules(profile, textRule, userRules, request string, a agentPrompt, base string, scope []string, stat string) string {
	prompt := reviewerPrompt(profile, textRule, request, a, base, scope, stat)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// verifyPromptWithRules is like verifyPrompt but adds the user rules block.
func verifyPromptWithRules(profile, textRule, userRules, request string, a agentPrompt, base string, scope []string, stat, findings string) string {
	prompt := verifyPrompt(profile, textRule, request, a, base, scope, stat, findings)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// specPromptWithRules is like specPrompt but adds the user rules block.
func specPromptWithRules(seat, profile, textRule, userRules, userPrompt string, a agentPrompt, scope []string) string {
	prompt := specPrompt(seat, profile, textRule, userPrompt, a, scope)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}

// planPromptWithRules is like planPrompt but adds the user rules block.
func planPromptWithRules(seat, profile, textRule, userRules, userPrompt string, a agentPrompt, scope []string) string {
	prompt := planPrompt(seat, profile, textRule, userPrompt, a, scope)
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (the user's words; they win over this prompt where they apply):\n" + userRules
}
