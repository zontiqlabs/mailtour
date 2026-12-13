package extract

import "context"

// Fake returns a fixed result, for tests of code that uses an Extractor.
type Fake struct {
	Result Result
	Err    error
	Inputs []Input // every Input it was called with
}

func (f *Fake) Extract(_ context.Context, in Input) (Result, error) {
	f.Inputs = append(f.Inputs, in)
	return f.Result, f.Err
}
