package output

// Exit codes shared by the BPT tools (design §7.1).
const (
	// ExitOK means success: the report was written where requested.
	ExitOK = 0
	// ExitError covers every error, including every preflight error and a report that could not be written.
	ExitError = 1
	// ExitRedirected means the run completed, but the report was saved to a temporary file because the target
	// file appeared during the run.
	ExitRedirected = 3
	// ExitInterrupted means the run was interrupted (Ctrl+C).
	ExitInterrupted = 130
)
