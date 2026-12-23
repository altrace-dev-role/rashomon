// Package xray reads the local transcripts of a repository's coding sessions
// and its graph index and renders one offline HTML page: what compaction
// summaries left out of the person's rules, which mistakes the agent repeated,
// which units carry the widest blast radius, and a share card made of counts
// only.
//
// It opens files the person already has and writes the page where it is told.
// It makes no network connection and runs no program.
package xray
