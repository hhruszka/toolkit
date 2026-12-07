// Package output implements the standard report flags of the BPT tools: -f/--format selects the report format and
// -o/--output the report file (design "OUTPUT_FLAGS_DESIGN", rev 5).
//
// A command registers the flags with [AddFlags], resolves them with [Resolve] before it starts any cluster, host or
// network work (the preflight), and writes the report at the end of the run with [Target.Write] (or
// [Target.WriteParts] for a markdown report split into parts):
//
//	opts := output.Options{Name: "cnf-test-report", ScopeLabel: "namespace"}
//	output.AddFlags(cmd.Flags(), &opts, []string{output.FormatXLSX, output.FormatText, output.FormatJSON, output.FormatMarkdown})
//	...
//	target, err := output.Resolve(opts, namespace, time.Now()) // preflight, exit output.ExitError on error
//	...
//	_, redirected, err := target.Write(func(w io.Writer) error { return report.Render(w, target.Format) })
//	if redirected {
//		os.Exit(output.ExitRedirected)
//	}
//
// Rules implemented here:
//   - Formats and aliases come from one registry ([Formats]): xlsx (xls), text (txt), json, md (markdown), csv and
//     llm. Only -f selects the format; the -o extension never does. The default format is xlsx.
//   - -o is a file path or "-" (stdout, text formats only). A missing extension is appended, a wrong one replaced,
//     an accepted alias extension kept. A bare format name such as "-o json" is rejected.
//   - Without -o the report goes to [DefaultName] in the current directory, with a UTC timestamp.
//   - Preflight fails when the report directory is missing, not a directory or not writable, and when the report
//     file (or any part file) already exists.
//   - The report file is created exclusively at the end of the run. If it appeared during the run, the report is
//     saved to a temporary file next to it (or in [os.TempDir]) and the caller exits with [ExitRedirected].
//   - A markdown report can instead be a directory of files ([Options.MarkdownDir], design §4.4), for reports whose
//     files are only known after the run (one per pod, say). -o or the default name, without extension, names the
//     directory, which must not exist at preflight; [Target.WriteDir] creates it exclusively, with the same
//     temporary-directory fallback, and with -o - writes the files to stdout in order.
//   - [Options.FileMode] sets the mode of every report file (0600 for reports that can contain secrets, workspace
//     decision-3); zero keeps 0644 less the umask.
//   - Report dates are UTC: [DisplayTime] for text, md and xlsx, [MachineTime] for json, csv and llm.
//   - Markdown table cells are escaped with [EscapeMarkdownCell].
//
// Errors are returned with the exact texts of the design (§7); cobra adds the "Error: " prefix. Warnings and the
// "Report saved: <path>" line are written to stderr ([Options.Stderr]).
package output
