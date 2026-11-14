//go:build !unix

package main

// hideArgs does nothing where a process cannot be replaced in place.
func hideArgs([]string) {}
