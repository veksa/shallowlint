package money

import "encoding/json/jsontext"

// Sum writes itself as JSON: encoding/json/v2 calls the methods of its interfaces.
type Sum string

func (s Sum) MarshalJSONTo(to *jsontext.Encoder) error {
	return to.WriteToken(jsontext.String(string(s)))
}

// Size is called by a generated file.
func (s Sum) Size() int { return len(s) }

func (s *Sum) UnmarshalJSONFrom(from *jsontext.Decoder) error {
	token, err := from.ReadToken()
	*s = Sum(token.String())
	return err
}
