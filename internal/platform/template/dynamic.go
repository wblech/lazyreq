package template

import (
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// UnknownDynamicError reports a {{$nome}} that is not a supported dynamic variable.
type UnknownDynamicError struct {
	Name string
}

// Error implements error, e.g. errors.As(err, &unknown) to read Name.
func (e *UnknownDynamicError) Error() string {
	return "variável dinâmica desconhecida: $" + e.Name +
		" (use $uuid, $timestamp, $isoTimestamp, $randomInt, $randomEmail)"
}

// dynamicValue returns a fresh value for the dynamic variable name (without
// the "$"), e.g. dynamicValue("uuid"). Every call yields a new value.
func dynamicValue(name string) (string, error) {
	switch name {
	case "uuid":
		return uuid.NewString(), nil
	case "timestamp":
		return strconv.FormatInt(time.Now().Unix(), 10), nil
	case "isoTimestamp":
		return time.Now().UTC().Format(time.RFC3339), nil
	case "randomInt":
		return strconv.Itoa(rand.IntN(1001)), nil
	case "randomEmail":
		return randomLetters(8) + "@example.com", nil
	}
	return "", &UnknownDynamicError{Name: name}
}

func randomLetters(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte('a' + rand.IntN(26))
	}
	return string(b)
}
