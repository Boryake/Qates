package verify

// defaultValidators returns the stock validator set for the given options.
// Order is semi-important: the report lists results in invocation order, and
// cheaper validators first make for faster feedback on syntax errors.
func defaultValidators(opts Options) []Validator {
	return []Validator{
		newJSValidator(opts.Runner, opts.Timeout),
		newTSValidator(opts.Runner, opts.ProjectRoot, opts.Timeout, opts.Level),
		newGoFmtValidator(opts.Runner, opts.Timeout),
		newGoTestListValidator(opts.Runner, opts.ProjectRoot, opts.Timeout),
		newPythonCompileValidator(opts.Runner, opts.Timeout),
		newRuffValidator(opts.Runner, opts.ProjectRoot, opts.Timeout),
		newPytestCollectValidator(opts.Runner, opts.ProjectRoot, opts.Timeout),
		newPostmanCollectionValidator(opts.Runner, opts.Timeout),
		newNewmanValidator(opts.Runner, opts.ProjectRoot, opts.Timeout),
		newESLintValidator(opts.Runner, opts.ProjectRoot, opts.Timeout),
		newPlaywrightValidator(opts.Runner, opts.ProjectRoot, opts.Timeout),
	}
}
