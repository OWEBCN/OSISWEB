package operations

import (
	"encoding/json"
	"errors"
	"strconv"
)

// int64JSON accepts both the legacy JSON integer representation and an exact
// decimal string. It is used for BIGINT amount inputs so browser clients do not
// have to round values through JavaScript's IEEE-754 number type.
type int64JSON int64

func (value *int64JSON) UnmarshalJSON(data []byte) error {
	if value == nil {
		return errors.New("cannot decode BIGINT into nil receiver")
	}
	text := string(data)
	if len(data) > 0 && data[0] == '"' {
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
	}
	parsed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return err
	}
	*value = int64JSON(parsed)
	return nil
}
