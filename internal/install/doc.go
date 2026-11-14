// Package install writes the /anjir2-manager skill into the skill folders of
// the agent harnesses. The skill text is built here from the project-manager
// seat in config. A file at the install path is overwritten only when it
// carries the install marker; nothing else is ever deleted or touched.
package install
