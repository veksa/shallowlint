package money

import "io"

// Sum has a method of an interface's name with other parameters: nothing calls it.
type Sum string

func (s Sum) MarshalJSONTo(to io.Writer) error {
	_, err := io.WriteString(to, string(s))
	return err
}
