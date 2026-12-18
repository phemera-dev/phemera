package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUnknownCommandNamesASimilarCommand(t *testing.T) {
	t.Parallel()

	// act
	_, err := runPhemera(t, nil, "asse")

	// assert
	assert.EqualError(t, err, `unknown command "asse". Did you mean "asset"?`)
}

func TestUnknownCommandSuggestsNothingWhenNoCommandIsSimilar(t *testing.T) {
	t.Parallel()

	for description, test := range map[string]struct {
		arguments []string
		message   string
	}{
		"command":    {[]string{"xyz"}, `unknown command "xyz"`},
		"subcommand": {[]string{"asset", "zzz"}, `unknown command "zzz"`},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := runPhemera(t, nil, test.arguments...)

			// assert
			assert.EqualError(t, err, test.message)
		})
	}
}
