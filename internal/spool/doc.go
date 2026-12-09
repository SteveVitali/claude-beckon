// Package spool is the hook-to-daemon queue: one file per event,
// <unixnano>-<pid>.json, written temp + rename (spec §3.2, REQ-A-25), and the
// command files of the CLI → daemon channel (REQ-AR-11). Filled in by T2.
package spool
