// Package conformance checks that every way of making a workspace from a template behaves,
// under what an agent does with git, exactly as a written checkout does — and never
// changes the template. A strategy is chosen automatically only if it passes here (roadmap
// D5). Reflink needs a directory on a filesystem that clones blocks, such as XFS
// (GITD_CONFORMANCE_XFS), and is skipped without one.
package conformance
